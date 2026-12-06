// Package adapters — funding bağlamı PostgreSQL deposu + UoW.
package adapters

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/funding/application"
	"github.com/cryptrx/bit/internal/contexts/funding/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PgCampaignRepo — kampanya deposu.
type PgCampaignRepo struct{ db execer }

// NewPgCampaignRepo — havuzla.
func NewPgCampaignRepo(pool *pgxpool.Pool) *PgCampaignRepo { return &PgCampaignRepo{db: pool} }

// Create — kampanya ekle.
func (r *PgCampaignRepo) Create(ctx context.Context, c domain.Campaign) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO campaigns (slug, title, goal_minor, raised_minor, state, starts_at, ends_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text`,
		c.Slug, c.Title, c.GoalMinor, c.RaisedMinor, string(c.State), c.StartsAt, c.EndsAt).Scan(&id)
	return id, err
}

// Get — kampanya getir.
func (r *PgCampaignRepo) Get(ctx context.Context, id string) (domain.Campaign, error) {
	const q = `SELECT id::text, slug, title, goal_minor, raised_minor, state, starts_at, ends_at
		FROM campaigns WHERE id = $1`
	return scanCampaign(r.db.QueryRow(ctx, q, id))
}

// GetBySlug — slug ile getir.
func (r *PgCampaignRepo) GetBySlug(ctx context.Context, slug string) (domain.Campaign, error) {
	const q = `SELECT id::text, slug, title, goal_minor, raised_minor, state, starts_at, ends_at
		FROM campaigns WHERE slug = $1`
	return scanCampaign(r.db.QueryRow(ctx, q, slug))
}

// Update — kampanya güncelle.
func (r *PgCampaignRepo) Update(ctx context.Context, c domain.Campaign) error {
	_, err := r.db.Exec(ctx, `UPDATE campaigns SET raised_minor=$2, state=$3 WHERE id=$1`,
		c.ID, c.RaisedMinor, string(c.State))
	return err
}

// ListActive — aktif kampanyalar.
func (r *PgCampaignRepo) ListActive(ctx context.Context, limit int) ([]domain.Campaign, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `SELECT id::text, slug, title, goal_minor, raised_minor, state, starts_at, ends_at
		FROM campaigns WHERE state = 'active' ORDER BY starts_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Campaign
	for rows.Next() {
		var (
			c     domain.Campaign
			state string
		)
		if scanErr := rows.Scan(&c.ID, &c.Slug, &c.Title, &c.GoalMinor, &c.RaisedMinor, &state, &c.StartsAt, &c.EndsAt); scanErr != nil {
			return nil, scanErr
		}
		c.State = domain.CampaignState(state)
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanCampaign(row pgx.Row) (domain.Campaign, error) {
	var (
		c     domain.Campaign
		state string
	)
	err := row.Scan(&c.ID, &c.Slug, &c.Title, &c.GoalMinor, &c.RaisedMinor, &state, &c.StartsAt, &c.EndsAt)
	if err != nil {
		return domain.Campaign{}, fmt.Errorf("kampanya bulunamadı: %w", err)
	}
	c.State = domain.CampaignState(state)
	return c, nil
}

// PgDonationRepo — bağış deposu.
type PgDonationRepo struct{ db execer }

// NewPgDonationRepo — havuzla.
func NewPgDonationRepo(pool *pgxpool.Pool) *PgDonationRepo { return &PgDonationRepo{db: pool} }

// Create — bağış ekle.
func (r *PgDonationRepo) Create(ctx context.Context, d domain.Donation) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO donations
		(campaign_id, donor_id, anonymous, amount_minor, currency, status, provider_ref, created_at, succeeded_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id::text`,
		d.CampaignID, d.DonorID, d.Anonymous, d.AmountMinor, d.Currency, string(d.Status),
		d.ProviderRef, d.CreatedAt, d.SucceededAt).Scan(&id)
	return id, err
}

// Get — bağış getir.
func (r *PgDonationRepo) Get(ctx context.Context, id string) (domain.Donation, error) {
	var (
		d      domain.Donation
		status string
	)
	err := r.db.QueryRow(ctx, `SELECT id::text, campaign_id::text, donor_id, anonymous, amount_minor,
		currency, status, provider_ref, refunded_minor, created_at, succeeded_at
		FROM donations WHERE id = $1`, id).
		Scan(&d.ID, &d.CampaignID, &d.DonorID, &d.Anonymous, &d.AmountMinor, &d.Currency,
			&status, &d.ProviderRef, &d.RefundedMinor, &d.CreatedAt, &d.SucceededAt)
	if err != nil {
		return domain.Donation{}, fmt.Errorf("bağış bulunamadı: %w", err)
	}
	d.Status = domain.DonationStatus(status)
	return d, nil
}

// Update — bağış güncelle.
func (r *PgDonationRepo) Update(ctx context.Context, d domain.Donation) error {
	_, err := r.db.Exec(ctx, `UPDATE donations SET status=$2, refunded_minor=$3 WHERE id=$1`,
		d.ID, string(d.Status), d.RefundedMinor)
	return err
}

// ExistsByProviderRef — idempotency kontrolü.
func (r *PgDonationRepo) ExistsByProviderRef(ctx context.Context, ref string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM donations WHERE provider_ref = $1)`, ref).Scan(&exists)
	return exists, err
}

// UoW — funding transaction.
type UoW struct{ pool *pgxpool.Pool }

// NewUoW — üretir.
func NewUoW(pool *pgxpool.Pool) *UoW { return &UoW{pool: pool} }

// Do — tek transaction.
func (u *UoW) Do(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	adapter := fundingTx{
		campaigns: &PgCampaignRepo{db: tx},
		donations: &PgDonationRepo{db: tx},
		ev:        outbox.NewWithTx(tx),
	}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type fundingTx struct {
	campaigns application.CampaignRepository
	donations application.DonationRepository
	ev        application.EventPublisher
}

func (t fundingTx) Campaigns() application.CampaignRepository { return t.campaigns }
func (t fundingTx) Donations() application.DonationRepository { return t.donations }
func (t fundingTx) Events() application.EventPublisher        { return t.ev }
