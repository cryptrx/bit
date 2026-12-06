//go:build integration

package adapters_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	legaladapters "github.com/cryptrx/bit/internal/contexts/legal/adapters"
	legalapp "github.com/cryptrx/bit/internal/contexts/legal/application"
	legaldom "github.com/cryptrx/bit/internal/contexts/legal/domain"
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
	if _, execErr := p.Exec(context.Background(), `TRUNCATE legal_requests RESTART IDENTITY CASCADE`); execErr != nil {
		t.Fatalf("truncate: %v", execErr)
	}
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox WHERE event_type LIKE 'legal.%'`)
	return p
}

func TestLegalFlow_Integration(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	uow := legaladapters.NewUoW(p)
	clock := legalapp.NewClock()

	create := legalapp.NewCreateRequest(uow, clock)
	match := legalapp.NewMatchLawyer(uow, legaladapters.NewStaticLawyers(), clock)
	closeUC := legalapp.NewCloseRequest(uow, clock)
	repo := legaladapters.NewPgRequestRepo(p)

	// oluştur
	req, err := create.Execute(ctx, legalapp.CreateInput{
		CaseID: "", RequesterID: "u1", Type: "compensation", Summary: "Tazminat talebi",
	})
	if err != nil {
		t.Fatalf("oluşturma: %v", err)
	}

	// oku
	got, err := repo.Get(ctx, req.ID)
	if err != nil || got.Type != legaldom.TypeCompensation || got.Status != legaldom.StatusOpen {
		t.Fatalf("get: %v %+v", err, got)
	}

	// eşleştir
	matched, err := match.Execute(ctx, legalapp.MatchInput{RequestID: req.ID, LawyerID: "lawyer-1"})
	if err != nil || matched.Status != "matched" {
		t.Fatalf("match: %v %+v", err, matched)
	}

	// avukat listesi
	byLawyer, err := repo.ListByLawyer(ctx, "lawyer-1")
	if err != nil || len(byLawyer) != 1 {
		t.Fatalf("avukat listesi: %v len=%d", err, len(byLawyer))
	}

	// açık liste
	open, err := repo.ListOpen(ctx, 10)
	if err != nil || len(open) != 1 {
		t.Fatalf("açık liste: %v len=%d", err, len(open))
	}

	// kapat
	closed, err := closeUC.Execute(ctx, req.ID)
	if err != nil || closed.Status != "closed" {
		t.Fatalf("kapatma: %v %+v", err, closed)
	}
	// kapalı artık açık listede yok
	open2, _ := repo.ListOpen(ctx, 10)
	if len(open2) != 0 {
		t.Fatalf("kapalı hâlâ listede: %d", len(open2))
	}

	// deadline'lu talep
	future := time.Now().Add(60 * 24 * time.Hour)
	req2, err := create.Execute(ctx, legalapp.CreateInput{
		Type: "advisory", Summary: "danışmanlık", Deadline: &future,
	})
	if err != nil || req2.Deadline == nil {
		t.Fatalf("deadline: %v %+v", err, req2)
	}

	// outbox
	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type LIKE 'legal.%'`).Scan(&n)
	if n < 4 { // created x2, matched, closed
		t.Fatalf("hukuki olaylar: %d", n)
	}
}
