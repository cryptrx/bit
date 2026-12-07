// Package adapters — transaction sınırı (pgx.Tx) ve uzman sorgusu.
package adapters

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

// --- Unit of Work ---

// UoW — pgx transaction tabanlı unit of work.
type UoW struct{ pool *pgxpool.Pool }

// NewUoW — üretir.
func NewUoW(pool *pgxpool.Pool) *UoW { return &UoW{pool: pool} }

var _ application.UnitOfWork = (*UoW)(nil)

// Do — tek transaction içinde çalıştırır; hata olursa geri alır.
func (u *UoW) Do(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("transaction başlatılamadı: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // commit sonrası no-op

	adapter := &txAdapter{
		apps:  &txAppRepo{tx: tx},
		cases: &txCaseRepo{tx: tx},
		ev:    outbox.NewWithTx(tx),
	}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type txAdapter struct {
	apps  application.AppRepository
	cases application.CaseRepository
	ev    application.EventPublisher
}

func (a *txAdapter) Applications() application.AppRepository { return a.apps }
func (a *txAdapter) Cases() application.CaseRepository       { return a.cases }
func (a *txAdapter) Events() application.EventPublisher      { return a.ev }

// txAppRepo — pgx.Tx üzerinde başvuru deposu.
type txAppRepo struct{ tx pgx.Tx }

func (r *txAppRepo) Create(ctx context.Context, a domain.Application) (string, error) {
	const q = `INSERT INTO applications
		(applicant_id, category, description, contact, anonymous, status, score, priority, sla_hours, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id::text`
	var id string
	err := r.tx.QueryRow(ctx, q,
		a.ApplicantID, string(a.Category), a.Description, a.Contact, a.Anonymous,
		string(a.Status), a.Score, string(a.Priority), a.SLAHours, a.CreatedAt,
	).Scan(&id)
	return id, err
}

func (r *txAppRepo) Get(ctx context.Context, id string) (domain.Application, error) {
	const q = `SELECT id::text, applicant_id, category, description, contact, anonymous,
		status, score, priority, sla_hours, triaged_at, created_at FROM applications WHERE id = $1`
	return scanApplication(r.tx.QueryRow(ctx, q, id))
}

func (r *txAppRepo) Update(ctx context.Context, a domain.Application) error {
	const q = `UPDATE applications SET status=$2, score=$3, priority=$4, sla_hours=$5,
		triaged_at=$6, updated_at=now() WHERE id=$1`
	_, err := r.tx.Exec(ctx, q, a.ID, string(a.Status), a.Score, string(a.Priority), a.SLAHours, a.TriagedAt)
	return err
}

func (r *txAppRepo) List(ctx context.Context, status string, limit, offset int) ([]domain.Application, error) {
	const q = `SELECT id::text, applicant_id, category, description, contact, anonymous,
		status, score, priority, sla_hours, triaged_at, created_at FROM applications
		WHERE ($1 = '' OR status = $1) ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.tx.Query(ctx, q, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Application
	for rows.Next() {
		a, scanErr := scanApplication(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// txCaseRepo — pgx.Tx üzerinde vaka deposu.
type txCaseRepo struct{ tx pgx.Tx }

func (r *txCaseRepo) CreateCase(ctx context.Context, c domain.Case) (string, error) {
	const q = `INSERT INTO cases (application_id, subject_id, category, state, priority, title, opened_at)
		VALUES (nullif($1,'')::uuid, $2, $3, $4, $5, $6, $7) RETURNING id::text`
	var id string
	err := r.tx.QueryRow(ctx, q,
		c.ApplicationID, c.SubjectID, string(c.Category), string(c.State), string(c.Priority), c.Title, c.OpenedAt,
	).Scan(&id)
	return id, err
}

func (r *txCaseRepo) GetCase(ctx context.Context, id string) (domain.Case, error) {
	const q = `SELECT id::text, coalesce(application_id::text,''), subject_id, category, state, priority,
		title, opened_at, closed_at FROM cases WHERE id = $1`
	var (
		c     domain.Case
		cat   string
		state string
		pri   string
	)
	err := r.tx.QueryRow(ctx, q, id).Scan(&c.ID, &c.ApplicationID, &c.SubjectID, &cat, &state, &pri,
		&c.Title, &c.OpenedAt, &c.ClosedAt)
	if err != nil {
		return domain.Case{}, err
	}
	c.Category, c.State, c.Priority = domain.Category(cat), domain.CaseState(state), domain.Priority(pri)
	return c, nil
}

func (r *txCaseRepo) UpdateCase(ctx context.Context, c domain.Case) error {
	const q = `UPDATE cases SET state=$2, closed_at=$3 WHERE id=$1`
	_, err := r.tx.Exec(ctx, q, c.ID, string(c.State), c.ClosedAt)
	return err
}

func (r *txCaseRepo) ListCases(ctx context.Context, state string, limit, offset int) ([]domain.Case, error) {
	const q = `SELECT id::text, coalesce(application_id::text,''), subject_id, category, state, priority,
		title, opened_at, closed_at FROM cases
		WHERE ($1 = '' OR state = $1) ORDER BY opened_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.tx.Query(ctx, q, state, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Case
	for rows.Next() {
		var (
			c   domain.Case
			cat string
			st  string
			pri string
		)
		if scanErr := rows.Scan(&c.ID, &c.ApplicationID, &c.SubjectID, &cat, &st, &pri,
			&c.Title, &c.OpenedAt, &c.ClosedAt); scanErr != nil {
			return nil, scanErr
		}
		c.Category, c.State, c.Priority = domain.Category(cat), domain.CaseState(st), domain.Priority(pri)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *txCaseRepo) ListAssignments(ctx context.Context, caseID string) ([]domain.Assignment, error) {
	const q = `SELECT id::text, case_id::text, expert_id, role, assigned_at, ended_at
		FROM assignments WHERE case_id = $1`
	rows, err := r.tx.Query(ctx, q, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Assignment
	for rows.Next() {
		var (
			a    domain.Assignment
			role string
		)
		if scanErr := rows.Scan(&a.ID, &a.CaseID, &a.ExpertID, &role, &a.AssignedAt, &a.EndedAt); scanErr != nil {
			return nil, scanErr
		}
		a.Role = domain.AssignmentRole(role)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *txCaseRepo) CreateAssignment(ctx context.Context, a domain.Assignment) (string, error) {
	const q = `INSERT INTO assignments (case_id, expert_id, role, assigned_at)
		VALUES ($1,$2,$3,$4) RETURNING id::text`
	var id string
	err := r.tx.QueryRow(ctx, q, a.CaseID, a.ExpertID, string(a.Role), a.AssignedAt).Scan(&id)
	return id, err
}

func (r *txCaseRepo) ListAppointments(ctx context.Context, expertID string) ([]domain.Appointment, error) {
	const q = `SELECT id::text, case_id::text, expert_id, starts_at, duration_min, status
		FROM appointments WHERE expert_id = $1 AND status <> 'cancelled'`
	rows, err := r.tx.Query(ctx, q, expertID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Appointment
	for rows.Next() {
		var a domain.Appointment
		if scanErr := rows.Scan(&a.ID, &a.CaseID, &a.ExpertID, &a.StartsAt, &a.DurationMin, &a.Status); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *txCaseRepo) CreateAppointment(ctx context.Context, a domain.Appointment) (string, error) {
	const q = `INSERT INTO appointments (case_id, expert_id, starts_at, duration_min, status)
		VALUES ($1,$2,$3,$4,$5) RETURNING id::text`
	var id string
	err := r.tx.QueryRow(ctx, q, a.CaseID, a.ExpertID, a.StartsAt, a.DurationMin, a.Status).Scan(&id)
	return id, err
}

// --- Uzman sorgusu (identity bağlamı henüz yoksa sabit kadro) ---

// StaticExperts — geliştirme için sabit uzman kadrosu.
// Üretimde identity bağlamına HTTP/gRPC ile bağlanacak (port aynı kalır).
type StaticExperts struct {
	Experts map[string]domain.Expert
}

// NewStaticExperts — varsayılan kadro.
func NewStaticExperts() *StaticExperts {
	return &StaticExperts{Experts: map[string]domain.Expert{
		"expert-1": {ID: "expert-1", Role: domain.RoleExpert, Active: true, MaxLoad: 10},
		"lawyer-1": {ID: "lawyer-1", Role: domain.RoleLawyer, Active: true, MaxLoad: 15},
	}}
}

// GetExpert — uzmanı döner.
func (s *StaticExperts) GetExpert(_ context.Context, id string) (domain.Expert, error) {
	e, ok := s.Experts[id]
	if !ok {
		return domain.Expert{}, errors.New("uzman bulunamadı")
	}
	return e, nil
}

// UserExperts — users tablosundan uzman kadrosu (identity bağlamının
// geliştirme aşamasındaki çözümü; üretimde servis çağrısına dönüşür).
type UserExperts struct{ pool *pgxpool.Pool }

// NewUserExperts — havuzdan okuyan kadro üretir.
func NewUserExperts(pool *pgxpool.Pool) *UserExperts { return &UserExperts{pool: pool} }

// GetExpert — etkin kullanıcıyı uzman olarak döner.
func (u *UserExperts) GetExpert(ctx context.Context, id string) (domain.Expert, error) {
	var (
		active bool
		role   string
	)
	err := u.pool.QueryRow(ctx,
		`SELECT is_active, COALESCE((SELECT role FROM assignments WHERE expert_id = $1 LIMIT 1), 'expert')
		 FROM users WHERE id = $1::uuid`, id).
		Scan(&active, &role)
	if err != nil {
		return domain.Expert{}, errors.New("uzman bulunamadı")
	}
	return domain.Expert{ID: id, Role: domain.AssignmentRole(role), Active: active, MaxLoad: 15}, nil
}
