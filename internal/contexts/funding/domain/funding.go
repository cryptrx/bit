// Package domain — funding bağlamının çekirdek kuralları.
// Kampanya, bağış, makbuz, mutabakat.
package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrInvalidCampaignState = errors.New("geçersiz kampanya durumu")
	ErrCampaignNotActive    = errors.New("kampanya aktif değil")
	ErrInvalidAmount        = errors.New("geçersiz tutar")
	ErrGoalNotPositive      = errors.New("hedef tutar pozitif olmalı")
	ErrDonationExists       = errors.New("bu ödeme zaten işlendi")
	ErrRefundExceedsAmount  = errors.New("iade tutarı bağışı aşamaz")
)

// CampaignState — kampanya durumu.
type CampaignState string

// Kampanya durumları.
const (
	CampaignDraft  CampaignState = "draft"
	CampaignActive CampaignState = "active"
	CampaignClosed CampaignState = "closed"
)

var campaignTransitions = map[CampaignState]map[CampaignState]bool{
	CampaignDraft:  {CampaignActive: true, CampaignClosed: true},
	CampaignActive: {CampaignClosed: true},
	CampaignClosed: {},
}

// Campaign — kampanya aggregate kökü.
type Campaign struct {
	ID          string
	Slug        string
	Title       string
	GoalMinor   int64 // kuruş
	RaisedMinor int64
	State       CampaignState
	StartsAt    time.Time
	EndsAt      *time.Time
}

// NewCampaign — yeni kampanya (taslak).
func NewCampaign(slug, title string, goalMinor int64, startsAt time.Time, endsAt *time.Time) (Campaign, error) {
	if goalMinor <= 0 {
		return Campaign{}, ErrGoalNotPositive
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(slug) == "" {
		return Campaign{}, ErrInvalidCampaignState
	}
	return Campaign{
		Slug:      strings.TrimSpace(slug),
		Title:     strings.TrimSpace(title),
		GoalMinor: goalMinor,
		State:     CampaignDraft,
		StartsAt:  startsAt.UTC(),
		EndsAt:    endsAt,
	}, nil
}

// Activate — kampanyayı yayına al.
func (c *Campaign) Activate(now time.Time) error {
	if !campaignTransitions[c.State][CampaignActive] {
		return ErrInvalidCampaignState
	}
	if c.EndsAt != nil && !c.EndsAt.After(now) {
		return ErrInvalidCampaignState
	}
	c.State = CampaignActive
	return nil
}

// Close — kampanyayı kapat.
func (c *Campaign) Close() error {
	if !campaignTransitions[c.State][CampaignClosed] {
		return ErrInvalidCampaignState
	}
	c.State = CampaignClosed
	return nil
}

// AddRaised — bağış toplamını artır (yalnız aktifken).
func (c *Campaign) AddRaised(amountMinor int64) error {
	if c.State != CampaignActive {
		return ErrCampaignNotActive
	}
	if amountMinor <= 0 {
		return ErrInvalidAmount
	}
	c.RaisedMinor += amountMinor
	return nil
}

// ProgressPercent — ilerleme yüzdesi (0-100, aşarsa 100).
func (c Campaign) ProgressPercent() int {
	if c.GoalMinor <= 0 {
		return 0
	}
	p := int(c.RaisedMinor * 100 / c.GoalMinor)
	if p > 100 {
		return 100
	}
	return p
}

// DonationStatus — bağış durumu.
type DonationStatus string

// Bağış durumları.
const (
	DonationPending   DonationStatus = "pending"
	DonationSucceeded DonationStatus = "succeeded"
	DonationFailed    DonationStatus = "failed"
	DonationRefunded  DonationStatus = "refunded"
)

// Donation — bağış aggregate kökü.
type Donation struct {
	ID            string
	CampaignID    string
	DonorID       string // anonim olabilir
	Anonymous     bool
	AmountMinor   int64
	Currency      string
	Status        DonationStatus
	ProviderRef   string // iyzico/stripe işlem no
	RefundedMinor int64
	CreatedAt     time.Time
	SucceededAt   *time.Time
}

// DonationLimits — işlem sınırları (kuruş).
const (
	MinDonationMinor int64 = 100       // 1 TL
	MaxDonationMinor int64 = 50_000_00 // 50.000 TL
)

// NewDonation — yeni bağış (bekliyor).
func NewDonation(campaignID, donorID string, anonymous bool, amountMinor int64, currency string, now time.Time) (Donation, error) {
	if amountMinor < MinDonationMinor || amountMinor > MaxDonationMinor {
		return Donation{}, ErrInvalidAmount
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = "TRY"
	}
	if cur != "TRY" && cur != "USD" && cur != "EUR" {
		return Donation{}, ErrInvalidAmount
	}
	if anonymous {
		donorID = ""
	}
	return Donation{
		CampaignID:  campaignID,
		DonorID:     donorID,
		Anonymous:   anonymous,
		AmountMinor: amountMinor,
		Currency:    cur,
		Status:      DonationPending,
		CreatedAt:   now.UTC(),
	}, nil
}

// MarkSucceeded — ödeme onaylandı.
func (d *Donation) MarkSucceeded(providerRef string, now time.Time) error {
	if d.Status != DonationPending {
		return ErrDonationExists
	}
	if strings.TrimSpace(providerRef) == "" {
		return ErrInvalidAmount // sağlayıcı referansı zorunlu
	}
	d.ProviderRef = strings.TrimSpace(providerRef)
	d.Status = DonationSucceeded
	t := now.UTC()
	d.SucceededAt = &t
	return nil
}

// MarkFailed — ödeme başarısız.
func (d *Donation) MarkFailed() error {
	if d.Status != DonationPending {
		return ErrDonationExists
	}
	d.Status = DonationFailed
	return nil
}

// Refund — kısmi/tam iade.
func (d *Donation) Refund(amountMinor int64) error {
	if d.Status != DonationSucceeded {
		return ErrInvalidAmount
	}
	if amountMinor <= 0 || d.RefundedMinor+amountMinor > d.AmountMinor {
		return ErrRefundExceedsAmount
	}
	d.RefundedMinor += amountMinor
	if d.RefundedMinor == d.AmountMinor {
		d.Status = DonationRefunded
	}
	return nil
}

// --- Olaylar ---

// CampaignStarted — kampanya aktif.
func CampaignStarted(c Campaign) events.Event {
	return events.New("funding.CampaignStarted", c.ID, map[string]string{"slug": c.Slug})
}

// DonationSucceededEvent — bağış tamamlandı.
func DonationSucceededEvent(d Donation) events.Event {
	return events.New("funding.DonationSucceeded", d.ID, map[string]string{
		"campaign_id": d.CampaignID,
		"amount":      i64str(d.AmountMinor),
		"currency":    d.Currency,
	})
}

// DonationRefundedEvent — iade yapıldı.
func DonationRefundedEvent(d Donation) events.Event {
	return events.New("funding.DonationRefunded", d.ID, map[string]string{
		"refunded": i64str(d.RefundedMinor),
	})
}

func i64str(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
