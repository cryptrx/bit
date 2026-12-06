// Package adapters — comms + evidence PostgreSQL depoları ve transaction.
package adapters

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	commsapp "github.com/cryptrx/bit/internal/contexts/comms/application"
	commsdom "github.com/cryptrx/bit/internal/contexts/comms/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

// execer — havuz veya transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// --- comms depoları ---

// PgThreadRepo — görüşme deposu.
type PgThreadRepo struct{ db execer }

// NewPgThreadRepo — havuzla.
func NewPgThreadRepo(pool *pgxpool.Pool) *PgThreadRepo { return &PgThreadRepo{db: pool} }

// CreateThread — görüşme + katılımcılar.
func (r *PgThreadRepo) CreateThread(ctx context.Context, t commsdom.Thread) (string, error) {
	var id string
	err := r.db.QueryRow(ctx,
		`INSERT INTO threads (case_id, kind, state, opened_at) VALUES (nullif($1,'')::uuid, $2, $3, $4) RETURNING id::text`,
		t.CaseID, string(t.Kind), string(t.State), t.OpenedAt).Scan(&id)
	if err != nil {
		return "", err
	}
	for userID, role := range t.Participants {
		if _, partErr := r.db.Exec(ctx,
			`INSERT INTO thread_participants (thread_id, user_id, role) VALUES ($1,$2,$3)`,
			id, userID, role); partErr != nil {
			return "", partErr
		}
	}
	return id, nil
}

// GetThread — görüşme + katılımcılar.
func (r *PgThreadRepo) GetThread(ctx context.Context, id string) (commsdom.Thread, error) {
	var (
		t      commsdom.Thread
		caseID *string
		kind   string
		state  string
	)
	err := r.db.QueryRow(ctx,
		`SELECT id::text, case_id::text, kind, state, opened_at, closed_at FROM threads WHERE id = $1`, id).
		Scan(&t.ID, &caseID, &kind, &state, &t.OpenedAt, &t.ClosedAt)
	if err != nil {
		return commsdom.Thread{}, fmt.Errorf("görüşme bulunamadı: %w", err)
	}
	if caseID != nil {
		t.CaseID = *caseID
	}
	t.Kind, t.State = commsdom.ThreadKind(kind), commsdom.ThreadState(state)
	t.Participants = map[string]string{}

	rows, err := r.db.Query(ctx, `SELECT user_id, role FROM thread_participants WHERE thread_id = $1`, id)
	if err != nil {
		return commsdom.Thread{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID, role string
		if scanErr := rows.Scan(&userID, &role); scanErr != nil {
			return commsdom.Thread{}, scanErr
		}
		t.Participants[userID] = role
	}
	return t, rows.Err()
}

// UpdateThread — durum güncelle.
func (r *PgThreadRepo) UpdateThread(ctx context.Context, t commsdom.Thread) error {
	_, err := r.db.Exec(ctx, `UPDATE threads SET state=$2, closed_at=$3 WHERE id=$1`,
		t.ID, string(t.State), t.ClosedAt)
	return err
}

// ListThreadsFor — kullanıcının görüşmeleri.
func (r *PgThreadRepo) ListThreadsFor(ctx context.Context, userID string, limit int) ([]commsdom.Thread, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT t.id::text FROM threads t
		JOIN thread_participants p ON p.thread_id = t.id AND p.user_id = $1
		ORDER BY t.opened_at DESC LIMIT $2`, userID, limit)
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
	out := make([]commsdom.Thread, 0, len(ids))
	for _, id := range ids {
		t, getErr := r.GetThread(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		out = append(out, t)
	}
	return out, nil
}

// PgMessageRepo — mesaj deposu.
type PgMessageRepo struct{ db execer }

// NewPgMessageRepo — havuzla.
func NewPgMessageRepo(pool *pgxpool.Pool) *PgMessageRepo { return &PgMessageRepo{db: pool} }

// Add — mesaj ekle.
func (r *PgMessageRepo) Add(ctx context.Context, m commsdom.Message) (string, error) {
	var id string
	err := r.db.QueryRow(ctx,
		`INSERT INTO messages (thread_id, sender_id, body, sent_at) VALUES ($1,$2,$3,$4) RETURNING id::text`,
		m.ThreadID, m.SenderID, m.Body, m.SentAt).Scan(&id)
	return id, err
}

// List — görüşme mesajları.
func (r *PgMessageRepo) List(ctx context.Context, threadID string, limit int) ([]commsdom.Message, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.db.Query(ctx,
		`SELECT id::text, thread_id::text, sender_id, body, sent_at, read_at FROM messages
		 WHERE thread_id = $1 ORDER BY sent_at ASC LIMIT $2`, threadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []commsdom.Message
	for rows.Next() {
		var m commsdom.Message
		if scanErr := rows.Scan(&m.ID, &m.ThreadID, &m.SenderID, &m.Body, &m.SentAt, &m.ReadAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkRead — okundu işaretle.
func (r *PgMessageRepo) MarkRead(ctx context.Context, messageID string, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE messages SET read_at=$2 WHERE id=$1 AND read_at IS NULL`, messageID, at)
	return err
}

// --- Unit of Work ---

// CommsUoW — comms transaction.
type CommsUoW struct{ pool *pgxpool.Pool }

// NewCommsUoW — üretir.
func NewCommsUoW(pool *pgxpool.Pool) *CommsUoW { return &CommsUoW{pool: pool} }

// Do — tek transaction.
func (u *CommsUoW) Do(ctx context.Context, fn func(ctx context.Context, tx commsapp.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	adapter := commsTx{
		threads: &PgThreadRepo{db: tx},
		msgs:    &PgMessageRepo{db: tx},
		ev:      outbox.NewWithTx(tx),
	}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type commsTx struct {
	threads commsapp.ThreadRepository
	msgs    commsapp.MessageRepository
	ev      commsapp.EventPublisher
}

func (t commsTx) Threads() commsapp.ThreadRepository   { return t.threads }
func (t commsTx) Messages() commsapp.MessageRepository { return t.msgs }
func (t commsTx) Events() commsapp.EventPublisher      { return t.ev }
