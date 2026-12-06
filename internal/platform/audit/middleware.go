package audit

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/cryptrx/bit/internal/platform/session"
)

// Middleware — değiştirici istekleri (POST/PUT/PATCH/DELETE) otomatik denetler.
//
// Kaydedilenler: aktör (oturumdan), eylem (metod), varlık (yol), durum kodu.
// Gövde ASLA kaydedilmez (PII koruması).
func Middleware(w *Writer, sessions *session.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			// Yalnız mutasyonları denetle
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(rw, r)
				return
			}
			// /metrics, /healthz gibi altyapı yollarını atla
			if isInfraPath(r.URL.Path) {
				next.ServeHTTP(rw, r)
				return
			}

			sw := &statusRecorder{ResponseWriter: rw, status: 200}
			next.ServeHTTP(sw, r)

			actorID, _ := sessions.Get(r)
			action := actionFor(r.Method)
			entityType, entityID := parseEntity(r.URL.Path)

			// Denetim yazımı isteği BLOKLAMAZ; hata olsa da yanıt gider.
			go func() {
				if _, err := w.Record(context.Background(), RecordInput{
					ActorID:    actorID,
					Action:     action,
					EntityType: entityType,
					EntityID:   entityID,
					Metadata: map[string]string{
						"status": codeStr(sw.status),
						"method": r.Method,
					},
				}); err != nil {
					slog.Warn("denetim kaydı yazılamadı", "err", err, "path", r.URL.Path)
				}
			}()
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func isInfraPath(p string) bool {
	return p == "/metrics" || p == "/healthz" || p == "/readyz" ||
		strings.HasPrefix(p, "/static/")
}

func actionFor(method string) string {
	switch method {
	case http.MethodPost:
		return "create"
	case http.MethodPut, http.MethodPatch:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return strings.ToLower(method)
	}
}

// parseEntity — "/api/cases/cases/<uuid>/assign" → ("cases", "<uuid>").
func parseEntity(path string) (entityType, entityID string) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// /api/<context>/<resource>/<id>/<action>
	if len(parts) >= 2 && parts[0] == "api" {
		if len(parts) >= 3 {
			entityType = parts[1] + "/" + parts[2]
			if len(parts) >= 4 && looksLikeID(parts[3]) {
				entityID = parts[3]
			}
		} else {
			entityType = parts[1]
		}
		return entityType, entityID
	}
	if len(parts) >= 1 {
		entityType = parts[0]
	}
	return entityType, ""
}

// looksLikeID — UUID veya sayısal kimlik.
func looksLikeID(s string) bool {
	if len(s) == 36 && strings.Count(s, "-") == 4 {
		return true
	}
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func codeStr(n int) string {
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if i == len(b) {
		return "0"
	}
	return string(b[i:])
}
