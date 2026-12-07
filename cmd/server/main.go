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
	casesadapters "github.com/cryptrx/bit/internal/contexts/cases/adapters"
	caseapp "github.com/cryptrx/bit/internal/contexts/cases/application"
	commsadapters "github.com/cryptrx/bit/internal/contexts/comms/adapters"
	commsapp "github.com/cryptrx/bit/internal/contexts/comms/application"
	contentadapters "github.com/cryptrx/bit/internal/contexts/content/adapters"
	contentapp "github.com/cryptrx/bit/internal/contexts/content/application"
	contentdom "github.com/cryptrx/bit/internal/contexts/content/domain"
	evadapters "github.com/cryptrx/bit/internal/contexts/evidence/adapters"
	evapp "github.com/cryptrx/bit/internal/contexts/evidence/application"
	fundadapters "github.com/cryptrx/bit/internal/contexts/funding/adapters"
	fundapp "github.com/cryptrx/bit/internal/contexts/funding/application"
	"github.com/cryptrx/bit/internal/contexts/identity/adapters"
	"github.com/cryptrx/bit/internal/contexts/identity/application"
	legaladapters "github.com/cryptrx/bit/internal/contexts/legal/adapters"
	legalapp "github.com/cryptrx/bit/internal/contexts/legal/application"
	"github.com/cryptrx/bit/internal/db"
	"github.com/cryptrx/bit/internal/platform/audit"
	"github.com/cryptrx/bit/internal/platform/clientip"
	"github.com/cryptrx/bit/internal/platform/dashboard"
	dashadapters "github.com/cryptrx/bit/internal/platform/dashboard/adapters"
	"github.com/cryptrx/bit/internal/platform/metrics"
	"github.com/cryptrx/bit/internal/platform/notify"
	"github.com/cryptrx/bit/internal/platform/outbox"
	"github.com/cryptrx/bit/internal/platform/outboxdispatch"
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
	pub := outbox.New(pool)
	sessions := session.New(cfg.SessionSecret, cfg.IsProd())
	dashRepo := dashboard.New(pool)
	dashboardHandler := dashadapters.NewDashboardHandler(dashRepo, sessions)
	pagesHandler := dashadapters.NewPagesHandler(dashRepo, sessions)

	// comms + evidence bağlamı
	commsUoW := commsadapters.NewCommsUoW(pool)
	evUoW := evadapters.NewEvidenceUoW(pool)
	commsClock := commsapp.NewClock()
	evClock := evapp.NewClock()
	threadRepo := commsadapters.NewPgThreadRepo(pool)
	evRepo := evadapters.NewPgEvidenceRepo(pool)
	sealer := evadapters.NewAnchorSealer(cfg.AnchorBin, cfg.AnchorSecretKey)
	commsHandler := commsadapters.NewHandler(
		commsapp.NewOpenThread(commsUoW, commsClock),
		commsapp.NewSendMessage(commsUoW, commsClock),
		commsapp.NewListMessages(commsUoW),
		commsapp.NewCloseThread(commsUoW, commsClock),
		threadRepo,
	)
	evHandler := evadapters.NewEvidenceHandler(
		evapp.NewUploadEvidence(evUoW, evClock),
		evapp.NewSealEvidence(evUoW, sealer, evClock),
		evapp.NewVerifyEvidence(evUoW, sealer, evClock),
		evRepo,
	)

	// content bağlamı
	contentUoW := contentadapters.NewUoW(pool)
	contentClock := contentapp.NewClock()
	contentRepo := contentadapters.NewPgArticleRepo(pool)
	contentHandler := contentadapters.NewHandler(
		contentapp.NewCreateArticle(contentUoW, contentClock),
		contentapp.NewPublishArticle(contentUoW, contentClock),
		contentRepo,
	)

	// legal + funding bağlamı
	legalUoW := legaladapters.NewUoW(pool)
	fundUoW := fundadapters.NewUoW(pool)
	legalClock := legalapp.NewClock()
	fundClock := fundapp.NewClock()
	legalHandler := legaladapters.NewHandler(
		legalapp.NewCreateRequest(legalUoW, legalClock),
		legalapp.NewMatchLawyer(legalUoW, legaladapters.NewUserLawyers(pool), legalClock),
		legalapp.NewCloseRequest(legalUoW, legalClock),
		legaladapters.NewPgRequestRepo(pool),
	)
	fundHandler := fundadapters.NewHandler(
		fundapp.NewCreateCampaign(fundUoW, fundClock),
		fundapp.NewDonate(fundUoW, fundClock),
		fundapp.NewRefundDonation(fundUoW, fundClock),
		fundadapters.NewPgCampaignRepo(pool),
	).SetDonationRepo(fundadapters.NewPgDonationRepo(pool))

	// cases bağlamı
	casesUoW := casesadapters.NewUoW(pool)
	clock := caseapp.NewClock()
	appRepo := casesadapters.NewPgApplicationRepo(pool)
	caseRepo := casesadapters.NewPgCaseRepo(pool)
	casesHandler := casesadapters.NewHandler(
		caseapp.NewFileApplication(casesUoW, clock),
		caseapp.NewTriageApplication(casesUoW, clock),
		caseapp.NewConvertToCase(casesUoW, clock),
		caseapp.NewAssignExpert(casesUoW, casesadapters.NewUserExperts(pool), clock),
		caseapp.NewScheduleAppointment(casesUoW, casesadapters.NewUserExperts(pool), clock),
		caseapp.NewChangeCaseState(casesUoW, clock),
		appRepo, caseRepo,
	)

	identity := adapters.NewHandler(
		application.NewRegisterUser(repo, hasher, pub),
		application.NewAuthenticateUser(repo, hasher),
		application.NewChangePassword(repo, hasher),
		application.NewChangeDisplayName(repo),
		application.NewGetProfile(repo),
		sessions,
	)

	// bildirim adaptörü: yerelde log; üretimde SMTP/SMS adaptörü
	notifier := notify.Notifier(notify.LogNotifier{})

	// outbox dispatcher (arka plan işçisi) + bildirim abonelikleri
	dispatcher := outboxdispatch.New(pool).On("*", func(_ context.Context, eventType, aggregateID string, payload map[string]string) error {
		slog.Info("olay", "type", eventType, "aggregate", aggregateID)
		return nil
	})
	dispatcher = registerNotifications(dispatcher, notifier)
	go func() {
		if runErr := dispatcher.Run(ctx, 2*time.Second); runErr != nil && !errors.Is(runErr, context.Canceled) {
			slog.Error("dispatcher durdu", "err", runErr)
		}
	}()

	// denetim izi (KVKK)
	auditWriter := audit.New(pool)

	// metrikler
	registry := metrics.New().
		WithLag(dispatcher.Lag).
		WithPing(pool.Ping)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           buildRouter(pool, sessions, identity, dashboardHandler, pagesHandler, casesHandler, commsHandler, evHandler, legalHandler, fundHandler, contentHandler, contentRepo, registry, auditWriter),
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

