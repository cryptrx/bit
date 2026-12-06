//go:build integration

package adapters_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	fundadapters "github.com/cryptrx/bit/internal/contexts/funding/adapters"
	fundapp "github.com/cryptrx/bit/internal/contexts/funding/application"
	funddom "github.com/cryptrx/bit/internal/contexts/funding/domain"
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
	if _, execErr := p.Exec(context.Background(), `TRUNCATE donations, campaigns RESTART IDENTITY CASCADE`); execErr != nil {
		t.Fatalf("truncate: %v", execErr)
	}
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox WHERE event_type LIKE 'funding.%'`)
	return p
}

func TestFundingFlow_Integration(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	uow := fundadapters.NewUoW(p)
	clock := fundapp.NewClock()

	create := fundapp.NewCreateCampaign(uow, clock)
	donate := fundapp.NewDonate(uow, clock)
	refund := fundapp.NewRefundDonation(uow, clock)
	camps := fundadapters.NewPgCampaignRepo(p)

	// kampanya
	camp, err := create.Execute(ctx, fundapp.CampaignInput{
		Slug: "afet", Title: "Afet Fonu", GoalMinor: 100_000, Activate: true,
	})
	if err != nil {
		t.Fatalf("kampanya: %v", err)
	}

	// oku
	got, err := camps.GetBySlug(ctx, "afet")
	if err != nil || got.State != funddom.CampaignActive || got.ID != camp.ID {
		t.Fatalf("get: %v %+v", err, got)
	}

	// bağış
	don, err := donate.Execute(ctx, fundapp.DonateInput{
		CampaignSlug: "afet", DonorID: "d1", AmountMinor: 25_000, Currency: "TRY", ProviderRef: "iyz-1",
	})
	if err != nil || don.Status != "succeeded" {
		t.Fatalf("bağış: %v %+v", err, don)
	}

	// toplam güncellendi
	after, _ := camps.GetBySlug(ctx, "afet")
	if after.RaisedMinor != 25_000 {
		t.Fatalf("toplam: %d", after.RaisedMinor)
	}

	// idempotency — DB unique index de devrede
	if _, err := donate.Execute(ctx, fundapp.DonateInput{
		CampaignSlug: "afet", AmountMinor: 1000, ProviderRef: "iyz-1",
	}); !errors.Is(err, funddom.ErrDonationExists) {
		t.Fatalf("idempotency: %v", err)
	}

	// iade
	refunded, err := refund.Execute(ctx, fundapp.RefundInput{DonationID: don.ID, AmountMinor: 5000})
	if err != nil || refunded.Status != "succeeded" {
		t.Fatalf("kısmi iade: %v %+v", err, refunded)
	}
	full, err := refund.Execute(ctx, fundapp.RefundInput{DonationID: don.ID, AmountMinor: 20_000})
	if err != nil || full.Status != "refunded" {
		t.Fatalf("tam iade: %v %+v", err, full)
	}

	// anonim bağış
	anon, err := donate.Execute(ctx, fundapp.DonateInput{
		CampaignSlug: "afet", Anonymous: true, AmountMinor: 5000, ProviderRef: "iyz-2",
	})
	if err != nil || anon.AmountMinor != 5000 {
		t.Fatalf("anonim: %v %+v", err, anon)
	}

	// aktif liste
	active, err := camps.ListActive(ctx, 10)
	if err != nil || len(active) != 1 {
		t.Fatalf("aktif liste: %v len=%d", err, len(active))
	}

	// outbox
	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type LIKE 'funding.%'`).Scan(&n)
	if n < 4 { // started, 2 succeeded, 2 refunded
		t.Fatalf("funding olayları: %d", n)
	}
}
