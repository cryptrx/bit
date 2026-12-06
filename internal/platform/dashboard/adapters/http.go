// Package adapters — panel HTTP katmanı (HTMX parçaları + tam sayfa).
package adapters

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/cryptrx/bit/internal/platform/dashboard"
	"github.com/cryptrx/bit/internal/platform/session"
	"github.com/cryptrx/bit/web/views"
)

// DashboardRepo — panel verisi portu (test edilebilirlik için).
type DashboardRepo interface {
	Stats(ctx context.Context, now time.Time) (dashboard.Stats, error)
	Timeline(ctx context.Context, filter string, limit int) ([]dashboard.TimelineRow, error)
}

// DashboardHandler — panel işleyicileri.
type DashboardHandler struct {
	repo     DashboardRepo
	sessions *session.Manager
}

// NewDashboardHandler — bağımlılıkları enjekte eder.
func NewDashboardHandler(repo DashboardRepo, sessions *session.Manager) *DashboardHandler {
	return &DashboardHandler{repo: repo, sessions: sessions}
}

// Page — GET /dashboard (tam sayfa).
func (h *DashboardHandler) Page(w http.ResponseWriter, r *http.Request) {
	data := h.buildData(r, r.URL.Query().Get("filter"))
	if err := views.DashboardPage(data).Render(r.Context(), w); err != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// TimelineFragment — GET /dashboard/timeline (HTMX parçası).
func (h *DashboardHandler) TimelineFragment(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")
	items := h.timelineItems(r, filter)
	if err := views.TimelinePanel(filter, items).Render(r.Context(), w); err != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

func (h *DashboardHandler) buildData(r *http.Request, filter string) views.DashboardData {
	uid, _ := h.sessions.Get(r)
	stats, err := h.repo.Stats(r.Context(), time.Now())
	if err != nil {
		slog.Error("panel istatistikleri", "err", err)
		stats = dashboard.Stats{}
	}
	return views.DashboardData{
		UserID:       uid,
		FullName:     "Operasyon Uzmanı",
		Pending:      stats.Pending,
		Critical:     stats.Critical,
		OpenCases:    stats.OpenCases,
		TodayAppts:   stats.TodayAppts,
		SLAOverdue:   stats.SLAOverdue,
		AvgTriageMin: stats.AvgTriageMin,
		Timeline:     h.timelineItems(r, filter),
		Filter:       filter,
	}
}

func (h *DashboardHandler) timelineItems(r *http.Request, filter string) []views.TimelineItem {
	prefix := ""
	switch filter {
	case "application":
		prefix = "cases.Application"
	case "case":
		prefix = "cases.Case"
	case "appointment":
		prefix = "cases.Appointment"
	}

	rows, err := h.repo.Timeline(r.Context(), prefix, 30)
	if err != nil {
		return nil
	}
	items := make([]views.TimelineItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, toTimelineItem(row))
	}
	return items
}

func toTimelineItem(row dashboard.TimelineRow) views.TimelineItem {
	month := turkishMonth(row.OccurredAt)
	day := row.OccurredAt.Format("2 Jan 15:04")

	title, tone := eventTitle(row.EventType)
	badge := row.Payload["priority"]
	meta := day
	switch row.EventType {
	case "cases.ApplicationFiled":
		meta = day + " · yeni başvuru"
	case "cases.ApplicationTriaged":
		meta = day + " · puan " + row.Payload["score"] + " · SLA " + row.Payload["sla_hours"] + "s"
	case "cases.CaseOpened":
		meta = day + " · vaka açıldı"
	case "cases.CaseAssigned":
		meta = day + " · " + row.Payload["role"] + " atandı"
	case "cases.AppointmentScheduled":
		meta = day + " · " + row.Payload["starts_at"]
	}

	return views.TimelineItem{
		Month: month,
		Tone:  tone,
		Title: title,
		Meta:  meta,
		Badge: badge,
	}
}

func eventTitle(eventType string) (title, tone string) {
	switch eventType {
	case "cases.ApplicationFiled":
		return "Yeni başvuru", "warn"
	case "cases.ApplicationTriaged":
		return "Başvuru triyaj edildi", "good"
	case "cases.CaseOpened":
		return "Vaka açıldı", "live"
	case "cases.CaseAssigned":
		return "Uzman atandı", "good"
	case "cases.CaseStateChanged":
		return "Vaka durumu değişti", ""
	case "cases.AppointmentScheduled":
		return "Randevu planlandı", "good"
	case "identity.UserRegistered":
		return "Yeni kullanıcı", ""
	default:
		return eventType, ""
	}
}

func turkishMonth(t time.Time) string {
	months := [...]string{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"}
	m := int(t.Month())
	if m < 1 || m > 12 {
		return t.Format("Jan")
	}
	return months[m-1]
}
