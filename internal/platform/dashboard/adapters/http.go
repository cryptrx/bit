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
	Trends(ctx context.Context, now time.Time) (dashboard.Trend, error)
	RecentCases(ctx context.Context, limit int) ([]dashboard.RecentCase, error)
	Track(ctx context.Context, now time.Time, months int) (dashboard.MonthTrack, error)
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

// CaseSwitcher — GET /dashboard/cases (HTMX parçası).
func (h *DashboardHandler) CaseSwitcher(w http.ResponseWriter, r *http.Request) {
	recent, err := h.repo.RecentCases(r.Context(), 8)
	if err != nil {
		recent = nil
	}
	cases := make([]views.CaseChip, 0, len(recent))
	for _, c := range recent {
		cases = append(cases, views.CaseChip{ID: c.ID, Title: c.Title, State: c.State, Priority: c.Priority})
	}
	if renderErr := views.CaseSwitcher(cases).Render(r.Context(), w); renderErr != nil {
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
	trend, trendErr := h.repo.Trends(r.Context(), time.Now())
	if trendErr != nil {
		slog.Warn("trend", "err", trendErr)
	}
	recent, recentErr := h.repo.RecentCases(r.Context(), 8)
	if recentErr != nil {
		slog.Warn("son vakalar", "err", recentErr)
	}
	track, trackErr := h.repo.Track(r.Context(), time.Now(), 6)
	if trackErr != nil {
		slog.Warn("çizelge", "err", trackErr)
	}
	trackMonths := make([]views.TrackMonth, 0, len(track.Months))
	for _, m := range track.Months {
		events := make([]views.TrackEvent, 0, len(m.Events))
		for _, e := range m.Events {
			events = append(events, views.TrackEvent{Kind: e.Kind, Label: e.Label, Count: e.Count, Tone: e.Tone})
		}
		readings := make([]views.TrackReading, 0, len(m.Readings))
		for _, rd := range m.Readings {
			days := make([]float64, len(rd.Days))
			labels := make([]string, len(rd.Days))
			for i, d := range rd.Days {
				days[i] = d.Value
				labels[i] = d.Label
			}
			readings = append(readings, views.TrackReading{
				Title: rd.Title, Days: days, DayLabels: labels,
				Average: rd.Average, Delta: rd.Delta,
				BandLow: rd.BandLow, BandHigh: rd.BandHigh,
			})
		}
		trackMonths = append(trackMonths, views.TrackMonth{
			Key: m.Key, Label: m.Label, Weeks: m.Weeks, Tone: m.Tone, Count: m.Count,
			Events: events, Readings: readings,
		})
	}
	cases := make([]views.CaseChip, 0, len(recent))
	for _, c := range recent {
		cases = append(cases, views.CaseChip{ID: c.ID, Title: c.Title, State: c.State, Priority: c.Priority})
	}

	return views.DashboardData{
		UserID:        uid,
		FullName:      "Operasyon Uzmanı",
		Pending:       stats.Pending,
		Critical:      stats.Critical,
		OpenCases:     stats.OpenCases,
		TodayAppts:    stats.TodayAppts,
		SLAOverdue:    stats.SLAOverdue,
		AvgTriageMin:  stats.AvgTriageMin,
		Alerts:        stats.Critical + stats.SLAOverdue,
		Timeline:      h.timelineItems(r, filter),
		Filter:        filter,
		RecentCases:   cases,
		TrendPending:  trend.Applications,
		TrendCritical: trend.Critical,
		TrendOpen:     trend.Cases,
		TrendAppts:    trend.Appointments,
		Track:         trackMonths,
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
