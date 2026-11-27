package billing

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
	ErrParentGateRequired = errors.New("parent approval required: please ask a parent to manage subscriptions")
	ErrPlanNotFound       = errors.New("subscription plan not found")
	ErrInvalidWebhook     = errors.New("webhook eventId, accountId, and planCode are required")
)

type PlanTier struct {
	Code            string   `json:"code"` // FREE_EXPLORER | GALAXY_PREMIUM_MONTHLY | GALAXY_PREMIUM_ANNUAL | SCHOOL_B2B
	Name            string   `json:"name"`
	Tagline         string   `json:"tagline"`
	PriceIDR        int64    `json:"priceIdr"`
	PriceUSD        float64  `json:"priceUsd"`
	BillingCycle    string   `json:"billingCycle"` // FREE | MONTHLY | ANNUAL | SCHOOL_ANNUAL
	PaymentMethods  []string `json:"paymentMethods"`
	Features        []string `json:"features"`
	Recommended     bool     `json:"recommended"`
}

type InvoiceReceipt struct {
	ID            string    `json:"id"`
	PlanCode      string    `json:"planCode"`
	Provider      string    `json:"provider"` // MIDTRANS | XENDIT | STRIPE | SANDBOX
	PaymentMethod string    `json:"paymentMethod"`
	Currency      string    `json:"currency"` // IDR | USD
	Amount        string    `json:"amount"`
	Status        string    `json:"status"` // PAID | REFUNDED
	IssuedAt      time.Time `json:"issuedAt"`
}

type Entitlements struct {
	BillingEnabled      bool   `json:"billingEnabled"`
	PlanCode            string `json:"planCode"`
	AllFeaturesUnlocked bool   `json:"allFeaturesUnlocked"`
	FullStories         bool   `json:"fullStories"`
	FullHotsAndQuiz     bool   `json:"fullHotsAndQuiz"`
	BrainGalaxyHours    string `json:"brainGalaxyHours"` // 08:00-20:00 | 08:00-18:00
}

type SubscriptionView struct {
	AccountID         string           `json:"accountId"`
	BillingEnabled    bool             `json:"billingEnabled"`
	PlanCode          string           `json:"planCode"`
	PlanName          string           `json:"planName"`
	Status            string           `json:"status"` // ACTIVE | GRACE_PERIOD | CANCELLED | FREE
	AutoRenew         bool             `json:"autoRenew"`
	CurrentPeriodEnd  time.Time        `json:"currentPeriodEnd"`
	GraceUntil        *time.Time       `json:"graceUntil,omitempty"`
	Entitlements      Entitlements     `json:"entitlements"`
	Invoices          []InvoiceReceipt `json:"invoices"`
}

type CheckoutSession struct {
	CheckoutID    string `json:"checkoutId"`
	Provider      string `json:"provider"`
	PaymentMethod string `json:"paymentMethod"`
	Currency      string `json:"currency"`
	AmountDisplay string `json:"amountDisplay"`
	SandboxURL    string `json:"sandboxUrl"`
	Status        string `json:"status"`
}

type PrivacyExportBundle struct {
	AccountID    string           `json:"accountId"`
	ExportedAt   time.Time        `json:"exportedAt"`
	Compliance   []string         `json:"compliance"` // UU_PDP | COPPA
	PlanCode     string           `json:"planCode"`
	InvoiceCount int              `json:"invoiceCount"`
	PIIStatus    string           `json:"piiStatus"` // MASKED_ON_PUBLIC_SURFACES
}

type ErasureReceipt struct {
	AccountID   string    `json:"accountId"`
	Purged      bool      `json:"purged"`
	PurgedAt    time.Time `json:"purgedAt"`
	RetainedPII int       `json:"retainedPii"`
}

type subState struct {
	planCode         string
	status           string
	autoRenew        bool
	currentPeriodEnd time.Time
	graceUntil       *time.Time
	invoices         []InvoiceReceipt
	erased           bool
}

type Service struct {
	mu               sync.Mutex
	billingEnabled   bool
	subs             map[string]*subState
	processedEvents  map[string]bool // idempotent webhook eventId dedupe
	seq              int
	nowClock         func() time.Time
}

