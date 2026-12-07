// Package adapters — legal bağlamı PostgreSQL deposu + UoW.
package adapters

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/legal/application"
	"github.com/cryptrx/bit/internal/contexts/legal/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

// execer — havuz veya transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PgRequestRepo — talep deposu.
type PgRequestRepo struct{ db execer }

// NewPgRequestRepo — havuzla.
func NewPgRequestRepo(pool *pgxpool.Pool) *PgRequestRepo { return &PgRequestRepo{db: pool} }

// Create — talep ekle.
func (r *PgRequestRepo) Create(ctx context.Context, req domain.LegalRequest) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO legal_requests
		(case_id, requester_id, type, summary, status, lawyer_id, deadline, created_at)
		VALUES (nullif($1,'')::uuid, $2, $3, $4, $5, $6, $7, $8) RETURNING id::text`,
		req.CaseID, req.RequesterID, string(req.Type), req.Summary, string(req.Status),
		req.LawyerID, req.Deadline, req.CreatedAt).Scan(&id)
	return id, err
}

// Get — talep getir.
func (r *PgRequestRepo) Get(ctx context.Context, id string) (domain.LegalRequest, error) {
	var (
		req    domain.LegalRequest
		caseID *string
		typ    string
		status string
	)
	err := r.db.QueryRow(ctx, `SELECT id::text, case_id::text, requester_id, type, summary, status,
		lawyer_id, deadline, created_at, closed_at FROM legal_requests WHERE id = $1`, id).
		Scan(&req.ID, &caseID, &req.RequesterID, &typ, &req.Summary, &status,
			&req.LawyerID, &req.Deadline, &req.CreatedAt, &req.ClosedAt)
	if err != nil {
		return domain.LegalRequest{}, fmt.Errorf("talep bulunamadı: %w", err)
	}
	if caseID != nil {
		req.CaseID = *caseID
	}
	req.Type, req.Status = domain.RequestType(typ), domain.Status(status)
	return req, nil
}

// Update — talep güncelle.
func (r *PgRequestRepo) Update(ctx context.Context, req domain.LegalRequest) error {
	_, err := r.db.Exec(ctx, `UPDATE legal_requests SET status=$2, lawyer_id=$3, closed_at=$4 WHERE id=$1`,
		req.ID, string(req.Status), req.LawyerID, req.ClosedAt)
	return err
}

// ListOpen — açık talepler.
func (r *PgRequestRepo) ListOpen(ctx context.Context, limit int) ([]domain.LegalRequest, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `SELECT id::text FROM legal_requests WHERE status <> 'closed'
		ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.collect(ctx, rows)
}

// ListByLawyer — avukatın talepleri.
func (r *PgRequestRepo) ListByLawyer(ctx context.Context, lawyerID string) ([]domain.LegalRequest, error) {
	rows, err := r.db.Query(ctx, `SELECT id::text FROM legal_requests WHERE lawyer_id = $1
		ORDER BY created_at DESC LIMIT 100`, lawyerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return r.collect(ctx, rows)
}

func (r *PgRequestRepo) collect(ctx context.Context, rows pgx.Rows) ([]domain.LegalRequest, error) {
	var ids []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, scanErr
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]domain.LegalRequest, 0, len(ids))
	for _, id := range ids {
		req, getErr := r.Get(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		out = append(out, req)
	}
	return out, nil
}

// UoW — legal transaction.
type UoW struct{ pool *pgxpool.Pool }

// NewUoW — üretir.
func NewUoW(pool *pgxpool.Pool) *UoW { return &UoW{pool: pool} }

// Do — tek transaction.
func (u *UoW) Do(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	adapter := legalTx{reqs: &PgRequestRepo{db: tx}, ev: outbox.NewWithTx(tx)}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type legalTx struct {
	reqs application.RequestRepository
	ev   application.EventPublisher
}

func (t legalTx) Requests() application.RequestRepository { return t.reqs }
func (t legalTx) Events() application.EventPublisher      { return t.ev }

// StaticLawyers — geliştirme kadrosu (identity bağlamına taşınacak).
type StaticLawyers struct{ Lawyers map[string]domain.Lawyer }

// NewStaticLawyers — varsayılan kadro.
func NewStaticLawyers() *StaticLawyers {
	return &StaticLawyers{Lawyers: map[string]domain.Lawyer{
		"lawyer-1": {ID: "lawyer-1", Active: true, Verified: true, MaxCases: 12},
		"lawyer-2": {ID: "lawyer-2", Active: true, Verified: true, MaxCases: 8,
			Specialties: []domain.RequestType{domain.TypeCompensation, domain.TypeWrongfulTermination}},
	}}
}

// GetLawyer — avukat döner.
func (s *StaticLawyers) GetLawyer(_ context.Context, id string) (domain.Lawyer, error) {
	l, ok := s.Lawyers[id]
	if !ok {
		return domain.Lawyer{}, fmt.Errorf("avukat bulunamadı: %s", id)
	}
	return l, nil
}

// UserLawyers — users tablosundan avukat kadrosu (identity bağlamının
// geliştirme aşamasındaki çözümü; üretimde servis çağrısına dönüşür).
type UserLawyers struct{ pool *pgxpool.Pool }

// NewUserLawyers — havuzdan okuyan kadro üretir.
func NewUserLawyers(pool *pgxpool.Pool) *UserLawyers { return &UserLawyers{pool: pool} }

// GetLawyer — etkin kullanıcıyı avukat olarak döner.
func (u *UserLawyers) GetLawyer(ctx context.Context, id string) (domain.Lawyer, error) {
	var active bool
	err := u.pool.QueryRow(ctx,
		`SELECT is_active FROM users WHERE id = $1::uuid`, id).Scan(&active)
	if err != nil {
		return domain.Lawyer{}, fmt.Errorf("avukat bulunamadı: %s", id)
	}
	return domain.Lawyer{ID: id, Active: active, Verified: true, MaxCases: 12}, nil
}
