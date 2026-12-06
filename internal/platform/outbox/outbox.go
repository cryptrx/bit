// Package outbox — olayların PostgreSQL outbox tablosuna yazılması.
//
// Use case ile AYNI transaction içinde yazılmalıdır ki olay kaybolmasın.
// Bu paket, `events.Publisher` portunun tek implementasyonudur.
package outbox

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Execer — *pgxpool.Pool ve pgx.Tx'in ortak alt kümesi.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Publisher — Execer üzerinden outbox'a yazar (havuz veya transaction).
type Publisher struct {
	db Execer
}

// New — havuzla publisher üretir.
func New(pool *pgxpool.Pool) *Publisher { return &Publisher{db: pool} }

// NewWithTx — transaction içinde yazmak için.
func NewWithTx(tx pgx.Tx) *Publisher { return &Publisher{db: tx} }

// Publish — olayları outbox'a ekler.
func (p *Publisher) Publish(ctx context.Context, evs ...events.Event) error {
	const q = `INSERT INTO platform_outbox (event_type, aggregate_id, payload) VALUES ($1, $2, $3)`

	for _, ev := range evs {
		payload := ev.Payload
		if payload == nil {
			payload = map[string]string{}
		}
		if _, err := p.db.Exec(ctx, q, ev.Type, ev.AggregateID, payload); err != nil {
			return fmt.Errorf("outbox yazımı (%s): %w", ev.Type, err)
		}
	}
	return nil
}

var _ events.Publisher = (*Publisher)(nil)
