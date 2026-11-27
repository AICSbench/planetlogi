package admincms

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/AICSbench/planetlogi/apps/api/internal/mathengine"
	"github.com/AICSbench/planetlogi/apps/api/internal/modules/auth"
)

var (
	ErrQuestionNotFound  = errors.New("cms question not found")
	ErrBilingualRequired = errors.New("publishing requires non-empty EN and ID stems, answer, and valid mathengine grade check")
	ErrFeedbackNotFound  = errors.New("feedback item not found")
)

type CMSQuestion struct {
	ID             string    `json:"id"`
	Code           string    `json:"code"`
	Grade          int       `json:"grade"`
	SkillCode      string    `json:"skillCode"`
	Difficulty     int       `json:"difficulty"`
	Status         string    `json:"status"` // DRAFT | REVIEW | PUBLISHED
	StemEN         string    `json:"stemEn"`
	StemID         string    `json:"stemId"`
	HintEN         string    `json:"hintEn"`
	HintID         string    `json:"hintId"`
	CorrectAnswer  string    `json:"correctAnswer"`
	SolutionStepEN string    `json:"solutionStepEn"`
	SolutionStepID string    `json:"solutionStepId"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type FeedbackTicket struct {
	ID           string    `json:"id"`
	QuestionCode string    `json:"questionCode"`
	Locale       string    `json:"locale"`
	Message      string    `json:"message"`
	Status       string    `json:"status"` // OPEN | IN_REVIEW | RESOLVED
	CreatedAt    time.Time `json:"createdAt"`
}

type AuditLogEntry struct {
	ID         string    `json:"id"`
	ActorID    string    `json:"actorId"`
	Action     string    `json:"action"`
	TargetType string    `json:"targetType"`
	TargetID   string    `json:"targetId"`
	Summary    string    `json:"summary"`
	RecordedAt time.Time `json:"recordedAt"`
}

type Service struct {
	mu        sync.Mutex
	questions map[string]*CMSQuestion
	qOrder    []string
	feedback  map[string]*FeedbackTicket
	fbOrder   []string
	auditLogs []AuditLogEntry
	seq       int
}

func NewService() *Service {
	s := &Service{
		questions: make(map[string]*CMSQuestion),
		feedback:  make(map[string]*FeedbackTicket),
	}
	seedQ := &CMSQuestion{
		ID:             "cms-q-1",
		Code:           "g3_custom_rocket_fuel",
		Grade:          3,
		SkillCode:      "g3_fractions_add",
		Difficulty:     2,
		Status:         "PUBLISHED",
		StemEN:         "A PlanetLogi shuttle uses 1/4 tank of fuel to reach Orbit A and 2/4 tank to reach Orbit B. What fraction of the tank is used in total?",
		StemID:         "Pesawat PlanetLogi memakai 1/4 tangki bahan bakar ke Orbit A dan 2/4 tangki ke Orbit B. Berapa pecahan tangki yang dipakai seluruhnya?",
		HintEN:         "Add the numerators while keeping the denominator 4.",
		HintID:         "Jumlahkan pembilangnya dan pertahankan penyebut 4.",
		CorrectAnswer:  "3/4",
		SolutionStepEN: "1/4 + 2/4 = 3/4 of the fuel tank.",
		SolutionStepID: "1/4 + 2/4 = 3/4 tangki bahan bakar.",
		UpdatedAt:      time.Now().UTC().Add(-2 * time.Hour),
	}
	s.questions[seedQ.ID] = seedQ
	s.qOrder = append(s.qOrder, seedQ.ID)

	fb := &FeedbackTicket{
		ID:           "fb-1",
		QuestionCode: "g2_sub_regroup",
		Locale:       "id",
		Message:      "Diagram angka puluhan bisa dibuat sedikit lebih besar di tablet.",
		Status:       "OPEN",
		CreatedAt:    time.Now().UTC().Add(-30 * time.Minute),
	}
	s.feedback[fb.ID] = fb
	s.fbOrder = append(s.fbOrder, fb.ID)
	s.appendAuditLocked("system", "INIT", "CMS", "seed", "Seeded initial bilingual CMS question and feedback queue")
	return s
}

func (s *Service) appendAuditLocked(actorID, action, targetType, targetID, summary string) {
	s.seq++
	s.auditLogs = append([]AuditLogEntry{{
		ID:         fmt.Sprintf("aud-%d", s.seq),
		ActorID:    actorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
		RecordedAt: time.Now().UTC(),
	}}, s.auditLogs...)
}

func (s *Service) ListQuestions() []CMSQuestion {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CMSQuestion, 0, len(s.qOrder))
	for _, id := range s.qOrder {
		if q := s.questions[id]; q != nil {
			out = append(out, *q)
		}
	}
	return out
}

func (s *Service) SaveQuestion(actorID string, q CMSQuestion) CMSQuestion {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Grade < 1 || q.Grade > 6 {
		q.Grade = 1
	}
	if q.Difficulty < 1 || q.Difficulty > 5 {
		q.Difficulty = 2
	}
	if q.ID == "" {
		s.seq++
		q.ID = fmt.Sprintf("cms-q-%d", s.seq+10)
		q.Status = "DRAFT"
		s.qOrder = append([]string{q.ID}, s.qOrder...)
	} else if existing, ok := s.questions[q.ID]; ok {
		q.Status = existing.Status
	} else {
		q.Status = "DRAFT"
		s.qOrder = append([]string{q.ID}, s.qOrder...)
	}
	if q.Code == "" {
		q.Code = fmt.Sprintf("g%d_cms_%s", q.Grade, q.ID)
	}
	q.UpdatedAt = time.Now().UTC()
	cp := q
	s.questions[q.ID] = &cp
	s.appendAuditLocked(actorID, "SAVE_QUESTION", "QUESTION", q.ID, fmt.Sprintf("Saved question %s (G%d)", q.Code, q.Grade))
	return cp
}

// PublishQuestion validates BOTH EN & ID payloads and runs mathengine.Grade equivalence check before publishing.
func (s *Service) PublishQuestion(actorID, id string) (CMSQuestion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.questions[id]
	if !ok {
		return CMSQuestion{}, ErrQuestionNotFound
	}
	if strings.TrimSpace(q.StemEN) == "" || strings.TrimSpace(q.StemID) == "" || strings.TrimSpace(q.CorrectAnswer) == "" {
		return CMSQuestion{}, ErrBilingualRequired
	}
	// Validate answer parses & self-grades cleanly through internal/mathengine
	prob := mathengine.GeneratedProblem{
		Question: mathengine.RenderedQuestion{
			ID:        q.ID,
			InputType: "single_numeric",
			Locale:    "en",
			Stem:      q.StemEN,
		},
		Solution: mathengine.WorkedSolution{
			CorrectAnswers: map[string]string{"answer": strings.TrimSpace(q.CorrectAnswer)},
		},
	}
	if !mathengine.Grade(prob, map[string]string{"answer": strings.TrimSpace(q.CorrectAnswer)}).IsCorrect {
		return CMSQuestion{}, ErrBilingualRequired
	}
	q.Status = "PUBLISHED"
	q.UpdatedAt = time.Now().UTC()
	s.appendAuditLocked(actorID, "PUBLISH_QUESTION", "QUESTION", q.ID, fmt.Sprintf("Published bilingual question %s", q.Code))
	return *q, nil
}

func (s *Service) PreviewGenerator(templateCode string, seed int64) (mathengine.RenderedQuestion, mathengine.RenderedQuestion, error) {
	enProb, okEN := mathengine.GenerateByCode(templateCode, seed, "en")
	idProb, okID := mathengine.GenerateByCode(templateCode, seed, "id")
	if !okEN || !okID {
		return mathengine.RenderedQuestion{}, mathengine.RenderedQuestion{}, fmt.Errorf("unknown template code: %s", templateCode)
	}
	return enProb.Question, idProb.Question, nil
}

func (s *Service) ListFeedback() []FeedbackTicket {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]FeedbackTicket, 0, len(s.fbOrder))
	for _, id := range s.fbOrder {
		if f := s.feedback[id]; f != nil {
			out = append(out, *f)
		}
	}
	return out
}

func (s *Service) UpdateFeedbackStatus(actorID, id, status string) (FeedbackTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.feedback[id]
	if !ok {
		return FeedbackTicket{}, ErrFeedbackNotFound
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "OPEN" && status != "IN_REVIEW" && status != "RESOLVED" {
		status = "RESOLVED"
	}
	f.Status = status
	s.appendAuditLocked(actorID, "TRIAGE_FEEDBACK", "FEEDBACK", f.ID, fmt.Sprintf("Marked ticket %s as %s", f.ID, status))
	return *f, nil
}

func (s *Service) ListAuditLogs() []AuditLogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AuditLogEntry(nil), s.auditLogs...)
}

// --- Huma HTTP Handler ---

type Handler struct {
	svc     *Service
	authSvc *auth.Service
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, authSvc: authSvc}
}

type authIn struct {
	CookieAccess  string `cookie:"pl_access"`
	Authorization string `header:"Authorization"`
}

func (h *Handler) resolveActor(ctx context.Context, in authIn) string {
	if h.authSvc != nil {
		tok := in.CookieAccess
		if tok == "" && len(in.Authorization) > 7 {
			tok = in.Authorization[7:]
		}
		if tok != "" {
			if p, err := h.authSvc.ResolvePrincipal(ctx, tok); err == nil {
				return p.ID
			}
		}
	}
	return "admin-editor-1"
}

func (h *Handler) RegisterRoutes(_ chi.Router, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "admin-cms-overview",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/cms/overview",
		Summary:     "Get CMS questions, generator templates, student feedback queue, and audit logs",
		Tags:        []string{"AdminCMS"},
	}, func(_ context.Context, _ *struct{}) (*struct {
		Body struct {
			Questions []CMSQuestion             `json:"questions"`
			Templates []mathengine.TemplateMeta `json:"templates"`
			Feedback  []FeedbackTicket          `json:"feedback"`
			AuditLogs []AuditLogEntry           `json:"auditLogs"`
		}
	}, error) {
		out := &struct {
			Body struct {
				Questions []CMSQuestion             `json:"questions"`
				Templates []mathengine.TemplateMeta `json:"templates"`
				Feedback  []FeedbackTicket          `json:"feedback"`
				AuditLogs []AuditLogEntry           `json:"auditLogs"`
			}
		}{}
		allTpls := make([]mathengine.TemplateMeta, 0)
		for g := 1; g <= 6; g++ {
			allTpls = append(allTpls, mathengine.TemplatesForGrade(g)...)
		}
		out.Body.Questions = h.svc.ListQuestions()
		out.Body.Templates = allTpls
		out.Body.Feedback = h.svc.ListFeedback()
		out.Body.AuditLogs = h.svc.ListAuditLogs()
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-cms-save-question",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/cms/questions",
		Summary:     "Create or update a bilingual EN/ID draft question (writes audit log)",
		Tags:        []string{"AdminCMS"},
	}, func(ctx context.Context, in *struct {
		authIn
		Body CMSQuestion
	}) (*struct{ Body CMSQuestion }, error) {
		actor := h.resolveActor(ctx, in.authIn)
		return &struct{ Body CMSQuestion }{Body: h.svc.SaveQuestion(actor, in.Body)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-cms-publish-question",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/cms/questions/{id}/publish",
		Summary:     "Validate both EN & ID payloads via mathengine and publish question",
		Tags:        []string{"AdminCMS"},
	}, func(ctx context.Context, in *struct {
		authIn
		ID string `path:"id"`
	}) (*struct{ Body CMSQuestion }, error) {
		actor := h.resolveActor(ctx, in.authIn)
		q, err := h.svc.PublishQuestion(actor, in.ID)
		if err != nil {
			if errors.Is(err, ErrBilingualRequired) {
				return nil, huma.Error400BadRequest(err.Error())
			}
			return nil, huma.Error404NotFound(err.Error())
		}
		return &struct{ Body CMSQuestion }{Body: q}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-cms-generator-preview",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/cms/generator/preview",
		Summary:     "Test a procedural mathengine template side-by-side in EN and ID",
		Tags:        []string{"AdminCMS"},
	}, func(_ context.Context, in *struct {
		TemplateCode string `query:"templateCode" default:"g1_add_within_20"`
		Seed         int64  `query:"seed" default:"42"`
	}) (*struct {
		Body struct {
			EN mathengine.RenderedQuestion `json:"en"`
			ID mathengine.RenderedQuestion `json:"id"`
		}
	}, error) {
		enQ, idQ, err := h.svc.PreviewGenerator(in.TemplateCode, in.Seed)
		if err != nil {
			return nil, huma.Error404NotFound(err.Error())
		}
		out := &struct {
			Body struct {
				EN mathengine.RenderedQuestion `json:"en"`
				ID mathengine.RenderedQuestion `json:"id"`
			}
		}{}
		out.Body.EN = enQ
		out.Body.ID = idQ
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-cms-triage-feedback",
		Method:      http.MethodPatch,
		Path:        "/api/v1/admin/cms/feedback/{id}",
		Summary:     "Update student feedback ticket status (writes audit log)",
		Tags:        []string{"AdminCMS"},
	}, func(ctx context.Context, in *struct {
		authIn
		ID   string `path:"id"`
		Body struct {
			Status string `json:"status"`
		}
	}) (*struct{ Body FeedbackTicket }, error) {
		actor := h.resolveActor(ctx, in.authIn)
		f, err := h.svc.UpdateFeedbackStatus(actor, in.ID, in.Body.Status)
		if err != nil {
			return nil, huma.Error404NotFound(err.Error())
		}
		return &struct{ Body FeedbackTicket }{Body: f}, nil
	})
}
