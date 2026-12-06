// Package adapters — evidence bağlamının PostgreSQL depoları.
package adapters

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	evapp "github.com/cryptrx/bit/internal/contexts/evidence/application"
	evdom "github.com/cryptrx/bit/internal/contexts/evidence/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

// execer — havuz veya transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// --- evidence deposu ---

// PgEvidenceRepo — delil deposu.
type PgEvidenceRepo struct{ db execer }

// NewPgEvidenceRepo — havuzla.
func NewPgEvidenceRepo(pool *pgxpool.Pool) *PgEvidenceRepo { return &PgEvidenceRepo{db: pool} }

// Create — delil ekle.
func (r *PgEvidenceRepo) Create(ctx context.Context, e evdom.EvidenceItem) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO evidence_items
		(case_id, uploaded_by, filename, content_type, size_bytes, state, created_at)
		VALUES (nullif($1,'')::uuid, $2, $3, $4, $5, $6, $7) RETURNING id::text`,
		e.CaseID, e.UploadedBy, e.Filename, e.ContentType, e.Size, string(e.State), e.CreatedAt).Scan(&id)
	return id, err
}

// Get — delil getir.
func (r *PgEvidenceRepo) Get(ctx context.Context, id string) (evdom.EvidenceItem, error) {
	var (
		e      evdom.EvidenceItem
		caseID *string
		state  string
	)
	err := r.db.QueryRow(ctx, `SELECT id::text, case_id::text, uploaded_by, filename, content_type,
		size_bytes, state, digest, sha256, signature, public_key, sealed_at, created_at
		FROM evidence_items WHERE id = $1`, id).
		Scan(&e.ID, &caseID, &e.UploadedBy, &e.Filename, &e.ContentType, &e.Size, &state,
			&e.Digest, &e.SHA256, &e.Signature, &e.PublicKey, &e.SealedAt, &e.CreatedAt)
	if err != nil {
		return evdom.EvidenceItem{}, fmt.Errorf("delil bulunamadı: %w", err)
	}
	if caseID != nil {
		e.CaseID = *caseID
	}
	e.State = evdom.EvidenceState(state)
	return e, nil
}

// Update — delili güncelle (yalnız mühür alanları).
func (r *PgEvidenceRepo) Update(ctx context.Context, e evdom.EvidenceItem) error {
	_, err := r.db.Exec(ctx, `UPDATE evidence_items SET state=$2, digest=$3, sha256=$4,
		signature=$5, public_key=$6, sealed_at=$7 WHERE id=$1`,
		e.ID, string(e.State), e.Digest, e.SHA256, e.Signature, e.PublicKey, e.SealedAt)
	return err
}

// ListByCase — vaka delilleri.
func (r *PgEvidenceRepo) ListByCase(ctx context.Context, caseID string) ([]evdom.EvidenceItem, error) {
	rows, err := r.db.Query(ctx, `SELECT id::text FROM evidence_items WHERE case_id = $1 ORDER BY created_at DESC`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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
	out := make([]evdom.EvidenceItem, 0, len(ids))
	for _, id := range ids {
		e, getErr := r.Get(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		out = append(out, e)
	}
	return out, nil
}

// AddCustody — zincire ekle.
func (r *PgEvidenceRepo) AddCustody(ctx context.Context, c evdom.CustodyEntry) error {
	_, err := r.db.Exec(ctx, `INSERT INTO custody_entries (evidence_id, action, actor_id, at, note)
		VALUES ($1,$2,$3,$4,$5)`, c.EvidenceID, string(c.Action), c.ActorID, c.At, c.Note)
	return err
}

// ListCustody — zincir kayıtları.
func (r *PgEvidenceRepo) ListCustody(ctx context.Context, evidenceID string) ([]evdom.CustodyEntry, error) {
	rows, err := r.db.Query(ctx, `SELECT id::text, evidence_id::text, action, actor_id, at, note
		FROM custody_entries WHERE evidence_id = $1 ORDER BY at ASC`, evidenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []evdom.CustodyEntry
	for rows.Next() {
		var (
			c      evdom.CustodyEntry
			action string
		)
		if scanErr := rows.Scan(&c.ID, &c.EvidenceID, &action, &c.ActorID, &c.At, &c.Note); scanErr != nil {
			return nil, scanErr
		}
		c.Action = evdom.CustodyAction(action)
		out = append(out, c)
	}
	return out, rows.Err()
}

// --- Unit of Work ---

// EvidenceUoW — evidence transaction.
type EvidenceUoW struct{ pool *pgxpool.Pool }

// NewEvidenceUoW — üretir.
func NewEvidenceUoW(pool *pgxpool.Pool) *EvidenceUoW { return &EvidenceUoW{pool: pool} }

// Do — tek transaction.
func (u *EvidenceUoW) Do(ctx context.Context, fn func(ctx context.Context, tx evapp.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	adapter := evidenceTx{repo: &PgEvidenceRepo{db: tx}, ev: outbox.NewWithTx(tx)}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type evidenceTx struct {
	repo evapp.EvidenceRepository
	ev   evapp.EventPublisher
}

func (t evidenceTx) Evidence() evapp.EvidenceRepository { return t.repo }
func (t evidenceTx) Events() evapp.EventPublisher       { return t.ev }
