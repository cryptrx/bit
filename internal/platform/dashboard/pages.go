// Package dashboard — liste/detay projeksiyonları (salt-okuma).
//
// Kural: yalnız SELECT. İş kuralı burada değil.
package dashboard

import (
	"context"
	"fmt"
	"time"
)

// ── Vakalar ───────────────────────────────────────────────────────────────

// CaseRow — vaka listesi satırı.
type CaseRow struct {
	ID        string
	Title     string
	Category  string
	State     string
	Priority  string
	OpenedAt  time.Time
	ClosedAt  *time.Time
	AppID     string
	ExpertIDs string
	ApptCount int
	EvidCount int
}

// Cases — filtreli vaka listesi.
func (r *Repo) Cases(ctx context.Context, state string, limit, offset int) ([]CaseRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT c.id::text, c.title, c.category, c.state, c.priority, c.opened_at, c.closed_at,
		       coalesce(c.application_id::text,''),
		       coalesce((SELECT string_agg(DISTINCT a.expert_id, ', ') FROM assignments a WHERE a.case_id = c.id), ''),
		       (SELECT count(*)::int FROM appointments ap WHERE ap.case_id = c.id),
		       (SELECT count(*)::int FROM evidence_items e WHERE e.case_id = c.id)
		FROM cases c
		WHERE ($1 = '' OR c.state = $1)
		ORDER BY c.opened_at DESC
		LIMIT $2 OFFSET $3`, state, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("vakalar: %w", err)
	}
	defer rows.Close()

	var out []CaseRow
	for rows.Next() {
		var c CaseRow
		if scanErr := rows.Scan(&c.ID, &c.Title, &c.Category, &c.State, &c.Priority,
			&c.OpenedAt, &c.ClosedAt, &c.AppID, &c.ExpertIDs, &c.ApptCount, &c.EvidCount); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CaseDetail — tek vaka detayı.
type CaseDetail struct {
	CaseRow
	ApplicationDescription string
	ApplicationContact     string
	Assignments            []AssignmentRow
	Appointments           []AppointmentRow
	Evidence               []EvidenceRow
	Threads                []ThreadRow
	LegalRequests          []LegalRow
}

// AssignmentRow — atama satırı.
type AssignmentRow struct {
	ExpertID   string
	Role       string
	AssignedAt time.Time
}

// AppointmentRow — randevu satırı.
type AppointmentRow struct {
	ID          string
	CaseID      string
	ExpertID    string
	StartsAt    time.Time
	DurationMin int
	Status      string
}

// EvidenceRow — delil satırı.
type EvidenceRow struct {
	ID        string
	Filename  string
	Size      int64
	State     string
	Digest    string
	CreatedAt time.Time
}

// ThreadRow — görüşme satırı.
type ThreadRow struct {
	ID       string
	Kind     string
	State    string
	OpenedAt time.Time
	MsgCount int
	LastAt   *time.Time
}

// LegalRow — hukuki talep satırı.
type LegalRow struct {
	ID        string
	Type      string
	Status    string
	LawyerID  string
	Deadline  *time.Time
	CreatedAt time.Time
	Summary   string
}

// CaseByID — vaka detayı (ilişkilerle).
func (r *Repo) CaseByID(ctx context.Context, id string) (CaseDetail, error) {
	var d CaseDetail
	err := r.pool.QueryRow(ctx, `
		SELECT c.id::text, c.title, c.category, c.state, c.priority, c.opened_at, c.closed_at,
		       coalesce(c.application_id::text,''),
		       coalesce(a.description,''), coalesce(a.contact,'')
		FROM cases c LEFT JOIN applications a ON a.id = c.application_id
		WHERE c.id = $1`, id).
		Scan(&d.ID, &d.Title, &d.Category, &d.State, &d.Priority, &d.OpenedAt, &d.ClosedAt,
			&d.AppID, &d.ApplicationDescription, &d.ApplicationContact)
	if err != nil {
		return CaseDetail{}, fmt.Errorf("vaka: %w", err)
	}

	if d.Assignments, err = r.assignments(ctx, id); err != nil {
		return d, err
	}
	if d.Appointments, err = r.appointments(ctx, id); err != nil {
		return d, err
	}
	if d.Evidence, err = r.evidenceForCase(ctx, id); err != nil {
		return d, err
	}
	if d.Threads, err = r.threadsForCase(ctx, id); err != nil {
		return d, err
	}
	if d.LegalRequests, err = r.legalForCase(ctx, id); err != nil {
		return d, err
	}
	return d, nil
}

func (r *Repo) assignments(ctx context.Context, caseID string) ([]AssignmentRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT expert_id, role, assigned_at FROM assignments
		WHERE case_id = $1 ORDER BY assigned_at`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssignmentRow
	for rows.Next() {
		var a AssignmentRow
		if scanErr := rows.Scan(&a.ExpertID, &a.Role, &a.AssignedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repo) appointments(ctx context.Context, caseID string) ([]AppointmentRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, case_id::text, expert_id, starts_at, duration_min, status FROM appointments
		WHERE case_id = $1 ORDER BY starts_at DESC`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppointmentRow
	for rows.Next() {
		var a AppointmentRow
		if scanErr := rows.Scan(&a.ID, &a.CaseID, &a.ExpertID, &a.StartsAt, &a.DurationMin, &a.Status); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AllAppointments — tüm randevular (liste sayfası).
func (r *Repo) AllAppointments(ctx context.Context, limit int) ([]AppointmentRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, case_id::text, expert_id, starts_at, duration_min, status FROM appointments
		ORDER BY starts_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppointmentRow
	for rows.Next() {
		var a AppointmentRow
		if scanErr := rows.Scan(&a.ID, &a.CaseID, &a.ExpertID, &a.StartsAt, &a.DurationMin, &a.Status); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repo) evidenceForCase(ctx context.Context, caseID string) ([]EvidenceRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, filename, size_bytes, state, digest, created_at FROM evidence_items
		WHERE case_id = $1 ORDER BY created_at DESC`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvidenceRow
	for rows.Next() {
		var e EvidenceRow
		if scanErr := rows.Scan(&e.ID, &e.Filename, &e.Size, &e.State, &e.Digest, &e.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AllEvidence — tüm deliller (kasa sayfası).
func (r *Repo) AllEvidence(ctx context.Context, limit int) ([]EvidenceRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, filename, size_bytes, state, digest, created_at FROM evidence_items
		ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvidenceRow
	for rows.Next() {
		var e EvidenceRow
		if scanErr := rows.Scan(&e.ID, &e.Filename, &e.Size, &e.State, &e.Digest, &e.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repo) threadsForCase(ctx context.Context, caseID string) ([]ThreadRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id::text, t.kind, t.state, t.opened_at,
		       (SELECT count(*)::int FROM messages m WHERE m.thread_id = t.id),
		       (SELECT max(m.sent_at) FROM messages m WHERE m.thread_id = t.id)
		FROM threads t WHERE t.case_id = $1 ORDER BY t.opened_at DESC`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ThreadRow
	for rows.Next() {
		var t ThreadRow
		if scanErr := rows.Scan(&t.ID, &t.Kind, &t.State, &t.OpenedAt, &t.MsgCount, &t.LastAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repo) legalForCase(ctx context.Context, caseID string) ([]LegalRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, type, status, lawyer_id, deadline, created_at, summary
		FROM legal_requests WHERE case_id = $1 ORDER BY created_at DESC`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LegalRow
	for rows.Next() {
		var l LegalRow
		if scanErr := rows.Scan(&l.ID, &l.Type, &l.Status, &l.LawyerID, &l.Deadline, &l.CreatedAt, &l.Summary); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ── Başvurular (triyaj kuyruğu) ───────────────────────────────────────────

// ApplicationRow — başvuru satırı.
type ApplicationRow struct {
	ID          string
	Category    string
	Description string
	Contact     string
	Anonymous   bool
	Status      string
	Priority    string
	Score       int
	SLAHours    int
	TriagedAt   *time.Time
	CreatedAt   time.Time
	Overdue     bool
}

// Applications — triyaj kuyruğu.
func (r *Repo) Applications(ctx context.Context, status string, limit int) ([]ApplicationRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, category, description, contact, anonymous, status, priority, score,
		       sla_hours, triaged_at, created_at,
		       (status = 'triaged' AND triaged_at + make_interval(hours => sla_hours) < now()) AS overdue
		FROM applications
		WHERE ($1 = '' OR status = $1)
		ORDER BY
		  CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END,
		  created_at DESC
		LIMIT $2`, status, limit)
	if err != nil {
		return nil, fmt.Errorf("başvurular: %w", err)
	}
	defer rows.Close()
	var out []ApplicationRow
	for rows.Next() {
		var a ApplicationRow
		if scanErr := rows.Scan(&a.ID, &a.Category, &a.Description, &a.Contact, &a.Anonymous,
			&a.Status, &a.Priority, &a.Score, &a.SLAHours, &a.TriagedAt, &a.CreatedAt, &a.Overdue); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ── Mesajlaşma ────────────────────────────────────────────────────────────

// ThreadListRow — görüşme listesi.
type ThreadListRow struct {
	ID           string
	CaseID       string
	Kind         string
	State        string
	OpenedAt     time.Time
	MsgCount     int
	LastAt       *time.Time
	LastBody     string
	Participants int
}

// Threads — tüm görüşmeler.
func (r *Repo) Threads(ctx context.Context, limit int) ([]ThreadListRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.id::text, coalesce(t.case_id::text,''), t.kind, t.state, t.opened_at,
		       (SELECT count(*)::int FROM messages m WHERE m.thread_id = t.id),
		       (SELECT max(m.sent_at) FROM messages m WHERE m.thread_id = t.id),
		       coalesce((SELECT m.body FROM messages m WHERE m.thread_id = t.id ORDER BY m.sent_at DESC LIMIT 1),''),
		       (SELECT count(*)::int FROM thread_participants p WHERE p.thread_id = t.id)
		FROM threads t ORDER BY t.opened_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("görüşmeler: %w", err)
	}
	defer rows.Close()
	var out []ThreadListRow
	for rows.Next() {
		var t ThreadListRow
		if scanErr := rows.Scan(&t.ID, &t.CaseID, &t.Kind, &t.State, &t.OpenedAt,
			&t.MsgCount, &t.LastAt, &t.LastBody, &t.Participants); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MessageBox — görüşme mesajı (görünüm).
type MessageBox struct {
	ID       string
	SenderID string
	Body     string
	SentAt   time.Time
	ReadAt   *time.Time
}

// ThreadMessages — görüşme mesajları.
func (r *Repo) ThreadMessages(ctx context.Context, threadID string, limit int) ([]MessageBox, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, sender_id, body, sent_at, read_at FROM messages
		WHERE thread_id = $1 ORDER BY sent_at ASC LIMIT $2`, threadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MessageBox
	for rows.Next() {
		var m MessageBox
		if scanErr := rows.Scan(&m.ID, &m.SenderID, &m.Body, &m.SentAt, &m.ReadAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ── Funding ───────────────────────────────────────────────────────────────

// CampaignRow — kampanya satırı.
type CampaignRow struct {
	ID          string
	Slug        string
	Title       string
	GoalMinor   int64
	RaisedMinor int64
	State       string
	Progress    int
	DonationCnt int
}

// Campaigns — kampanya listesi.
func (r *Repo) Campaigns(ctx context.Context, limit int) ([]CampaignRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, slug, title, goal_minor, raised_minor, state,
		       CASE WHEN goal_minor > 0 THEN LEAST(100, (raised_minor * 100 / goal_minor)::int) ELSE 0 END,
		       (SELECT count(*)::int FROM donations d WHERE d.campaign_id = c.id AND d.status = 'succeeded')
		FROM campaigns c ORDER BY starts_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("kampanyalar: %w", err)
	}
	defer rows.Close()
	var out []CampaignRow
	for rows.Next() {
		var c CampaignRow
		if scanErr := rows.Scan(&c.ID, &c.Slug, &c.Title, &c.GoalMinor, &c.RaisedMinor,
			&c.State, &c.Progress, &c.DonationCnt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DonationRow — bağış satırı.
type DonationRow struct {
	ID          string
	CampaignID  string
	Campaign    string
	AmountMinor int64
	Currency    string
	Status      string
	Anonymous   bool
	Refunded    int64
	CreatedAt   time.Time
}

// Donations — son bağışlar.
func (r *Repo) Donations(ctx context.Context, limit int) ([]DonationRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.campaign_id::text, coalesce(c.title,''), d.amount_minor, d.currency,
		       d.status, d.anonymous, d.refunded_minor, d.created_at
		FROM donations d LEFT JOIN campaigns c ON c.id = d.campaign_id
		ORDER BY d.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DonationRow
	for rows.Next() {
		var d DonationRow
		if scanErr := rows.Scan(&d.ID, &d.CampaignID, &d.Campaign, &d.AmountMinor, &d.Currency,
			&d.Status, &d.Anonymous, &d.Refunded, &d.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ── Legal ─────────────────────────────────────────────────────────────────

// LegalListRow — hukuki talep listesi satırı.
type LegalListRow struct {
	ID        string
	CaseID    string
	Type      string
	Status    string
	Summary   string
	LawyerID  string
	Deadline  *time.Time
	CreatedAt time.Time
	DaysLeft  *int
}

// LegalRequests — hukuki talepler.
func (r *Repo) LegalRequests(ctx context.Context, status string, limit int) ([]LegalListRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, coalesce(case_id::text,''), type, status, summary, lawyer_id, deadline, created_at,
		       CASE WHEN deadline IS NOT NULL
		            THEN EXTRACT(DAY FROM (deadline - now()))::int END
		FROM legal_requests
		WHERE ($1 = '' OR status = $1)
		ORDER BY
		  CASE status WHEN 'open' THEN 0 WHEN 'matched' THEN 1 WHEN 'active' THEN 2 ELSE 3 END,
		  deadline NULLS LAST
		LIMIT $2`, status, limit)
	if err != nil {
		return nil, fmt.Errorf("hukuki talepler: %w", err)
	}
	defer rows.Close()
	var out []LegalListRow
	for rows.Next() {
		var l LegalListRow
		if scanErr := rows.Scan(&l.ID, &l.CaseID, &l.Type, &l.Status, &l.Summary,
			&l.LawyerID, &l.Deadline, &l.CreatedAt, &l.DaysLeft); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ── İçerik ────────────────────────────────────────────────────────────────

// ArticleRow — makale listesi satırı.
type ArticleRow struct {
	ID          string
	Slug        string
	Locale      string
	Title       string
	State       string
	ReadingTime int
	PublishedAt *time.Time
	CreatedAt   time.Time
}

// Articles — tüm makaleler (yönetim).
func (r *Repo) Articles(ctx context.Context, limit int) ([]ArticleRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, slug, locale, title, state,
		       GREATEST(1, (array_length(regexp_split_to_array(trim(body), '\s+'), 1) / 200)),
		       published_at, created_at
		FROM articles ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("makaleler: %w", err)
	}
	defer rows.Close()
	var out []ArticleRow
	for rows.Next() {
		var a ArticleRow
		if scanErr := rows.Scan(&a.ID, &a.Slug, &a.Locale, &a.Title, &a.State,
			&a.ReadingTime, &a.PublishedAt, &a.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ── Genel sayaçlar (üst bar) ───────────────────────────────────────────────

// Counts — başlık sayaçları.
type Counts struct {
	PendingApps  int
	OpenCases    int
	UpcomingAppt int
	UnreadMsgs   int
	LegalOpen    int
	EvidenceTot  int
}

// CountsAll — tek turda sayaçlar.
func (r *Repo) CountsAll(ctx context.Context) (Counts, error) {
	var c Counts
	err := r.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*)::int FROM applications WHERE status = 'new'),
		  (SELECT count(*)::int FROM cases WHERE state <> 'closed'),
		  (SELECT count(*)::int FROM appointments WHERE status = 'scheduled' AND starts_at > now()),
		  (SELECT count(*)::int FROM messages WHERE read_at IS NULL),
		  (SELECT count(*)::int FROM legal_requests WHERE status IN ('open','matched','active')),
		  (SELECT count(*)::int FROM evidence_items)`).
		Scan(&c.PendingApps, &c.OpenCases, &c.UpcomingAppt, &c.UnreadMsgs, &c.LegalOpen, &c.EvidenceTot)
	return c, err
}

// ── Kullanıcı seçicileri ──────────────────────────────────────────────────

// UserOption — açılır listede kullanıcı satırı.
type UserOption struct {
	ID          string
	DisplayName string
	Email       string
}

// Label — "Ad (e-posta)" biçiminde görünen ad.
func (u UserOption) Label() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Email
}

// Users — etkin kullanıcılar (atama/görüşme seçicileri).
func (r *Repo) Users(ctx context.Context, limit int) ([]UserOption, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, display_name, email
		FROM users
		WHERE is_active
		ORDER BY created_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserOption
	for rows.Next() {
		var u UserOption
		if scanErr := rows.Scan(&u.ID, &u.DisplayName, &u.Email); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
