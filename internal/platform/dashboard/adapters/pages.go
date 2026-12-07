// Package dashboard/adapters — liste ve detay sayfaları (HTMX uyumlu).
package adapters

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/cryptrx/bit/internal/platform/dashboard"
	"github.com/cryptrx/bit/internal/platform/session"
	"github.com/cryptrx/bit/web/views"
)

// PagesRepo — sayfa projeksiyonları.
type PagesRepo interface {
	Cases(ctx context.Context, state string, limit, offset int) ([]dashboard.CaseRow, error)
	CaseByID(ctx context.Context, id string) (dashboard.CaseDetail, error)
	Applications(ctx context.Context, status string, limit int) ([]dashboard.ApplicationRow, error)
	AllAppointments(ctx context.Context, limit int) ([]dashboard.AppointmentRow, error)
	AllEvidence(ctx context.Context, limit int) ([]dashboard.EvidenceRow, error)
	Users(ctx context.Context, limit int) ([]dashboard.UserOption, error)
	Threads(ctx context.Context, limit int) ([]dashboard.ThreadListRow, error)
	ThreadMessages(ctx context.Context, threadID string, limit int) ([]dashboard.MessageBox, error)
	Campaigns(ctx context.Context, limit int) ([]dashboard.CampaignRow, error)
	Donations(ctx context.Context, limit int) ([]dashboard.DonationRow, error)
	LegalRequests(ctx context.Context, status string, limit int) ([]dashboard.LegalListRow, error)
	Articles(ctx context.Context, limit int) ([]dashboard.ArticleRow, error)
	CountsAll(ctx context.Context) (dashboard.Counts, error)
}

// PagesHandler — liste/detay işleyicileri.
type PagesHandler struct {
	repo     PagesRepo
	sessions *session.Manager
}

// NewPagesHandler — enjeksiyon.
func NewPagesHandler(repo PagesRepo, sessions *session.Manager) *PagesHandler {
	return &PagesHandler{repo: repo, sessions: sessions}
}

func (h *PagesHandler) counts(r *http.Request) views.CountsView {
	c, err := h.repo.CountsAll(r.Context())
	if err != nil {
		return views.CountsView{}
	}
	return views.CountsView{
		PendingApps: c.PendingApps, OpenCases: c.OpenCases, Upcoming: c.UpcomingAppt,
		Unread: c.UnreadMsgs, LegalOpen: c.LegalOpen, Evidence: c.EvidenceTot,
	}
}

func (h *PagesHandler) userID(r *http.Request) string {
	id, _ := h.sessions.Get(r)
	return id
}

// userOpts — uzman seçici için kullanıcı seçenekleri.
func (h *PagesHandler) userOpts(r *http.Request) []views.Opt {
	users, err := h.repo.Users(r.Context(), 200)
	if err != nil {
		return nil
	}
	out := make([]views.Opt, 0, len(users))
	for _, u := range users {
		out = append(out, views.Opt{Value: u.ID, Label: u.Label()})
	}
	return out
}

// caseOpts — vaka seçici için seçenekler.
func (h *PagesHandler) caseOpts(r *http.Request) []views.Opt {
	rows, err := h.repo.Cases(r.Context(), "", 100, 0)
	if err != nil {
		return nil
	}
	out := make([]views.Opt, 0, len(rows))
	for _, c := range rows {
		out = append(out, views.Opt{Value: c.ID, Label: c.Title})
	}
	return out
}

func shortDate(t time.Time) string { return t.Format("2 Oca 15:04") }
func dayDate(t time.Time) string   { return t.Format("2 Oca 2006") }

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// ── Vakalar ───────────────────────────────────────────────────────────────