func NewService(billingEnabled bool) *Service {
	return &Service{
		billingEnabled:  billingEnabled,
		subs:            make(map[string]*subState),
		processedEvents: make(map[string]bool),
		nowClock:        time.Now,
	}
}

func (s *Service) SetBillingEnabledForTest(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.billingEnabled = enabled
}

func (s *Service) ListPlans(locale string) []PlanTier {
	return []PlanTier{
		{
			Code:           "FREE_EXPLORER",
			Name:           mathengine.LocaleText{EN: "Free Explorer", ID: "Penjelajah Gratis"}.For(locale),
			Tagline:        mathengine.LocaleText{EN: "Start learning Grades 1–6 math with Daily Orbit & Opening Stories", ID: "Mulai belajar matematika Kelas 1–6 dengan Orbit Harian & Cerita Pembuka"}.For(locale),
			PriceIDR:       0,
			PriceUSD:       0,
			BillingCycle:   "FREE",
			PaymentMethods: []string{"NONE"},
			Features: []string{
				mathengine.LocaleText{EN: "Daily Orbit 10-question mission", ID: "Misi Orbit Harian 10 soal"}.For(locale),
				mathengine.LocaleText{EN: "Core Galaxy Training skills", ID: "Latihan inti Galaxy Training"}.For(locale),
				mathengine.LocaleText{EN: "Free Opening Chapter for all 6 Grade Planets", ID: "Bab Pembuka gratis untuk 6 Planet Kelas"}.For(locale),
			},
		},
		{
			Code:           "GALAXY_PREMIUM_MONTHLY",
			Name:           mathengine.LocaleText{EN: "Galaxy Premium Monthly", ID: "Galaxy Premium Bulanan"}.For(locale),
			Tagline:        mathengine.LocaleText{EN: "Full Space Academy, HOTS Wheel, AstroQuiz & Brain Galaxy", ID: "Akses penuh Space Academy, Roda HOTS, AstroQuiz & Brain Galaxy"}.For(locale),
			PriceIDR:       99000,
			PriceUSD:       9.99,
			BillingCycle:   "MONTHLY",
			PaymentMethods: []string{"QRIS", "VIRTUAL_ACCOUNT", "EWALLET_ID", "STRIPE_CARD"},
			Features: []string{
				mathengine.LocaleText{EN: "All 6 Curricula + HOTS Problem Solving Wheel", ID: "Semua 6 Kurikulum + Roda Pemecahan Masalah HOTS"}.For(locale),
				mathengine.LocaleText{EN: "Unlimited Space Academy & Printable AstroQuiz", ID: "Space Academy & AstroQuiz Cetak tanpa batas"}.For(locale),
				mathengine.LocaleText{EN: "Brain Galaxy 08:00–20:00 (25-min healthy cap)", ID: "Brain Galaxy 08:00–20:00 (batas sehat 25 menit)"}.For(locale),
			},
		},
		{
			Code:           "GALAXY_PREMIUM_ANNUAL",
			Name:           mathengine.LocaleText{EN: "Galaxy Premium Annual", ID: "Galaxy Premium Tahunan"}.For(locale),
			Tagline:        mathengine.LocaleText{EN: "Best value for families — save 35% every year!", ID: "Paling hemat untuk keluarga — diskon 35% setiap tahun!"}.For(locale),
			PriceIDR:       790000,
			PriceUSD:       79.00,
			BillingCycle:   "ANNUAL",
			PaymentMethods: []string{"QRIS", "VIRTUAL_ACCOUNT", "EWALLET_ID", "STRIPE_CARD"},
			Recommended:    true,
			Features: []string{
				mathengine.LocaleText{EN: "Everything in Galaxy Premium Monthly", ID: "Semua fitur Galaxy Premium Bulanan"}.For(locale),
				mathengine.LocaleText{EN: "Parent Mission Control + Custom Revision Builder", ID: "Kontrol Misi Orang Tua + Pembuat Tugas Khusus"}.For(locale),
				mathengine.LocaleText{EN: "Priority Bilingual Support (EN & ID)", ID: "Dukungan Prioritas Bilingual (EN & ID)"}.For(locale),
			},
		},
		{
			Code:           "SCHOOL_B2B",
			Name:           mathengine.LocaleText{EN: "School Galaxy License", ID: "Lisensi Sekolah Galaksi"}.For(locale),
			Tagline:        mathengine.LocaleText{EN: "For elementary schools: Teacher Portal, CSV Roster & Auto-Promotion", ID: "Untuk sekolah SD: Portal Guru, Impor CSV & Kenaikan Kelas Otomatis"}.For(locale),
			PriceIDR:       3500000,
			PriceUSD:       299.00,
			BillingCycle:   "SCHOOL_ANNUAL",
			PaymentMethods: []string{"VIRTUAL_ACCOUNT", "INVOICE_BANK", "STRIPE_CARD"},
			Features: []string{
				mathengine.LocaleText{EN: "Teacher Portal, Class Heatmaps & Bulk Assignments", ID: "Portal Guru, Peta Penguasaan & Tugas Massal"}.For(locale),
				mathengine.LocaleText{EN: "Up to 500 students + July 1 automatic rollover", ID: "Hingga 500 siswa + kenaikan kelas otomatis 1 Juli"}.For(locale),
			},
		},
	}
}

