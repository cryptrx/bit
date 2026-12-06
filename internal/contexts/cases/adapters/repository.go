// Package adapters — cases bağlamının PostgreSQL depoları.
package adapters

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

// --- Başvuru deposu ---

// PgApplicationRepo — AppRepository portunun PostgreSQL uygulaması.
type PgApplicationRepo struct{ pool *pgxpool.Pool }

// NewPgApplicationRepo — havuzla üretir.
func NewPgApplicationRepo(pool *pgxpool.Pool) *PgApplicationRepo {
	return &PgApplicationRepo{pool: pool}
}

// Create — başvuruyu ekler.
func (r *PgApplicationRepo) Create(ctx context.Context, a domain.Application) (string, error) {
	const q = `INSERT INTO applications
		(applicant_id, category, description, contact, anonymous, status, score, priority, sla_hours, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id::text`
	var id string
	err := r.pool.QueryRow(ctx, q,
		a.ApplicantID, string(a.Category), a.Description, a.Contact, a.Anonymous,
		string(a.Status), a.Score, string(a.Priority), a.SLAHours, a.CreatedAt,
	).Scan(&id)
	return id, err
}

// Get — id ile başvuru.
func (r *PgApplicationRepo) Get(ctx context.Context, id string) (domain.Application, error) {
	const q = `SELECT id::text, applicant_id, category, description, contact, anonymous,
		status, score, priority, sla_hours, triaged_at, created_at FROM applications WHERE id = $1`
	return scanApplication(r.pool.QueryRow(ctx, q, id))
}

// Update — başvuruyu günceller.
func (r *PgApplicationRepo) Update(ctx context.Context, a domain.Application) error {
	const q = `UPDATE applications SET status=$2, score=$3, priority=$4, sla_hours=$5,
		triaged_at=$6, updated_at=now() WHERE id=$1`
	_, err := r.pool.Exec(ctx, q, a.ID, string(a.Status), a.Score, string(a.Priority), a.SLAHours, a.TriagedAt)
	return err
}

