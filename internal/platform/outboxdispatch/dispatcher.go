// Package outboxdispatch — outbox olaylarını abonelere dağıtan atomik işçi.
//
// Tasarım: SELECT ... FOR UPDATE SKIP LOCKED ile yarışsız tüketim; aynı
// transaction içinde published_at işaretlenir. Çoklu replika güvenlidir.
package outboxdispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Handler — olay tüketicisi.
type Handler func(ctx context.Context, eventType, aggregateID string, payload map[string]string) error

// Dispatcher — outbox dağıtıcısı.
type Dispatcher struct {
	pool     *pgxpool.Pool
	handlers map[string]Handler
	batch    int
}

// New — dağıtıcı üretir.
func New(pool *pgxpool.Pool) *Dispatcher {
	return &Dispatcher{pool: pool, handlers: map[string]Handler{}, batch: 100}
}

// On — olay tipine abone olur ("*" joker).
func (d *Dispatcher) On(eventType string, h Handler) *Dispatcher {
	d.handlers[eventType] = h
	return d
}

// pending — dağıtılacak olay.
type pending struct {
	id        int64
	eventType string
	aggregate string
	payload   map[string]string
	attempts  int
}

// RunOnce — bir tur işler; işlenen olay sayısını döner.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("dispatcher tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, event_type, aggregate_id, payload, attempts
		FROM platform_outbox
		WHERE published_at IS NULL AND attempts < 10
		ORDER BY id
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, d.batch)
	if err != nil {
		return 0, fmt.Errorf("dispatcher select: %w", err)
	}

	var items []pending
	for rows.Next() {
		var (
			p       pending
			rawJSON []byte
		)
		if scanErr := rows.Scan(&p.id, &p.eventType, &p.aggregate, &rawJSON, &p.attempts); scanErr != nil {
			rows.Close()
			return 0, scanErr
		}
		_ = json.Unmarshal(rawJSON, &p.payload)
		items = append(items, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	processed := 0
	for _, it := range items {
		if dispatchErr := d.dispatch(ctx, it); dispatchErr != nil {
			// deneme sayacını artır; 10'da ölü mektup
			slog.Warn("outbox dağıtım hatası", "event", it.eventType, "id", it.id, "err", dispatchErr)
			_, _ = tx.Exec(ctx, `UPDATE platform_outbox SET attempts = attempts + 1 WHERE id = $1`, it.id)
			continue
		}
		if _, markErr := tx.Exec(ctx,
			`UPDATE platform_outbox SET published_at = now() WHERE id = $1`, it.id); markErr != nil {
			return processed, markErr
		}
		processed++
	}

	if err := tx.Commit(ctx); err != nil {
		return processed, err
	}
	return processed, nil
}

func (d *Dispatcher) dispatch(ctx context.Context, it pending) error {
	if h, ok := d.handlers[it.eventType]; ok {
		return h(ctx, it.eventType, it.aggregate, it.payload)
	}
	if h, ok := d.handlers["*"]; ok {
		return h(ctx, it.eventType, it.aggregate, it.payload)
	}
	return nil // abone yok → işlenmiş say (ileride abone eklenirse yeniden oynatılamaz; bilinçli)
}

// Run — sürekli döngü (ctx iptal edilene kadar).
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			n, err := d.RunOnce(ctx)
			if err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("outbox turu", "err", err)
			}
			if n > 0 {
				slog.Info("outbox dağıtıldı", "count", n)
			}
		}
	}
}

// Lag — bekleyen olay sayısı (metrik).
func (d *Dispatcher) Lag(ctx context.Context) (int64, error) {
	var n int64
	err := d.pool.QueryRow(ctx,
		`SELECT count(*) FROM platform_outbox WHERE published_at IS NULL`).Scan(&n)
	return n, err
}
