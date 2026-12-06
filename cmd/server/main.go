// bit — Go platform sunucusu.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"github.com/cryptrx/bit/internal/config"
	"github.com/cryptrx/bit/internal/contexts/identity/adapters"
	"github.com/cryptrx/bit/internal/contexts/identity/application"
	"github.com/cryptrx/bit/internal/db"
	"github.com/cryptrx/bit/internal/platform/clientip"
	"github.com/cryptrx/bit/internal/platform/session"
	"github.com/cryptrx/bit/web/views"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--healthcheck-probe" {
		os.Exit(healthcheckProbe())
	}
	if err := run(); err != nil {
		slog.Error("başlatma hatası", "err", err)
		os.Exit(1)
	}
}

func run() error {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// --- Bağımlılık enjeksiyonu (composition root) ---
	repo := adapters.NewPgUserRepository(pool)
	hasher := adapters.NewArgon2Hasher()
	pub := adapters.NewOutboxPublisher(pool)
	sessions := session.New(cfg.SessionSecret, cfg.IsProd())

	identity := adapters.NewHandler(
		application.NewRegisterUser(repo, hasher, pub),
		application.NewAuthenticateUser(repo, hasher),
		sessions,
	)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           buildRouter(pool, sessions, identity),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("sunucu başladı", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	select {
	case <-ctx.Done():
		slog.Info("kapatılıyor")
	case serveErr := <-errCh:
		return serveErr
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// trustedProxies — yalnız bu CIDR'lerden gelen XFF'e güvenilir (üretimde Traefik pod ağı).
func trustedProxies() []string {
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		return strings.Split(v, ",")
	}
	return nil
}

func buildRouter(pool pinger, sessions *session.Manager, identity *adapters.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(clientip.Middleware(trustedProxies()))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, "db down", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		if err := views.HomePage().Render(r.Context(), w); err != nil {
			http.Error(w, "render", http.StatusInternalServerError)
		}
	})

	r.Get("/register", identity.RegisterForm)
	r.Post("/register", identity.Register)
	r.Get("/login", identity.LoginForm)
	r.Post("/login", identity.Login)
	r.Post("/logout", identity.Logout)

	r.Group(func(r chi.Router) {
		r.Use(requireAuth(sessions))
		r.Get("/dashboard", func(w http.ResponseWriter, r *http.Request) {
			uid, _ := sessions.Get(r)
			if err := views.DashboardPage(uid).Render(r.Context(), w); err != nil {
				http.Error(w, "render", http.StatusInternalServerError)
			}
		})
	})

	return r
}

type pinger interface {
	Ping(ctx context.Context) error
}

func requireAuth(s *session.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := s.Get(r); !ok {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// healthcheckProbe — konteyner sağlık kontrolü (distroless: shell yok).
func healthcheckProbe() int {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"http://127.0.0.1:8080/healthz", http.NoBody)
	if err != nil {
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
