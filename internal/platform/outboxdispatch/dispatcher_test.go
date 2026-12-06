//go:build integration

package outboxdispatch_test

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/platform/outboxdispatch"
)

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("BIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BIT_TEST_DATABASE_URL yok")
	}
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox`)
	return p
}

func TestDispatcher_RunOnce(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	// 3 olay ekle
	for i := 0; i < 3; i++ {
		if _, err := p.Exec(ctx,
			`INSERT INTO platform_outbox (event_type, aggregate_id, payload) VALUES ($1,$2,$3)`,
			"test.Event", "agg-1", map[string]string{"i": "1"}); err != nil {
			t.Fatal(err)
		}
	}

	var seen atomic.Int32
	d := outboxdispatch.New(p).On("test.Event", func(context.Context, string, string, map[string]string) error {
		seen.Add(1)
		return nil
	})

	n, err := d.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if n != 3 || seen.Load() != 3 {
		t.Fatalf("işlenen: %d görülen: %d", n, seen.Load())
	}

	// lag 0 olmalı
	lag, err := d.Lag(ctx)
	if err != nil || lag != 0 {
		t.Fatalf("lag: %v %d", err, lag)
	}

	// ikinci tur: işlenecek yok
	n2, err := d.RunOnce(ctx)
	if err != nil || n2 != 0 {
		t.Fatalf("ikinci tur: %v %d", err, n2)
	}
}

func TestDispatcher_FailureIncrementsAttempts(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	if _, err := p.Exec(ctx,
		`INSERT INTO platform_outbox (event_type, aggregate_id) VALUES ('fail.Event','agg-2')`); err != nil {
		t.Fatal(err)
	}

	d := outboxdispatch.New(p).On("fail.Event", func(context.Context, string, string, map[string]string) error {
		return errors.New("işleyici hatası")
	})

	n, err := d.RunOnce(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if n != 0 {
		t.Fatalf("başarısız olay işlenmiş sayılmamalı: %d", n)
	}

	var attempts int
	_ = p.QueryRow(ctx, `SELECT attempts FROM platform_outbox WHERE event_type='fail.Event'`).Scan(&attempts)
	if attempts != 1 {
		t.Fatalf("deneme sayısı: %d", attempts)
	}

	// hâlâ bekliyor (published_at NULL)
	lag, _ := d.Lag(ctx)
	if lag != 1 {
		t.Fatalf("lag: %d", lag)
	}
}

func TestDispatcher_WildcardAndNoSubscriber(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	for _, et := range []string{"a.One", "b.Two"} {
		if _, err := p.Exec(ctx,
			`INSERT INTO platform_outbox (event_type, aggregate_id) VALUES ($1,'agg')`, et); err != nil {
			t.Fatal(err)
		}
	}

	var wildcard atomic.Int32
	d := outboxdispatch.New(p).On("*", func(context.Context, string, string, map[string]string) error {
		wildcard.Add(1)
		return nil
	})

	n, err := d.RunOnce(ctx)
	if err != nil || n != 2 || wildcard.Load() != 2 {
		t.Fatalf("joker: %v n=%d w=%d", err, n, wildcard.Load())
	}
}
