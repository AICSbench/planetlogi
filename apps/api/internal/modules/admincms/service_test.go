package admincms

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCMSBilingualPublishValidationAndAuditLog(t *testing.T) {
	svc := NewService()

	// Missing Indonesian translation MUST be rejected on publish
	incomplete := svc.SaveQuestion("editor-1", CMSQuestion{
		Grade:         4,
		SkillCode:     "g4_area",
		StemEN:        "Find area of 5 by 6 rectangle.",
		StemID:        "",
		CorrectAnswer: "30",
	})
	if _, err := svc.PublishQuestion("editor-1", incomplete.ID); err != ErrBilingualRequired {
		t.Fatalf("expected ErrBilingualRequired for missing ID stem, got %v", err)
	}

	// Complete bilingual question publishes cleanly and appends audit log
	incomplete.StemID = "Hitung luas persegi panjang 5 kali 6."
	svc.SaveQuestion("editor-1", incomplete)
	pub, err := svc.PublishQuestion("editor-1", incomplete.ID)
	if err != nil || pub.Status != "PUBLISHED" {
		t.Fatalf("expected PUBLISHED question, err=%v pub=%+v", err, pub)
	}

	logs := svc.ListAuditLogs()
	if len(logs) < 3 || logs[0].Action != "PUBLISH_QUESTION" {
		t.Fatalf("expected PUBLISH_QUESTION audit log entry, got %+v", logs)
	}
	pub.StemID = ""
	if saved := svc.SaveQuestion("editor-1", pub); saved.Status != "DRAFT" {
		t.Fatalf("editing a published question must require republishing: %+v", saved)
	}
	if _, err := svc.PublishQuestion("editor-1", pub.ID); err != ErrBilingualRequired {
		t.Fatalf("edited question must be validated again: %v", err)
	}
}

func TestInvalidFeedbackStatusDoesNotResolve(t *testing.T) {
	svc := NewService()
	if _, err := svc.UpdateFeedbackStatus("editor", "fb-1", "not-a-status"); err != ErrFeedbackStatus {
		t.Fatalf("expected invalid status error, got %v", err)
	}
	if got := svc.ListFeedback()[0].Status; got != "OPEN" {
		t.Fatalf("feedback status changed to %q", got)
	}
}

func TestGeneratedQuestionIDDoesNotOverwriteExplicitID(t *testing.T) {
	svc := NewService()
	svc.SaveQuestion("editor", CMSQuestion{ID: "cms-q-13", Code: "existing"})
	created := svc.SaveQuestion("editor", CMSQuestion{Code: "new"})
	if created.ID == "cms-q-13" {
		t.Fatal("generated ID overwrote existing question")
	}
	questions := svc.ListQuestions()
	if len(questions) != 3 || questions[1].Code != "existing" {
		t.Fatalf("existing question lost: %+v", questions)
	}
}

func TestNewQuestionsReceiveDistinctGeneratedCodes(t *testing.T) {
	svc := NewService()
	svc.SaveQuestion("editor", CMSQuestion{ID: "custom", Code: "g3_cms_cms-q-13", Grade: 3})
	first := svc.SaveQuestion("editor", CMSQuestion{Grade: 3})
	second := svc.SaveQuestion("editor", CMSQuestion{Grade: 3})
	if first.Code == "" || second.Code == "" || first.Code == second.Code || first.Code == "g3_cms_cms-q-13" {
		t.Fatalf("generated codes must distinguish questions: %q, %q", first.Code, second.Code)
	}
}

func TestPublishRequiresNumericAnswer(t *testing.T) {
	for _, tc := range []struct {
		answer string
		valid  bool
	}{
		{"3/4", true}, {"1,5", true}, {"3", true}, {"not an answer", false}, {"1/0", false},
	} {
		svc := NewService()
		q := svc.SaveQuestion("editor", CMSQuestion{StemEN: "Question", StemID: "Soal", CorrectAnswer: tc.answer})
		_, err := svc.PublishQuestion("editor", q.ID)
		if (err == nil) != tc.valid {
			t.Fatalf("answer %q: err=%v", tc.answer, err)
		}
	}
}

// This checks the shape of planning targets, not the existence or QA of content.
func TestReleaseCandidateCorpusPlanningTargets(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "..", "content", "release-candidate", "g1-g6-corpus-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read RC manifest: %v", err)
	}
	var manifest struct {
		TotalProceduralTemplates int `json:"totalProceduralTemplates"`
		TotalCuratedProblems     int `json:"totalCuratedProblems"`
		SpaceAcademyTopics       int `json:"spaceAcademyTopics"`
		AstroQuizPapers          int `json:"astroQuizPapers"`
		PlanetStoryArcs          int `json:"planetStoryArcs"`
		Grades                   []struct {
			Grade      int      `json:"grade"`
			SkillCount int      `json:"skillCount"`
			EmptyCount int      `json:"emptySkillsCount"`
			Locales    []string `json:"verifiedLocales"`
		} `json:"grades"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal RC manifest: %v", err)
	}
	if manifest.TotalProceduralTemplates < 150 || manifest.TotalCuratedProblems < 1500 ||
		manifest.SpaceAcademyTopics < 30 || manifest.AstroQuizPapers < 36 || manifest.PlanetStoryArcs < 6 {
		t.Fatalf("RC planning targets are below the roadmap: %+v", manifest)
	}
	if len(manifest.Grades) != 6 {
		t.Fatalf("expected 6 grades (G1-G6), got %d", len(manifest.Grades))
	}
	for _, g := range manifest.Grades {
		if g.EmptyCount != 0 || g.SkillCount == 0 || len(g.Locales) != 2 {
			t.Fatalf("grade %d failed completeness check: %+v", g.Grade, g)
		}
	}
}
