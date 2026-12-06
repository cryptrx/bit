// Package application — funding bağlamının use case'leri ve portları.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/funding/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar.

// CampaignRepository — kampanya saklama.
type CampaignRepository interface {
	Create(ctx context.Context, c domain.Campaign) (string, error)
	Get(ctx context.Context, id string) (domain.Campaign, error)
	GetBySlug(ctx context.Context, slug string) (domain.Campaign, error)
	Update(ctx context.Context, c domain.Campaign) error
	ListActive(ctx context.Context, limit int) ([]domain.Campaign, error)
}

// DonationRepository — bağış saklama.
type DonationRepository interface {
	Create(ctx context.Context, d domain.Donation) (string, error)
	Get(ctx context.Context, id string) (domain.Donation, error)
	Update(ctx context.Context, d domain.Donation) error
	ExistsByProviderRef(ctx context.Context, ref string) (bool, error)
}

// Clock — saat.
type Clock interface{ Now() time.Time }

// EventPublisher — outbox.
type EventPublisher = events.Publisher

// Tx — transaction içi depolar.
type Tx interface {
	Campaigns() CampaignRepository
	Donations() DonationRepository
	Events() EventPublisher
}

// UnitOfWork — transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// systemClock — gerçek saat.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// NewClock — varsayılan.
func NewClock() Clock { return systemClock{} }

// CampaignDTO — kampanya görünümü.
type CampaignDTO struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	GoalMinor   int64  `json:"goal_minor"`
	RaisedMinor int64  `json:"raised_minor"`
	Progress    int    `json:"progress_percent"`
	State       string `json:"state"`
}

func toCampaignDTO(c domain.Campaign) CampaignDTO {
	return CampaignDTO{ID: c.ID, Slug: c.Slug, Title: c.Title, GoalMinor: c.GoalMinor,
		RaisedMinor: c.RaisedMinor, Progress: c.ProgressPercent(), State: string(c.State)}
}

// DonationDTO — bağış görünümü.
type DonationDTO struct {
	ID          string `json:"id"`
	CampaignID  string `json:"campaign_id"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	Status      string `json:"status"`
}

func toDonationDTO(d domain.Donation) DonationDTO {
	return DonationDTO{ID: d.ID, CampaignID: d.CampaignID, AmountMinor: d.AmountMinor,
		Currency: d.Currency, Status: string(d.Status)}
}

// --- CreateCampaign ---

// CampaignInput — kampanya oluşturma.
type CampaignInput struct {
	Slug      string
	Title     string
	GoalMinor int64
	EndsAt    *time.Time
	Activate  bool
}

// CreateCampaign — kampanya açar (istenirse aktive eder).
type CreateCampaign struct {
	uow   UnitOfWork
	clock Clock
}

// NewCreateCampaign — enjeksiyon.
func NewCreateCampaign(uow UnitOfWork, clock Clock) *CreateCampaign {
	return &CreateCampaign{uow: uow, clock: clock}
}

// Execute — oluşturur.
func (uc *CreateCampaign) Execute(ctx context.Context, in CampaignInput) (CampaignDTO, error) {
	c, err := domain.NewCampaign(in.Slug, in.Title, in.GoalMinor, uc.clock.Now(), in.EndsAt)
	if err != nil {
		return CampaignDTO{}, err
	}
	if in.Activate {
		if actErr := c.Activate(uc.clock.Now()); actErr != nil {
			return CampaignDTO{}, actErr
		}
	}
	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		id, createErr := tx.Campaigns().Create(ctx, c)
		if createErr != nil {
			return createErr
		}
		c.ID = id
		if in.Activate {
			return tx.Events().Publish(ctx, domain.CampaignStarted(c))
		}
		return nil
	})
	if err != nil {
		return CampaignDTO{}, err
	}
	return toCampaignDTO(c), nil
}

// --- Donate ---

// DonateInput — bağış isteği.
type DonateInput struct {
	CampaignSlug string
	DonorID      string
	Anonymous    bool
	AmountMinor  int64
	Currency     string
	ProviderRef  string // ödeme sağlayıcı referansı (webhook'tan)
}

// Donate — bağış oluşturur ve (sağlayıcı onaylıysa) tamamlar.
type Donate struct {
	uow   UnitOfWork
	clock Clock
}

// NewDonate — enjeksiyon.
func NewDonate(uow UnitOfWork, clock Clock) *Donate {
	return &Donate{uow: uow, clock: clock}
}

// Execute — kampanyayı bulur, bağışı yazar, toplamı artırır.
func (uc *Donate) Execute(ctx context.Context, in DonateInput) (DonationDTO, error) {
	var out domain.Donation

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		campaign, getErr := tx.Campaigns().GetBySlug(ctx, in.CampaignSlug)
		if getErr != nil {
			return getErr
		}
		if campaign.State != domain.CampaignActive {
			return domain.ErrCampaignNotActive
		}

		donation, newErr := domain.NewDonation(campaign.ID, in.DonorID, in.Anonymous, in.AmountMinor, in.Currency, uc.clock.Now())
		if newErr != nil {
			return newErr
		}
		// idempotency: aynı sağlayıcı referansı iki kez işlenmez
		if in.ProviderRef != "" {
			exists, existsErr := tx.Donations().ExistsByProviderRef(ctx, in.ProviderRef)
			if existsErr != nil {
				return existsErr
			}
			if exists {
				return domain.ErrDonationExists
			}
		}
		if succErr := donation.MarkSucceeded(in.ProviderRef, uc.clock.Now()); succErr != nil {
			return succErr
		}
		id, createErr := tx.Donations().Create(ctx, donation)
		if createErr != nil {
			return createErr
		}
		donation.ID = id

		if raiseErr := campaign.AddRaised(donation.AmountMinor); raiseErr != nil {
			return raiseErr
		}
		if updateErr := tx.Campaigns().Update(ctx, campaign); updateErr != nil {
			return updateErr
		}
		out = donation
		return tx.Events().Publish(ctx, domain.DonationSucceededEvent(donation))
	})
	if err != nil {
		return DonationDTO{}, err
	}
	return toDonationDTO(out), nil
}

// --- RefundDonation ---

// RefundInput — iade isteği.
type RefundInput struct {
	DonationID  string
	AmountMinor int64
}

// RefundDonation — bağışı (kısmi) iade eder.
type RefundDonation struct {
	uow   UnitOfWork
	clock Clock
}

// NewRefundDonation — enjeksiyon.
func NewRefundDonation(uow UnitOfWork, clock Clock) *RefundDonation {
	return &RefundDonation{uow: uow, clock: clock}
}

// Execute — iadeyi işler.
func (uc *RefundDonation) Execute(ctx context.Context, in RefundInput) (DonationDTO, error) {
	var out domain.Donation
	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		d, getErr := tx.Donations().Get(ctx, in.DonationID)
		if getErr != nil {
			return getErr
		}
		if refundErr := d.Refund(in.AmountMinor); refundErr != nil {
			return refundErr
		}
		if updateErr := tx.Donations().Update(ctx, d); updateErr != nil {
			return updateErr
		}
		out = d
		return tx.Events().Publish(ctx, domain.DonationRefundedEvent(d))
	})
	if err != nil {
		return DonationDTO{}, err
	}
	return toDonationDTO(out), nil
}
