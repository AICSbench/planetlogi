package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScrubPIIAndPrometheusMetrics(t *testing.T) {
	raw := "Parent email parent@example.com phone +62 812-3456-7890 failed login"
	clean := ScrubPII(raw)
	if strings.Contains(clean, "parent@example.com") || strings.Contains(clean, "812-3456-7890") {
		t.Fatalf("PII leaked through ScrubPII: %q", clean)
	}
	if !strings.Contains(clean, "[REDACTED_EMAIL]") || !strings.Contains(clean, "[REDACTED_PHONE]") {
		t.Fatalf("expected redaction tokens, got %q", clean)
	}

	m := NewMetrics()
	handler := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))

	rec := httptest.NewRecorder()
	m.ServePrometheus(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "planetlogi_http_requests_total 1") {
		t.Fatalf("unexpected /metrics output: %d %s", rec.Code, rec.Body.String())
	}
}
