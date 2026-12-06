// Package metrics — minimal Prometheus metrik uç noktası (bağımlılıksız).
//
// /metrics: requests_total, request_duration_seconds, outbox_lag, db_up.
package metrics

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Registry — metrik toplayıcı.
type Registry struct {
	requestsTotal atomic.Int64
	requestNanos  atomic.Int64
	status5xx     atomic.Int64
	status4xx     atomic.Int64
	lagFn         func(ctx context.Context) (int64, error)
	pingFn        func(ctx context.Context) error
}

// New — kayıt üretir.
func New() *Registry { return &Registry{} }

// WithLag — outbox gecikme kaynağı.
func (r *Registry) WithLag(fn func(ctx context.Context) (int64, error)) *Registry {
	r.lagFn = fn
	return r
}

// WithPing — DB sağlık kaynağı.
func (r *Registry) WithPing(fn func(ctx context.Context) error) *Registry {
	r.pingFn = fn
	return r
}

// Middleware — istek metrikleri.
func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, req)

		r.requestsTotal.Add(1)
		r.requestNanos.Add(time.Since(start).Nanoseconds())
		switch {
		case sw.status >= 500:
			r.status5xx.Add(1)
		case sw.status >= 400:
			r.status4xx.Add(1)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Handler — /metrics.
func (r *Registry) Handler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	total := r.requestsTotal.Load()
	nanos := r.requestNanos.Load()

	_, _ = fmt.Fprintf(w, "# HELP bit_requests_total Toplam HTTP isteği\n")
	_, _ = fmt.Fprintf(w, "# TYPE bit_requests_total counter\n")
	_, _ = fmt.Fprintf(w, "bit_requests_total %d\n", total)

	_, _ = fmt.Fprintf(w, "# HELP bit_request_duration_seconds_toplam Toplam istek süresi\n")
	_, _ = fmt.Fprintf(w, "# TYPE bit_request_duration_seconds_toplam counter\n")
	_, _ = fmt.Fprintf(w, "bit_request_duration_seconds_toplam %.6f\n", float64(nanos)/1e9)

	_, _ = fmt.Fprintf(w, "# HELP bit_responses_4xx 4xx yanıt sayısı\n")
	_, _ = fmt.Fprintf(w, "# TYPE bit_responses_4xx counter\n")
	_, _ = fmt.Fprintf(w, "bit_responses_4xx %d\n", r.status4xx.Load())

	_, _ = fmt.Fprintf(w, "# HELP bit_responses_5xx 5xx yanıt sayısı\n")
	_, _ = fmt.Fprintf(w, "# TYPE bit_responses_5xx counter\n")
	_, _ = fmt.Fprintf(w, "bit_responses_5xx %d\n", r.status5xx.Load())

	if r.lagFn != nil {
		if lag, err := r.lagFn(req.Context()); err == nil {
			_, _ = fmt.Fprintf(w, "# HELP bit_outbox_lag Bekleyen outbox olayı\n")
			_, _ = fmt.Fprintf(w, "# TYPE bit_outbox_lag gauge\n")
			_, _ = fmt.Fprintf(w, "bit_outbox_lag %d\n", lag)
		}
	}

	if r.pingFn != nil {
		up := 0
		if err := r.pingFn(req.Context()); err == nil {
			up = 1
		}
		_, _ = fmt.Fprintf(w, "# HELP bit_db_up Veritabanı erişilebilir\n")
		_, _ = fmt.Fprintf(w, "# TYPE bit_db_up gauge\n")
		_, _ = fmt.Fprintf(w, "bit_db_up %d\n", up)
	}
}