func buildRouter(pool pinger, sessions *session.Manager, identity *adapters.Handler,
	dashboardHandler *dashadapters.DashboardHandler, pagesHandler *dashadapters.PagesHandler,
	casesHandler *casesadapters.Handler,
	commsHandler *commsadapters.Handler, evHandler *evadapters.EvidenceHandler,
	legalHandler *legaladapters.Handler, fundHandler *fundadapters.Handler,
	contentHandler *contentadapters.Handler, contentRepo *contentadapters.PgArticleRepo,
	registry *metrics.Registry, auditWriter *audit.Writer) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(clientip.Middleware(trustedProxies()))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))
	r.Use(registry.Middleware)
	r.Use(audit.Middleware(auditWriter, sessions))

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

	// metrikler (küme içi scrape; dışarı açılmaz)
	r.Get("/metrics", registry.Handler)

	// statik varlıklar
	staticDir := http.Dir("./web/static")
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(staticDir)))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		if err := views.HomePage().Render(r.Context(), w); err != nil {
			http.Error(w, "render", http.StatusInternalServerError)
		}
	})

	// kamuya açık rehber (TR + EN)
	guidesHandler := func(locale contentdom.Locale, localeStr string) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			arts, listErr := contentRepo.ListPublished(req.Context(), locale, 30)
			cards := make([]views.ArticleCard, 0, len(arts))
			for _, a := range arts {
				published := ""
				if a.PublishedAt != nil {
					published = a.PublishedAt.Format("2 Jan 2006")
				}
				cards = append(cards, views.ArticleCard{
					Slug: a.Slug, Title: a.Title, Summary: a.Summary, Tags: a.Tags,
					ReadingMinutes: a.ReadingMinutes(), PublishedAt: published,
				})
			}
			if listErr != nil {
				cards = nil
			}
			if renderErr := views.GuidePage(cards, localeStr).Render(req.Context(), w); renderErr != nil {
				http.Error(w, "render", http.StatusInternalServerError)
			}
		}
	}
	r.Get("/guides", guidesHandler(contentdom.LocaleTR, "tr"))
	r.Get("/en/guides", guidesHandler(contentdom.LocaleEN, "en"))

	r.Get("/register", identity.RegisterForm)
	r.Post("/register", identity.Register)
	r.Get("/login", identity.LoginForm)
	r.Post("/login", identity.Login)
	r.Post("/logout", identity.Logout)

	r.Group(func(r chi.Router) {
		r.Use(requireAuth(sessions))
		r.Get("/dashboard", dashboardHandler.Page)
		r.Get("/dashboard/cases", dashboardHandler.CaseSwitcher)
		r.Get("/settings", identity.Settings)
		r.Post("/settings/profile", identity.UpdateDisplayName)
		r.Post("/settings/password", identity.ChangePassword)

		// liste/detay sayfaları
		r.Get("/cases", pagesHandler.Cases)
		r.Get("/cases/{id}", pagesHandler.CaseDetail)
		r.Get("/applications", pagesHandler.Applications)
		r.Get("/appointments", pagesHandler.Appointments)
		r.Get("/messages", pagesHandler.Messages)
		r.Get("/evidence", pagesHandler.Evidence)
		r.Get("/legal", pagesHandler.Legal)
		r.Get("/funding", pagesHandler.Funding)
		r.Get("/content", pagesHandler.Content)

		// denetim izi (KVKK) — yalnız yetkili kullanıcı
		r.Get("/audit", func(w http.ResponseWriter, req *http.Request) {
			entries, listErr := auditWriter.List(req.Context(), 100)
			if listErr != nil {
				http.Error(w, "audit listesi okunamadı", http.StatusInternalServerError)
				return
			}
			verify, _ := auditWriter.Verify(req.Context())
			rows := make([]views.AuditRow, 0, len(entries))
			for _, e := range entries {
				rows = append(rows, views.AuditRow{
					ID: e.ID, ActorID: e.ActorID, Action: e.Action, EntityType: e.EntityType,
					EntityID: e.EntityID, At: e.At.Format("2 Jan 15:04:05"), Hash: e.Hash,
				})
			}
			if renderErr := views.AuditPage(rows, verify.Total, verify.Valid, verify.BrokenAtID).Render(req.Context(), w); renderErr != nil {
				http.Error(w, "render", http.StatusInternalServerError)
			}
		})

		r.Post("/api/cases/applications", casesHandler.FileApplication)
		r.Post("/api/cases/applications/{id}/triage", casesHandler.Triage)
		r.Post("/api/cases/applications/{id}/convert", casesHandler.Convert)
		r.Post("/api/cases/cases/{id}/assign", casesHandler.Assign)
		r.Post("/api/cases/cases/{id}/appointments", casesHandler.Schedule)
		r.Post("/api/cases/cases/{id}/state", casesHandler.ChangeState)

		r.Post("/api/comms/threads", commsHandler.OpenThread)
		r.Post("/api/comms/threads/{id}/messages", commsHandler.SendMessage)
		r.Get("/api/comms/threads/{id}/messages", commsHandler.ListMessages)
		r.Post("/api/comms/threads/{id}/close", commsHandler.CloseThread)

		r.Post("/api/evidence", evHandler.Upload)
		r.Post("/api/evidence/{id}/seal", evHandler.Seal)
		r.Post("/api/evidence/{id}/verify", evHandler.Verify)

		r.Post("/api/legal/requests", legalHandler.Create)
		r.Get("/api/legal/requests", legalHandler.List)
		r.Post("/api/legal/requests/{id}/match", legalHandler.Match)
		r.Post("/api/legal/requests/{id}/close", legalHandler.Close)

		r.Post("/api/funding/campaigns", fundHandler.CreateCampaign)
		r.Get("/api/funding/campaigns", fundHandler.ListCampaigns)
		r.Post("/api/funding/campaigns/{slug}/donations", fundHandler.Donate)
		r.Post("/api/funding/donations/{id}/refund", fundHandler.Refund)
		r.Get("/api/funding/donations/{id}/receipt", fundHandler.Receipt)

		r.Post("/api/content/articles", contentHandler.Create)
		r.Get("/api/content/articles", contentHandler.List)
		r.Post("/api/content/articles/{id}/publish", contentHandler.Publish)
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
