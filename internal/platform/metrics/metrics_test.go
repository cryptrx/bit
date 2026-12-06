package metrics_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cryptrx/bit/internal/platform/metrics"
)

func TestRegistry_MiddlewareCounts(t *testing.T) {
	t.Parallel()
	r := metrics.New()
	h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/bad" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	for _, p := range []string{"/ok", "/ok", "/bad"} {
		h.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequestWithContext(context.Background(), http.MethodGet, p, http.NoBody))
	}

	rec := httptest.NewRecorder()
	r.Handler(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", http.NoBody))
	body := rec.Body.String()

	for _, want := range []string{
		"bit_requests_total 3",
		"bit_responses_5xx 1",
		"bit_request_duration_seconds_toplam",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrik eksik: %q\n%s", want, body)
		}
	}
}

func TestRegistry_WithLagAndPing(t *testing.T) {
	t.Parallel()
	r := metrics.New().
		WithLag(func(context.Context) (int64, error) { return 7, nil }).
		WithPing(func(context.Context) error { return nil })

	rec := httptest.NewRecorder()
	r.Handler(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", http.NoBody))
	body := rec.Body.String()

	if !strings.Contains(body, "bit_outbox_lag 7") {
		t.Fatalf("lag metrik: %s", body)
	}
	if !strings.Contains(body, "bit_db_up 1") {
		t.Fatalf("db_up metrik: %s", body)
	}
}