// Cases — GET /cases
func (h *PagesHandler) Cases(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	rows, err := h.repo.Cases(r.Context(), state, 100, 0)
	if err != nil {
		http.Error(w, "vakalar okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.CaseListRow, 0, len(rows))
	for _, c := range rows {
		out = append(out, views.CaseListRow{
			ID: c.ID, Title: c.Title, Category: c.Category, State: c.State, Priority: c.Priority,
			Opened: dayDate(c.OpenedAt), Experts: orDash(c.ExpertIDs),
			Appts: c.ApptCount, Evidence: c.EvidCount,
		})
	}
	if renderErr := views.CasesPage(out, state, h.counts(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// CaseDetail — GET /cases/{id}
func (h *PagesHandler) CaseDetail(w http.ResponseWriter, r *http.Request) {
	d, err := h.repo.CaseByID(r.Context(), r.PathValue("id"))
	if err != nil {
		http.Error(w, "vaka bulunamadı", http.StatusNotFound)
		return
	}
	v := views.CaseDetailView{
		ID: d.ID, Title: d.Title, Category: d.Category, State: d.State, Priority: d.Priority,
		Opened: dayDate(d.OpenedAt), Description: d.ApplicationDescription, Contact: d.ApplicationContact,
	}
	if d.ClosedAt != nil {
		v.Closed = dayDate(*d.ClosedAt)
	}
	for _, a := range d.Assignments {
		v.Assignments = append(v.Assignments, views.DetailLine{
			Main: a.ExpertID, Meta: roleLabel(a.Role) + " · " + dayDate(a.AssignedAt),
			Badge: roleLabel(a.Role), Tone: "neutral",
		})
	}
	for _, a := range d.Appointments {
		v.Appointments = append(v.Appointments, views.DetailLine{
			Main: shadowDate(a.StartsAt), Meta: fmt.Sprintf("%d dk · %s", a.DurationMin, apptStatus(a.Status)),
			Badge: apptStatus(a.Status), Tone: apptTone(a.Status),
		})
	}
	for _, e := range d.Evidence {
		badge, tone := "Mühürsüz", "warn"
		if e.State == "sealed" {
			badge, tone = "Mühürlü", "low"
		}
		v.Evidence = append(v.Evidence, views.DetailLine{
			Main: e.Filename, Meta: fmt.Sprintf("%s · %s", humanSize(e.Size), dayDate(e.CreatedAt)),
			Link: "/evidence", Badge: badge, Tone: tone,
		})
	}
	for _, t := range d.Threads {
		v.Threads = append(v.Threads, views.DetailLine{
			Main: threadLabel(t.Kind), Meta: fmt.Sprintf("%d mesaj · %s", t.MsgCount, dayDate(t.OpenedAt)),
			Link: "/messages?thread=" + t.ID, Badge: t.State, Tone: "neutral",
		})
	}
	for _, l := range d.LegalRequests {
		v.Legal = append(v.Legal, views.DetailLine{
			Main: l.Type, Meta: l.Summary, Link: "/legal", Badge: l.Status, Tone: "medium",
		})
	}

	var transitions []views.TransitionBtn
	switch d.State {
	case "open":
		transitions = []views.TransitionBtn{
			{State: "in_progress", Label: "Sürdür"}, {State: "closed", Label: "Kapat"},
		}
	case "in_progress":
		transitions = []views.TransitionBtn{
			{State: "waiting_on_client", Label: "Danışan bekleniyor"},
			{State: "waiting_on_expert", Label: "Uzman bekleniyor"},
			{State: "closed", Label: "Kapat"},
		}
	case "waiting_on_client", "waiting_on_expert":
		transitions = []views.TransitionBtn{
			{State: "in_progress", Label: "Sürdür"}, {State: "closed", Label: "Kapat"},
		}
	}

	if renderErr := views.CaseDetailPage(v, transitions, h.userOpts(r), h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

func roleLabel(r string) string {
	switch r {
	case "expert":
		return "Uzman"
	case "lawyer":
		return "Avukat"
	case "triage":
		return "Triyaj"
	default:
		return r
	}
}

func apptStatus(s string) string {
	switch s {
	case "scheduled":
		return "Planlandı"
	case "completed":
		return "Tamamlandı"
	case "cancelled":
		return "İptal"
	case "no_show":
		return "Gelmedi"
	default:
		return s
	}
}

func apptTone(s string) string {
	switch s {
	case "scheduled":
		return "medium"
	case "completed":
		return "low"
	case "cancelled", "no_show":
		return "critical"
	default:
		return "neutral"
	}
}

func weekdaysTR(t time.Time) string {
	days := [...]string{"Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"}
	return days[int(t.Weekday())]
}

func shadowDate(t time.Time) string {
	return weekdaysTR(t) + " " + dayDate(t) + " " + t.Format("15:04")
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func threadLabel(k string) string {
	switch k {
	case "victim_expert":
		return "Danışan ↔ Uzman"
	case "victim_lawyer":
		return "Danışan ↔ Avukat"
	case "triage":
		return "Triyaj"
	default:
		return k
	}
}

// ── Başvurular ────────────────────────────────────────────────────────────

// Applications — GET /applications
func (h *PagesHandler) Applications(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	rows, err := h.repo.Applications(r.Context(), status, 100)
	if err != nil {
		http.Error(w, "başvurular okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.AppRow, 0, len(rows))
	triaged, pending := 0, 0
	for _, a := range rows {
		if a.Status == "new" {
			pending++
		}
		if a.Status == "triaged" || a.Status == "converted" {
			triaged++
		}
		out = append(out, views.AppRow{
			ID: a.ID, Category: a.Category, Description: a.Description, Status: a.Status,
			Priority: a.Priority, Score: a.Score, SLA: a.SLAHours,
			Created: shortDate(a.CreatedAt), Overdue: a.Overdue, Anonymous: a.Anonymous,
		})
	}
	if renderErr := views.ApplicationsPage(out, status, triaged, pending, h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// ── Randevular ────────────────────────────────────────────────────────────

// Appointments — GET /appointments
func (h *PagesHandler) Appointments(w http.ResponseWriter, r *http.Request) {
	rows, err := h.repo.AllAppointments(r.Context(), 100)
	if err != nil {
		http.Error(w, "randevular okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.ApptRow, 0, len(rows))
	upcoming := 0
	for _, a := range rows {
		if a.Status == "scheduled" && a.StartsAt.After(time.Now()) {
			upcoming++
		}
		out = append(out, views.ApptRow{
			ID: a.ID, CaseID: a.CaseID, Expert: a.ExpertID, Starts: shadowDate(a.StartsAt),
			Duration: a.DurationMin, Status: a.Status, Tone: apptTone(a.Status),
		})
	}
	if renderErr := views.AppointmentsPage(out, upcoming, h.caseOpts(r), h.userOpts(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// ── Mesajlar ──────────────────────────────────────────────────────────────

// Messages — GET /messages
func (h *PagesHandler) Messages(w http.ResponseWriter, r *http.Request) {
	threads, err := h.repo.Threads(r.Context(), 60)
	if err != nil {
		http.Error(w, "görüşmeler okunamadı", http.StatusInternalServerError)
		return
	}
	activeID := r.URL.Query().Get("thread")
	items := make([]views.ThreadItem, 0, len(threads))
	activeKind := ""
	for _, t := range threads {
		last := "—"
		if t.LastAt != nil {
			last = shortDate(*t.LastAt)
		}
		body := t.LastBody
		if len(body) > 60 {
			body = body[:60] + "…"
		}
		if body == "" {
			body = "Henüz mesaj yok."
		}
		items = append(items, views.ThreadItem{
			ID: t.ID, Kind: t.Kind, State: t.State, Last: body, Count: t.MsgCount,
			Time: last, Active: t.ID == activeID,
		})
		if t.ID == activeID {
			activeKind = t.Kind
		}
	}

	var msgs []views.MsgItem
	if activeID != "" {
		boxes, msgErr := h.repo.ThreadMessages(r.Context(), activeID, 200)
		if msgErr == nil {
			for _, m := range boxes {
				msgs = append(msgs, views.MsgItem{
					SenderID: m.SenderID, Body: m.Body, Time: shortDate(m.SentAt),
					Mine: m.SenderID == "staff",
				})
			}
		}
	}

	if renderErr := views.MessagesPage(items, activeID, msgs, activeKind, h.userID(r), h.caseOpts(r), h.userOpts(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// ── Delil ─────────────────────────────────────────────────────────────────

// Evidence — GET /evidence
func (h *PagesHandler) Evidence(w http.ResponseWriter, r *http.Request) {
	rows, err := h.repo.AllEvidence(r.Context(), 100)
	if err != nil {
		http.Error(w, "deliller okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.EvidRow, 0, len(rows))
	sealed := 0
	for _, e := range rows {
		if e.State == "sealed" {
			sealed++
		}
		digest := e.Digest
		if len(digest) > 12 {
			digest = digest[:12] + "…"
		}
		out = append(out, views.EvidRow{
			ID: e.ID, Filename: e.Filename, Size: humanSize(e.Size), State: e.State,
			Digest: digest, Created: dayDate(e.CreatedAt),
		})
	}
	if renderErr := views.EvidencePage(out, sealed, len(out), h.caseOpts(r), h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// ── Hukuki ────────────────────────────────────────────────────────────────

// Legal — GET /legal
func (h *PagesHandler) Legal(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("state")
	rows, err := h.repo.LegalRequests(r.Context(), status, 100)
	if err != nil {
		http.Error(w, "hukuki talepler okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.LegalView, 0, len(rows))
	open := 0
	for _, l := range rows {
		if l.Status == "open" || l.Status == "matched" || l.Status == "active" {
			open++
		}
		deadline, daysLeft := "", ""
		if l.Deadline != nil {
			deadline = dayDate(*l.Deadline)
		}
		if l.DaysLeft != nil && *l.DaysLeft >= 0 {
			daysLeft = strconv.Itoa(*l.DaysLeft)
		}
		tone := "neutral"
		switch l.Status {
		case "open":
			tone = "warn"
		case "matched":
			tone = "medium"
		case "active":
			tone = "low"
		}
		out = append(out, views.LegalView{
			ID: l.ID, CaseID: l.CaseID, Type: l.Type, Status: l.Status, Summary: l.Summary,
			Lawyer: orDash(l.LawyerID), Deadline: deadline, DaysLeft: daysLeft, Tone: tone,
		})
	}
	if renderErr := views.LegalPage(out, status, open, h.caseOpts(r), h.userOpts(r), h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// ── Funding ───────────────────────────────────────────────────────────────

// Funding — GET /funding
func (h *PagesHandler) Funding(w http.ResponseWriter, r *http.Request) {
	camps, err := h.repo.Campaigns(r.Context(), 20)
	if err != nil {
		http.Error(w, "kampanyalar okunamadı", http.StatusInternalServerError)
		return
	}
	dons, _ := h.repo.Donations(r.Context(), 50)

	campaigns := make([]views.CampaignView, 0, len(camps))
	var total int64
	for _, c := range camps {
		campaigns = append(campaigns, views.CampaignView{
			ID: c.ID, Slug: c.Slug, Title: c.Title,
			Goal: money(c.GoalMinor), Raised: money(c.RaisedMinor),
			Progress: c.Progress, State: c.State, Donations: c.DonationCnt,
		})
		total += c.RaisedMinor
	}
	donations := make([]views.DonationView, 0, len(dons))
	for _, d := range dons {
		donor := "Anonim"
		if !d.Anonymous {
			donor = "Bağışçı"
		}
		tone := "neutral"
		switch d.Status {
		case "succeeded":
			tone = "low"
		case "pending":
			tone = "warn"
		case "failed":
			tone = "critical"
		case "refunded":
			tone = "medium"
		}
		donations = append(donations, views.DonationView{
			ID: d.ID, Campaign: d.Campaign, Amount: money(d.AmountMinor), Status: d.Status,
			Tone: tone, Donor: donor, Date: dayDate(d.CreatedAt),
		})
	}

	if renderErr := views.FundingPage(campaigns, donations, money(total)+" TRY", h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// money — kuruş → "1.234,56".
func money(minor int64) string {
	whole := minor / 100
	frac := minor % 100
	s := strconv.FormatInt(whole, 10)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, c)
	}
	return string(out) + fmt.Sprintf(",%02d", frac)
}

// ── İçerik ────────────────────────────────────────────────────────────────

// Content — GET /content
func (h *PagesHandler) Content(w http.ResponseWriter, r *http.Request) {
	rows, err := h.repo.Articles(r.Context(), 100)
	if err != nil {
		http.Error(w, "makaleler okunamadı", http.StatusInternalServerError)
		return
	}
	out := make([]views.ArticleAdminRow, 0, len(rows))
	for _, a := range rows {
		date := dayDate(a.CreatedAt)
		if a.PublishedAt != nil {
			date = dayDate(*a.PublishedAt)
		}
		out = append(out, views.ArticleAdminRow{
			ID: a.ID, Title: a.Title, Slug: a.Slug, Locale: a.Locale, State: a.State,
			Reading: strconv.Itoa(a.ReadingTime) + " dk", Date: date,
		})
	}
	if renderErr := views.ContentPage(out, h.userID(r)).Render(r.Context(), w); renderErr != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}