// List — duruma göre listeler.
func (r *PgApplicationRepo) List(ctx context.Context, status string, limit, offset int) ([]domain.Application, error) {
	const q = `SELECT id::text, applicant_id, category, description, contact, anonymous,
		status, score, priority, sla_hours, triaged_at, created_at FROM applications
		WHERE ($1 = '' OR status = $1) ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, q, status, limit, offset)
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

func scanApplication(row pgx.Row) (domain.Application, error) {
	var (
		a         domain.Application
		category  string
		status    string
		priority  string
		triagedAt *time.Time
	)
	err := row.Scan(&a.ID, &a.ApplicantID, &category, &a.Description, &a.Contact, &a.Anonymous,
		&status, &a.Score, &priority, &a.SLAHours, &triagedAt, &a.CreatedAt)
	if err != nil {
		return domain.Application{}, err
	}
	a.Category = domain.Category(category)
	a.Status = domain.ApplicationStatus(status)
	a.Priority = domain.Priority(priority)
	a.TriagedAt = triagedAt
	return a, nil
}

// --- Vaka deposu ---

// PgCaseRepo — CaseRepository portunun PostgreSQL uygulaması.
type PgCaseRepo struct{ pool *pgxpool.Pool }

// NewPgCaseRepo — havuzla üretir.
func NewPgCaseRepo(pool *pgxpool.Pool) *PgCaseRepo { return &PgCaseRepo{pool: pool} }

// CreateCase — vaka ekler.
func (r *PgCaseRepo) CreateCase(ctx context.Context, c domain.Case) (string, error) {
	const q = `INSERT INTO cases (application_id, subject_id, category, state, priority, title, opened_at)
		VALUES (nullif($1,'')::uuid, $2, $3, $4, $5, $6, $7) RETURNING id::text`
	var id string
	err := r.pool.QueryRow(ctx, q,
		c.ApplicationID, c.SubjectID, string(c.Category), string(c.State), string(c.Priority), c.Title, c.OpenedAt,
	).Scan(&id)
	return id, err
}

// GetCase — id ile vaka.
func (r *PgCaseRepo) GetCase(ctx context.Context, id string) (domain.Case, error) {
	const q = `SELECT id::text, coalesce(application_id::text,''), subject_id, category, state, priority,
		title, opened_at, closed_at FROM cases WHERE id = $1`
	var (
		c      domain.Case
		cat    string
		state  string
		pri    string
		closed *time.Time
	)
	err := r.pool.QueryRow(ctx, q, id).Scan(&c.ID, &c.ApplicationID, &c.SubjectID, &cat, &state, &pri,
		&c.Title, &c.OpenedAt, &closed)
	if err != nil {
		return domain.Case{}, err
	}
	c.Category, c.State, c.Priority, c.ClosedAt = domain.Category(cat), domain.CaseState(state), domain.Priority(pri), closed
	return c, nil
}

// UpdateCase — vaka durumunu günceller.
func (r *PgCaseRepo) UpdateCase(ctx context.Context, c domain.Case) error {
	const q = `UPDATE cases SET state=$2, closed_at=$3 WHERE id=$1`
	_, err := r.pool.Exec(ctx, q, c.ID, string(c.State), c.ClosedAt)
	return err
}

// ListCases — duruma göre listeler.
func (r *PgCaseRepo) ListCases(ctx context.Context, state string, limit, offset int) ([]domain.Case, error) {
	const q = `SELECT id::text, coalesce(application_id::text,''), subject_id, category, state, priority,
		title, opened_at, closed_at FROM cases
		WHERE ($1 = '' OR state = $1) ORDER BY opened_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, q, state, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Case
	for rows.Next() {
		var (
			c      domain.Case
			cat    string
			st     string
			pri    string
			closed *time.Time
		)
		if scanErr := rows.Scan(&c.ID, &c.ApplicationID, &c.SubjectID, &cat, &st, &pri,
			&c.Title, &c.OpenedAt, &closed); scanErr != nil {
			return nil, scanErr
		}
		c.Category, c.State, c.Priority, c.ClosedAt = domain.Category(cat), domain.CaseState(st), domain.Priority(pri), closed
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListAssignments — vaka atamaları.
func (r *PgCaseRepo) ListAssignments(ctx context.Context, caseID string) ([]domain.Assignment, error) {
	const q = `SELECT id::text, case_id::text, expert_id, role, assigned_at, ended_at
		FROM assignments WHERE case_id = $1`
	rows, err := r.pool.Query(ctx, q, caseID)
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

// CreateAssignment — atama ekler.
func (r *PgCaseRepo) CreateAssignment(ctx context.Context, a domain.Assignment) (string, error) {
	const q = `INSERT INTO assignments (case_id, expert_id, role, assigned_at)
		VALUES ($1,$2,$3,$4) RETURNING id::text`
	var id string
	err := r.pool.QueryRow(ctx, q, a.CaseID, a.ExpertID, string(a.Role), a.AssignedAt).Scan(&id)
	return id, err
}

// ListAppointments — uzmanın randevuları.
func (r *PgCaseRepo) ListAppointments(ctx context.Context, expertID string) ([]domain.Appointment, error) {
	const q = `SELECT id::text, case_id::text, expert_id, starts_at, duration_min, status
		FROM appointments WHERE expert_id = $1 AND status <> 'cancelled'`
	rows, err := r.pool.Query(ctx, q, expertID)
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

// CreateAppointment — randevu ekler.
func (r *PgCaseRepo) CreateAppointment(ctx context.Context, a domain.Appointment) (string, error) {
	const q = `INSERT INTO appointments (case_id, expert_id, starts_at, duration_min, status)
		VALUES ($1,$2,$3,$4,$5) RETURNING id::text`
	var id string
	err := r.pool.QueryRow(ctx, q, a.CaseID, a.ExpertID, a.StartsAt, a.DurationMin, a.Status).Scan(&id)
	return id, err
}

var _ application.CaseRepository = (*PgCaseRepo)(nil)
var _ application.AppRepository = (*PgApplicationRepo)(nil)
