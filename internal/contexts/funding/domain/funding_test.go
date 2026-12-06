package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/funding/domain"
)

var now = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

func TestNewCampaign(t *testing.T) {
	t.Parallel()
	if _, err := domain.NewCampaign("s", "t", 0, now, nil); !errors.Is(err, domain.ErrGoalNotPositive) {
		t.Fatalf("hedef 0: %v", err)
	}
	if _, err := domain.NewCampaign("", "t", 1000, now, nil); !errors.Is(err, domain.ErrInvalidCampaignState) {
		t.Fatalf("boş slug: %v", err)
	}
	c, err := domain.NewCampaign("afet", "Afet Fonu", 100_000, now, nil)
	if err != nil || c.State != domain.CampaignDraft {
		t.Fatalf("oluşturma: %v %+v", err, c)
	}
}

func TestCampaign_Lifecycle(t *testing.T) {
	t.Parallel()
	c, _ := domain.NewCampaign("k", "Kampanya", 100_000, now, nil)

	// taslakta bağış toplanmaz
	if err := c.AddRaised(1000); !errors.Is(err, domain.ErrCampaignNotActive) {
		t.Fatalf("taslak bağış: %v", err)
	}
	if err := c.Activate(now); err != nil {
		t.Fatal(err)
	}
	if err := c.AddRaised(25_000); err != nil {
		t.Fatal(err)
	}
	if got := c.ProgressPercent(); got != 25 {
		t.Fatalf("ilerleme: %d", got)
	}
	_ = c.AddRaised(100_000)
	if got := c.ProgressPercent(); got != 100 {
		t.Fatalf("aşan ilerleme 100 olmalı: %d", got)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Activate(now); !errors.Is(err, domain.ErrInvalidCampaignState) {
		t.Fatalf("kapalı aktivasyon: %v", err)
	}
}

func TestCampaign_ExpiredCannotActivate(t *testing.T) {
	t.Parallel()
	past := now.Add(-time.Hour)
	c, _ := domain.NewCampaign("e", "Bitti", 1000, now, &past)
	if err := c.Activate(now); !errors.Is(err, domain.ErrInvalidCampaignState) {
		t.Fatalf("süresi geçmiş: %v", err)
	}
}

func TestNewDonation_Limits(t *testing.T) {
	t.Parallel()
	if _, err := domain.NewDonation("c1", "d1", false, 50, "TRY", now); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Fatalf("min altı: %v", err)
	}
	if _, err := domain.NewDonation("c1", "d1", false, domain.MaxDonationMinor+1, "TRY", now); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Fatalf("max üstü: %v", err)
	}
	if _, err := domain.NewDonation("c1", "d1", false, 1000, "XYZ", now); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Fatalf("para birimi: %v", err)
	}
	d, err := domain.NewDonation("c1", "d1", true, 5000, "try", now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Currency != "TRY" || !d.Anonymous || d.DonorID != "" {
		t.Fatalf("bağış: %+v", d)
	}
}

func TestDonation_Lifecycle(t *testing.T) {
	t.Parallel()
	d, _ := domain.NewDonation("c1", "d1", false, 10_000, "TRY", now)

	if d.Status != domain.DonationPending {
		t.Fatalf("başlangıç: %s", d.Status)
	}
	// boş provider ref reddedilir
	if err := d.MarkSucceeded("  ", now); err == nil {
		t.Fatal("boş referans kabul edildi")
	}
	if err := d.MarkSucceeded("iyzico-123", now); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DonationSucceeded || d.SucceededAt == nil {
		t.Fatalf("başarı: %+v", d)
	}
	// ikinci kez başarı olmaz
	if err := d.MarkSucceeded("x", now); !errors.Is(err, domain.ErrDonationExists) {
		t.Fatalf("çift başarı: %v", err)
	}
	// kısmi iade
	if err := d.Refund(4000); err != nil {
		t.Fatal(err)
	}
	if d.RefundedMinor != 4000 || d.Status != domain.DonationSucceeded {
		t.Fatalf("kısmi iade: %+v", d)
	}
	// aşan iade
	if err := d.Refund(7000); !errors.Is(err, domain.ErrRefundExceedsAmount) {
		t.Fatalf("aşan iade: %v", err)
	}
	// tamamlayan iade
	if err := d.Refund(6000); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DonationRefunded {
		t.Fatalf("tam iade sonrası: %s", d.Status)
	}
}

func TestDonation_FailedPath(t *testing.T) {
	t.Parallel()
	d, _ := domain.NewDonation("c1", "d1", false, 1000, "TRY", now)
	if err := d.MarkFailed(); err != nil {
		t.Fatal(err)
	}
	if d.Status != domain.DonationFailed {
		t.Fatalf("başarısız: %s", d.Status)
	}
	if err := d.MarkFailed(); !errors.Is(err, domain.ErrDonationExists) {
		t.Fatalf("çift başarısız: %v", err)
	}
	// başarısız bağış iade edilemez
	if err := d.Refund(500); err == nil {
		t.Fatal("başarısız bağış iade edilmemeli")
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	c := domain.Campaign{ID: "camp-1", Slug: "afet"}
	if ev := domain.CampaignStarted(c); ev.Type != "funding.CampaignStarted" {
		t.Fatalf("kampanya olayı: %s", ev.Type)
	}
	d := domain.Donation{ID: "don-1", CampaignID: "camp-1", AmountMinor: 5000, Currency: "TRY"}
	ev := domain.DonationSucceededEvent(d)
	if ev.Type != "funding.DonationSucceeded" || ev.Payload["amount"] != "5000" {
		t.Fatalf("bağış olayı: %+v", ev)
	}
	// PII yok
	for k, v := range ev.Payload {
		if v == "d1" {
			t.Fatalf("donor sızdı: %s", k)
		}
	}
}
