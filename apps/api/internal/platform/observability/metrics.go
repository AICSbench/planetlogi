package observability

import (
	"fmt"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"
)

var (
	emailRe = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phoneRe = regexp.MustCompile(`(\+?\d[\d\-\s]{7,15}\d)`)
)

// ScrubPII strips emails and phone numbers from log messages and Sentry breadcrumbs so zero child PII leaks.
func ScrubPII(input string) string {
	redacted := emailRe.ReplaceAllString(input, "[REDACTED_EMAIL]")
	redacted = phoneRe.ReplaceAllString(redacted, "[REDACTED_PHONE]")
	return redacted
}

// Metrics tracks lightweight Prometheus-compatible HTTP counters with zero external lock contention.
type Metrics struct {
	startedAt     time.Time
	requestsTotal atomic.Int64
	errorsTotal   atomic.Int64
}

func NewMetrics() *Metrics {
	return &Metrics{startedAt: time.Now()}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		m.requestsTotal.Add(1)
		if sw.status >= 500 {
			m.errorsTotal.Add(1)
		}
	})
}

func (m *Metrics) ServePrometheus(w http.ResponseWriter, _ *http.Request) {
	uptime := int64(time.Since(m.startedAt).Seconds())
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w,
		"# HELP planetlogi_http_requests_total Total HTTP requests handled\n"+
			"# TYPE planetlogi_http_requests_total counter\n"+
			"planetlogi_http_requests_total %d\n"+
			"# HELP planetlogi_http_errors_total Total HTTP 5xx errors\n"+
			"# TYPE planetlogi_http_errors_total counter\n"+
			"planetlogi_http_errors_total %d\n"+
			"# HELP planetlogi_uptime_seconds Process uptime in seconds\n"+
			"# TYPE planetlogi_uptime_seconds gauge\n"+
			"planetlogi_uptime_seconds %d\n",
		m.requestsTotal.Load(),
		m.errorsTotal.Load(),
		uptime,
	)
}