func (s *Service) getOrInitLocked(accountID string) *subState {
	st, ok := s.subs[accountID]
	if !ok {
		st = &subState{
			planCode:         "FREE_EXPLORER",
			status:           "FREE",
			autoRenew:        false,
			currentPeriodEnd: s.nowClock().AddDate(0, 1, 0),
			invoices:         []InvoiceReceipt{},
		}
		s.subs[accountID] = st
	}
	return st
}

func (s *Service) computeEntitlementsLocked(st *subState) Entitlements {
	// Feature-First Policy: when BILLING_ENABLED=false, EVERYTHING is 100% unlocked!
	if !s.billingEnabled {
		return Entitlements{
			BillingEnabled:      false,
			PlanCode:            st.planCode,
			AllFeaturesUnlocked: true,
			FullStories:         true,
			FullHotsAndQuiz:     true,
			BrainGalaxyHours:    "08:00-20:00",
		}
	}
	isPaid := st.planCode != "FREE_EXPLORER" && (st.status == "ACTIVE" || st.status == "GRACE_PERIOD")
	hours := "08:00-18:00"
	if isPaid && st.planCode != "SCHOOL_B2B" {
		hours = "08:00-20:00"
	}
	return Entitlements{
		BillingEnabled:      true,
		PlanCode:            st.planCode,
		AllFeaturesUnlocked: isPaid,
		FullStories:         isPaid,
		FullHotsAndQuiz:     isPaid,
		BrainGalaxyHours:    hours,
	}
}

func (s *Service) GetSubscription(accountID, locale string) SubscriptionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrInitLocked(accountID)
	planName := st.planCode
	for _, p := range s.ListPlans(locale) {
		if p.Code == st.planCode {
			planName = p.Name
			break
		}
	}
	return SubscriptionView{
		AccountID:        accountID,
		BillingEnabled:   s.billingEnabled,
		PlanCode:         st.planCode,
		PlanName:         planName,
		Status:           st.status,
		AutoRenew:        st.autoRenew,
		CurrentPeriodEnd: st.currentPeriodEnd,
		GraceUntil:       st.graceUntil,
		Entitlements:     s.computeEntitlementsLocked(st),
		Invoices:         append([]InvoiceReceipt(nil), st.invoices...),
	}
}

