//go:build integration

package adapters_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	commsadapters "github.com/cryptrx/bit/internal/contexts/comms/adapters"
	commsapp "github.com/cryptrx/bit/internal/contexts/comms/application"
	commsdom "github.com/cryptrx/bit/internal/contexts/comms/domain"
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
	_, _ = p.Exec(context.Background(), `TRUNCATE messages, thread_participants, threads RESTART IDENTITY CASCADE`)
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox WHERE event_type LIKE 'comms.%'`)
	return p
}

func TestCommsFlow_Integration(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	uow := commsadapters.NewCommsUoW(p)
	clock := commsapp.NewClock()

	open := commsapp.NewOpenThread(uow, clock)
	send := commsapp.NewSendMessage(uow, clock)
	list := commsapp.NewListMessages(uow)
	closeUC := commsapp.NewCloseThread(uow, clock)

	th, err := open.Execute(ctx, commsapp.OpenInput{
		Kind: "victim_expert", Participants: map[string]string{"v1": "victim", "e1": "expert"},
	})
	if err != nil {
		t.Fatalf("açma: %v", err)
	}

	// iki mesaj
	if _, err := send.Execute(ctx, commsapp.SendInput{ThreadID: th.ID, SenderID: "v1", Body: "Merhaba"}); err != nil {
		t.Fatalf("mesaj1: %v", err)
	}
	if _, err := send.Execute(ctx, commsapp.SendInput{ThreadID: th.ID, SenderID: "e1", Body: "Yanıt"}); err != nil {
		t.Fatalf("mesaj2: %v", err)
	}

	msgs, err := list.Execute(ctx, th.ID, "v1", 50)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("liste: %v len=%d", err, len(msgs))
	}

	// yabancı erişim
	if _, err := list.Execute(ctx, th.ID, "x", 50); !errors.Is(err, commsdom.ErrNotParticipant) {
		t.Fatalf("yabancı: %v", err)
	}

	// kapat → mesaj reddi
	if _, err := closeUC.Execute(ctx, th.ID, "v1"); err != nil {
		t.Fatalf("kapatma: %v", err)
	}
	if _, err := send.Execute(ctx, commsapp.SendInput{ThreadID: th.ID, SenderID: "v1", Body: "x"}); !errors.Is(err, commsdom.ErrThreadClosed) {
		t.Fatalf("kapalı: %v", err)
	}

	// outbox
	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type LIKE 'comms.%'`).Scan(&n)
	if n != 3 { // opened + 2 sent
		t.Fatalf("comms olayları: %d", n)
	}
}
