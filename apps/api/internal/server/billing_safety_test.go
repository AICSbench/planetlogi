package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AICSbench/planetlogi/apps/api/internal/config"
	"github.com/AICSbench/planetlogi/apps/api/internal/modules/auth"
	"github.com/AICSbench/planetlogi/apps/api/internal/modules/billing"
	"github.com/AICSbench/planetlogi/apps/api/internal/server"
	"github.com/golang-jwt/jwt/v5"
)

func TestBillingDemoEndpointsFailClosed(t *testing.T) {
	cfg := config.Config{JWTAccessSecret: "test-secret"}
	authSvc := auth.NewService(cfg, nil, nil, nil)
	svc := billing.NewService(true)
	app := server.New(server.Dependencies{Config: cfg, Registrars: []server.ModuleRegistrar{billing.NewHandler(svc, authSvc).RegisterRoutes}})
	for _, op := range []struct{ path, method string }{
		{"/api/v1/billing/checkout", "post"}, {"/api/v1/billing/webhooks/{provider}", "post"},
		{"/api/v1/billing/subscription/renew", "patch"}, {"/api/v1/privacy/export", "get"}, {"/api/v1/privacy/erasure", "delete"},
	} {
		spec, err := json.Marshal(app.API.OpenAPI())
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Paths map[string]map[string]struct {
				Responses map[string]json.RawMessage `json:"responses"`
			} `json:"paths"`
		}
		if err := json.Unmarshal(spec, &doc); err != nil {
			t.Fatal(err)
		}
		responses := doc.Paths[op.path][op.method].Responses
		if responses["503"] == nil || responses["200"] != nil || responses["204"] != nil {
			t.Fatalf("%s %s: unexpected responses %v", op.method, op.path, responses)
		}
	}
	token := func(role auth.Role) string {
		claims := auth.TokenClaims{Role: role, TokenType: "access", RegisteredClaims: jwt.RegisteredClaims{Subject: "parent-1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(cfg.JWTAccessSecret))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, tc := range []struct {
		method, path, body, token string
		want                      int
	}{
		{"GET", "/api/v1/billing/subscription", "", "", 401},
		{"GET", "/api/v1/billing/subscription", "", "invalid", 401},
		{"GET", "/api/v1/billing/subscription", "", token(auth.RoleStudent), 403},
		{"GET", "/api/v1/billing/subscription", "", token(auth.RoleParent), 200},
		{"POST", "/api/v1/billing/checkout", `{"planCode":"GALAXY_PREMIUM_MONTHLY","currency":"IDR","paymentMethod":"QRIS"}`, token(auth.RoleParent), 503},
		{"POST", "/api/v1/billing/webhooks/stripe", `{"eventId":"fake","accountId":"parent-1","planCode":"GALAXY_PREMIUM_MONTHLY","currency":"IDR","paymentMethod":"QRIS","eventType":"PAYMENT_SUCCEEDED"}`, "", 503},
		{"PATCH", "/api/v1/billing/subscription/renew", `{"autoRenew":true}`, token(auth.RoleParent), 503},
		{"GET", "/api/v1/privacy/export", "", token(auth.RoleParent), 503},
		{"DELETE", "/api/v1/privacy/erasure", "", token(auth.RoleParent), 503},
	} {
		t.Run(tc.method+tc.path+tc.token[:min(len(tc.token), 4)], func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			app.Router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusOK {
				var body struct {
					Invoices []json.RawMessage `json:"invoices"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Invoices == nil {
					t.Fatalf("expected invoices array, got %s (%v)", rec.Body.String(), err)
				}
			}
		})
	}
	if sub := svc.GetSubscription("parent-1", "en"); sub.PlanCode != "FREE_EXPLORER" || len(sub.Invoices) != 0 {
		t.Fatalf("disabled operations mutated subscription: %+v", sub)
	}
}