func (s *Service) CreateCheckout(accountID, role, planCode, currency, paymentMethod string) (CheckoutSession, error) {
	// Child accounts MUST NEVER bypass Parent Gate on purchase buttons!
	if strings.EqualFold(role, "STUDENT") {
		return CheckoutSession{}, ErrParentGateRequired
	}
	var chosen *PlanTier
	for _, p := range s.ListPlans("en") {
		if p.Code == planCode {
			cp := p
			chosen = &cp
			break
		}
	}
	if chosen == nil {
		return CheckoutSession{}, ErrPlanNotFound
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	provider := "STRIPE"
	amtDisplay := fmt.Sprintf("$%.2f USD", chosen.PriceUSD)
	if currency == "IDR" {
		provider = "MIDTRANS"
		if strings.Contains(strings.ToUpper(paymentMethod), "XENDIT") {
			provider = "XENDIT"
		}
		amtDisplay = fmt.Sprintf("Rp %d", chosen.PriceIDR)
	} else {
		currency = "USD"
	}
	if paymentMethod == "" {
		if currency == "IDR" {
			paymentMethod = "QRIS"
		} else {
			paymentMethod = "STRIPE_CARD"
		}
	}

	s.mu.Lock()
	s.seq++
	cid := fmt.Sprintf("chk-%d", s.seq)
	s.mu.Unlock()

	return CheckoutSession{
		CheckoutID:    cid,
		Provider:      provider,
		PaymentMethod: paymentMethod,
		Currency:      currency,
		AmountDisplay: amtDisplay,
		SandboxURL:    fmt.Sprintf("https://sandbox.planetlogi.com/pay/%s?provider=%s", cid, strings.ToLower(provider)),
		Status:        "PENDING_PAYMENT",
	}, nil
}

// HandleWebhook processes Midtrans/Xendit/Stripe payment webhooks idempotently and updates entitlements immediately.
func (s *Service) HandleWebhook(provider, eventID, accountID, planCode, currency, paymentMethod, eventType string) (SubscriptionView, bool, error) {
	if strings.TrimSpace(eventID) == "" || strings.TrimSpace(accountID) == "" || strings.TrimSpace(planCode) == "" {
		return SubscriptionView{}, false, ErrInvalidWebhook
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.processedEvents[eventID] {
		return s.buildViewLocked(accountID), true, nil
	}
	s.processedEvents[eventID] = true

	st := s.getOrInitLocked(accountID)
	now := s.nowClock().UTC()
	switch strings.ToUpper(eventType) {
	case "PAYMENT_FAILED":
		grace := now.AddDate(0, 0, 7) // 7-day grace period
		st.status = "GRACE_PERIOD"
		st.graceUntil = &grace
	case "SUBSCRIPTION_CANCELLED":
		st.planCode = "FREE_EXPLORER"
		st.status = "CANCELLED"
		st.autoRenew = false
	default:
		st.planCode = planCode
		st.status = "ACTIVE"
		st.autoRenew = true
		st.graceUntil = nil
		if strings.Contains(planCode, "ANNUAL") || planCode == "SCHOOL_B2B" {
			st.currentPeriodEnd = now.AddDate(1, 0, 0)
		} else if planCode == "FREE_EXPLORER" {
			st.status = "FREE"
			st.autoRenew = false
		} else {
			st.currentPeriodEnd = now.AddDate(0, 1, 0)
		}
		if planCode != "FREE_EXPLORER" {
			s.seq++
			amt := "$9.99"
			if strings.ToUpper(currency) == "IDR" {
				amt = "Rp 99.000"
				if planCode == "GALAXY_PREMIUM_ANNUAL" {
					amt = "Rp 790.000"
				}
			} else if planCode == "GALAXY_PREMIUM_ANNUAL" {
				amt = "$79.00"
			}
			st.invoices = append([]InvoiceReceipt{{
				ID:            fmt.Sprintf("inv-%d", s.seq),
				PlanCode:      planCode,
				Provider:      strings.ToUpper(provider),
				PaymentMethod: paymentMethod,
				Currency:      strings.ToUpper(currency),
				Amount:        amt,
				Status:        "PAID",
				IssuedAt:      now,
			}}, st.invoices...)
		}
	}
	return s.buildViewLocked(accountID), false, nil
}

func (s *Service) buildViewLocked(accountID string) SubscriptionView {
	st := s.getOrInitLocked(accountID)
	return SubscriptionView{
		AccountID:        accountID,
		BillingEnabled:   s.billingEnabled,
		PlanCode:         st.planCode,
		PlanName:         st.planCode,
		Status:           st.status,
		AutoRenew:        st.autoRenew,
		CurrentPeriodEnd: st.currentPeriodEnd,
		GraceUntil:       st.graceUntil,
		Entitlements:     s.computeEntitlementsLocked(st),
		Invoices:         append([]InvoiceReceipt(nil), st.invoices...),
	}
}

func (s *Service) SetAutoRenew(accountID, role string, renew bool) (SubscriptionView, error) {
	if strings.EqualFold(role, "STUDENT") {
		return SubscriptionView{}, ErrParentGateRequired
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrInitLocked(accountID)
	st.autoRenew = renew
	if !renew && st.status == "ACTIVE" {
		st.status = "CANCELLED"
	} else if renew && st.planCode != "FREE_EXPLORER" {
		st.status = "ACTIVE"
	}
	return s.buildViewLocked(accountID), nil
}

// ExportPrivacyData fulfills UU PDP & COPPA data portability requests.
func (s *Service) ExportPrivacyData(accountID string) PrivacyExportBundle {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrInitLocked(accountID)
	return PrivacyExportBundle{
		AccountID:    accountID,
		ExportedAt:   s.nowClock().UTC(),
		Compliance:   []string{"UU_PDP", "COPPA"},
		PlanCode:     st.planCode,
		InvoiceCount: len(st.invoices),
		PIIStatus:    "MASKED_ON_PUBLIC_SURFACES",
	}
}

// EraseAccountData fulfills UU PDP & COPPA right-to-delete by purging child PII cleanly.
func (s *Service) EraseAccountData(accountID, role string) (ErasureReceipt, error) {
	if strings.EqualFold(role, "STUDENT") {
		return ErasureReceipt{}, ErrParentGateRequired
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, accountID)
	return ErasureReceipt{
		AccountID:   accountID,
		Purged:      true,
		PurgedAt:    s.nowClock().UTC(),
		RetainedPII: 0,
	}, nil
}

// --- Huma HTTP Handler ---

type Handler struct {
	svc     *Service
	authSvc *auth.Service
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, authSvc: authSvc}
}

type AuthIn struct {
	CookieAccess  string `cookie:"pl_access"`
	Authorization string `header:"Authorization"`
	Locale        string `query:"locale" default:"en"`
	AsRole        string `header:"X-Role"`
}

func (h *Handler) resolve(ctx context.Context, in AuthIn) (string, string, string) {
	id, role := "demo-parent-1", "PARENT"
	if h.authSvc != nil {
		tok := in.CookieAccess
		if tok == "" && len(in.Authorization) > 7 {
			tok = in.Authorization[7:]
		}
		if tok != "" {
			if p, err := h.authSvc.ResolvePrincipal(ctx, tok); err == nil {
				id = p.ID
				role = string(p.Role)
			}
		}
	}
	if strings.EqualFold(in.AsRole, "STUDENT") {
		role = "STUDENT"
	}
	locale := in.Locale
	if locale != "id" {
		locale = "en"
	}
	return id, role, locale
}

func (h *Handler) RegisterRoutes(_ chi.Router, api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "billing-plans",
		Method:      http.MethodGet,
		Path:        "/api/v1/billing/plans",
		Summary:     "List localized IDR & USD plans and BILLING_ENABLED feature flag status",
		Tags:        []string{"Billing"},
	}, func(_ context.Context, in *struct {
		Locale string `query:"locale" default:"en"`
	}) (*struct {
		Body struct {
			BillingEnabled bool       `json:"billingEnabled"`
			Plans          []PlanTier `json:"plans"`
		}
	}, error) {
		out := &struct {
			Body struct {
				BillingEnabled bool       `json:"billingEnabled"`
				Plans          []PlanTier `json:"plans"`
			}
		}{}
		out.Body.BillingEnabled = h.svc.billingEnabled
		out.Body.Plans = h.svc.ListPlans(in.Locale)
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "billing-subscription",
		Method:      http.MethodGet,
		Path:        "/api/v1/billing/subscription",
		Summary:     "Get live subscription status, entitlements, and invoice receipts",
		Tags:        []string{"Billing"},
	}, func(ctx context.Context, in *AuthIn) (*struct{ Body SubscriptionView }, error) {
		id, _, locale := h.resolve(ctx, *in)
		return &struct{ Body SubscriptionView }{Body: h.svc.GetSubscription(id, locale)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "billing-checkout",
		Method:      http.MethodPost,
		Path:        "/api/v1/billing/checkout",
		Summary:     "Parent-gated IDR (Midtrans/Xendit) or USD (Stripe) sandbox checkout",
		Tags:        []string{"Billing"},
	}, func(ctx context.Context, in *struct {
		AuthIn
		Body struct {
			PlanCode      string `json:"planCode"`
			Currency      string `json:"currency" default:"IDR"`
			PaymentMethod string `json:"paymentMethod" default:"QRIS"`
		}
	}) (*struct{ Body CheckoutSession }, error) {
		id, role, _ := h.resolve(ctx, in.AuthIn)
		sess, err := h.svc.CreateCheckout(id, role, in.Body.PlanCode, in.Body.Currency, in.Body.PaymentMethod)
		if err != nil {
			if errors.Is(err, ErrParentGateRequired) {
				return nil, huma.Error403Forbidden(err.Error())
			}
			return nil, huma.Error400BadRequest(err.Error())
		}
		return &struct{ Body CheckoutSession }{Body: sess}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "billing-webhook",
		Method:      http.MethodPost,
		Path:        "/api/v1/billing/webhooks/{provider}",
		Summary:     "Idempotent payment webhook (Midtrans/Xendit/Stripe) updating entitlements immediately",
		Tags:        []string{"Billing"},
	}, func(_ context.Context, in *struct {
		Provider string `path:"provider"`
		Body     struct {
			EventID       string `json:"eventId"`
			AccountID     string `json:"accountId"`
			PlanCode      string `json:"planCode"`
			Currency      string `json:"currency" default:"IDR"`
			PaymentMethod string `json:"paymentMethod" default:"QRIS"`
			EventType     string `json:"eventType" default:"PAYMENT_SUCCEEDED"`
		}
	}) (*struct {
		Body struct {
			WasDuplicate bool             `json:"wasDuplicate"`
			Subscription SubscriptionView `json:"subscription"`
		}
	}, error) {
		sub, dup, err := h.svc.HandleWebhook(in.Provider, in.Body.EventID, in.Body.AccountID, in.Body.PlanCode, in.Body.Currency, in.Body.PaymentMethod, in.Body.EventType)
		if err != nil {
			return nil, huma.Error400BadRequest(err.Error())
		}
		out := &struct {
			Body struct {
				WasDuplicate bool             `json:"wasDuplicate"`
				Subscription SubscriptionView `json:"subscription"`
			}
		}{}
		out.Body.WasDuplicate = dup
		out.Body.Subscription = sub
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "billing-toggle-renew",
		Method:      http.MethodPatch,
		Path:        "/api/v1/billing/subscription/renew",
		Summary:     "Cancel or resume subscription auto-renewal (Parent-gated)",
		Tags:        []string{"Billing"},
	}, func(ctx context.Context, in *struct {
		AuthIn
		Body struct {
			AutoRenew bool `json:"autoRenew"`
		}
	}) (*struct{ Body SubscriptionView }, error) {
		id, role, _ := h.resolve(ctx, in.AuthIn)
		sub, err := h.svc.SetAutoRenew(id, role, in.Body.AutoRenew)
		if err != nil {
			return nil, huma.Error403Forbidden(err.Error())
		}
		return &struct{ Body SubscriptionView }{Body: sub}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "privacy-export",
		Method:      http.MethodGet,
		Path:        "/api/v1/privacy/export",
		Summary:     "UU PDP & COPPA data portability export",
		Tags:        []string{"Privacy"},
	}, func(ctx context.Context, in *AuthIn) (*struct{ Body PrivacyExportBundle }, error) {
		id, _, _ := h.resolve(ctx, *in)
		return &struct{ Body PrivacyExportBundle }{Body: h.svc.ExportPrivacyData(id)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "privacy-erasure",
		Method:      http.MethodDelete,
		Path:        "/api/v1/privacy/erasure",
		Summary:     "UU PDP & COPPA right-to-delete account erasure (Parent-gated)",
		Tags:        []string{"Privacy"},
	}, func(ctx context.Context, in *AuthIn) (*struct{ Body ErasureReceipt }, error) {
		id, role, _ := h.resolve(ctx, *in)
		rec, err := h.svc.EraseAccountData(id, role)
		if err != nil {
			return nil, huma.Error403Forbidden(err.Error())
		}
		return &struct{ Body ErasureReceipt }{Body: rec}, nil
	})
}
