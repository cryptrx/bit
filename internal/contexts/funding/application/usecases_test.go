package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/funding/application"
	"github.com/cryptrx/bit/internal/contexts/funding/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

type memCampaigns struct {
	byID   map[string]domain.Campaign
	bySlug map[string]string
	next   int
}

func newCampaigns() *memCampaigns {
	return &memCampaigns{byID: map[string]domain.Campaign{}, bySlug: map[string]string{}, next: 1}
}

func (r *memCampaigns) Create(_ context.Context, c domain.Campaign) (string, error) {
	id := "camp-" + string(rune('0'+r.next))
	r.next++
	c.ID = id
	r.byID[id] = c
	r.bySlug[c.Slug] = id
	return id, nil
}

func (r *memCampaigns) Get(_ context.Context, id string) (domain.Campaign, error) {
	c, ok := r.byID[id]
	if !ok {
		return domain.Campaign{}, errors.New("yok")
	}
	return c, nil
}

func (r *memCampaigns) GetBySlug(_ context.Context, slug string) (domain.Campaign, error) {
	id, ok := r.bySlug[slug]
	if !ok {
		return domain.Campaign{}, errors.New("yok")
	}
	return r.byID[id], nil
}

func (r *memCampaigns) Update(_ context.Context, c domain.Campaign) error {
	r.byID[c.ID] = c
	return nil
}

func (r *memCampaigns) ListActive(context.Context, int) ([]domain.Campaign, error) { return nil, nil }

type memDonations struct {
	byID map[string]domain.Donation
	refs map[string]bool
	next int
}

func newDonations() *memDonations {
	return &memDonations{byID: map[string]domain.Donation{}, refs: map[string]bool{}, next: 1}
}

func (r *memDonations) Create(_ context.Context, d domain.Donation) (string, error) {
	id := "don-" + string(rune('0'+r.next))
	r.next++
	d.ID = id
	r.byID[id] = d
	if d.ProviderRef != "" {
		r.refs[d.ProviderRef] = true
	}
	return id, nil
}

func (r *memDonations) Get(_ context.Context, id string) (domain.Donation, error) {
	d, ok := r.byID[id]
	if !ok {
		return domain.Donation{}, errors.New("yok")
	}
	return d, nil
}

func (r *memDonations) Update(_ context.Context, d domain.Donation) error {
	r.byID[d.ID] = d
	return nil
}

func (r *memDonations) ExistsByProviderRef(_ context.Context, ref string) (bool, error) {
	return r.refs[ref], nil
}

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type tx struct {
	c  application.CampaignRepository
	d  application.DonationRepository
	ev application.EventPublisher
}

func (x tx) Campaigns() application.CampaignRepository { return x.c }
func (x tx) Donations() application.DonationRepository { return x.d }
func (x tx) Events() application.EventPublisher        { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

func setup() (uow, *memCampaigns, *memDonations, *memEv) {
	c, d, ev := newCampaigns(), newDonations(), &memEv{}
	return uow{t: tx{c: c, d: d, ev: ev}}, c, d, ev
}

func TestCreateCampaign_Activate(t *testing.T) {
	t.Parallel()
	u, _, _, ev := setup()
	uc := application.NewCreateCampaign(u, clock{})

	dto, err := uc.Execute(context.Background(), application.CampaignInput{
		Slug: "afet", Title: "Afet Fonu", GoalMinor: 100_000, Activate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.State != "active" || dto.GoalMinor != 100_000 {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "funding.CampaignStarted" {
		t.Fatalf("olay: %+v", ev.got)
	}

	// hedef 0 → hata
	if _, err := uc.Execute(context.Background(), application.CampaignInput{Slug: "x", Title: "y", GoalMinor: 0}); !errors.Is(err, domain.ErrGoalNotPositive) {
		t.Fatalf("hedef: %v", err)
	}
}

func TestDonate_Flow(t *testing.T) {
	t.Parallel()
	u, campaigns, _, ev := setup()
	create := application.NewCreateCampaign(u, clock{})
	donate := application.NewDonate(u, clock{})

	_, _ = create.Execute(context.Background(), application.CampaignInput{
		Slug: "afet", Title: "Afet", GoalMinor: 100_000, Activate: true,
	})
	ev.got = nil

	dto, err := donate.Execute(context.Background(), application.DonateInput{
		CampaignSlug: "afet", DonorID: "d1", AmountMinor: 25_000, Currency: "TRY", ProviderRef: "iyz-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "succeeded" || dto.AmountMinor != 25_000 {
		t.Fatalf("bağış: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "funding.DonationSucceeded" {
		t.Fatalf("olay: %+v", ev.got)
	}

	// kampanya toplamı arttı
	c, _ := campaigns.GetBySlug(context.Background(), "afet")
	if c.RaisedMinor != 25_000 || c.ProgressPercent() != 25 {
		t.Fatalf("kampanya: %+v", c)
	}

	// idempotency: aynı ref
	if _, err := donate.Execute(context.Background(), application.DonateInput{
		CampaignSlug: "afet", AmountMinor: 1000, ProviderRef: "iyz-1",
	}); !errors.Is(err, domain.ErrDonationExists) {
		t.Fatalf("idempotency: %v", err)
	}

	// pasif kampanya
	_, _ = create.Execute(context.Background(), application.CampaignInput{Slug: "taslak", Title: "T", GoalMinor: 5000})
	if _, err := donate.Execute(context.Background(), application.DonateInput{CampaignSlug: "taslak", AmountMinor: 1000, ProviderRef: "iyz-2"}); !errors.Is(err, domain.ErrCampaignNotActive) {
		t.Fatalf("pasif kampanya: %v", err)
	}
}

func TestRefundDonation(t *testing.T) {
	t.Parallel()
	u, _, _, _ := setup()
	create := application.NewCreateCampaign(u, clock{})
	donate := application.NewDonate(u, clock{})
	refund := application.NewRefundDonation(u, clock{})

	_, _ = create.Execute(context.Background(), application.CampaignInput{Slug: "k", Title: "K", GoalMinor: 10_000, Activate: true})
	d, _ := donate.Execute(context.Background(), application.DonateInput{CampaignSlug: "k", AmountMinor: 5000, ProviderRef: "r1"})

	// kısmi
	dto, err := refund.Execute(context.Background(), application.RefundInput{DonationID: d.ID, AmountMinor: 2000})
	if err != nil || dto.Status != "succeeded" {
		t.Fatalf("kısmi iade: %v %+v", err, dto)
	}
	// aşan
	if _, overErr := refund.Execute(context.Background(), application.RefundInput{DonationID: d.ID, AmountMinor: 4000}); !errors.Is(overErr, domain.ErrRefundExceedsAmount) {
		t.Fatalf("aşan: %v", overErr)
	}
	// tamamlayan
	dto, err = refund.Execute(context.Background(), application.RefundInput{DonationID: d.ID, AmountMinor: 3000})
	if err != nil || dto.Status != "refunded" {
		t.Fatalf("tam iade: %v %+v", err, dto)
	}
}
