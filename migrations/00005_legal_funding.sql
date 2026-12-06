-- +goose Up
-- legal: hukuki talepler
CREATE TABLE legal_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id      UUID,
    requester_id TEXT NOT NULL,
    type         TEXT NOT NULL,
    summary      TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'open',
    lawyer_id    TEXT NOT NULL DEFAULT '',
    deadline     TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at    TIMESTAMPTZ
);

CREATE INDEX legal_requests_status_idx ON legal_requests (status);
CREATE INDEX legal_requests_lawyer_idx ON legal_requests (lawyer_id);
CREATE INDEX legal_requests_deadline_idx ON legal_requests (deadline) WHERE deadline IS NOT NULL;

-- funding: kampanya + bağış
CREATE TABLE campaigns (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    goal_minor   BIGINT NOT NULL CHECK (goal_minor > 0),
    raised_minor BIGINT NOT NULL DEFAULT 0 CHECK (raised_minor >= 0),
    state        TEXT NOT NULL DEFAULT 'draft',
    starts_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at      TIMESTAMPTZ
);

CREATE INDEX campaigns_state_idx ON campaigns (state);

CREATE TABLE donations (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id    UUID NOT NULL REFERENCES campaigns (id) ON DELETE RESTRICT,
    donor_id       TEXT NOT NULL DEFAULT '',
    anonymous      BOOLEAN NOT NULL DEFAULT FALSE,
    amount_minor   BIGINT NOT NULL CHECK (amount_minor > 0),
    currency       TEXT NOT NULL DEFAULT 'TRY',
    status         TEXT NOT NULL DEFAULT 'pending',
    provider_ref   TEXT NOT NULL DEFAULT '',
    refunded_minor BIGINT NOT NULL DEFAULT 0 CHECK (refunded_minor >= 0),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    succeeded_at   TIMESTAMPTZ
);

CREATE INDEX donations_campaign_idx ON donations (campaign_id);
-- idempotency: sağlayıcı referansı benzersiz (boş hariç)
CREATE UNIQUE INDEX donations_provider_ref_uniq ON donations (provider_ref) WHERE provider_ref <> '';

-- Para tutarları asla negatife düşmesin
ALTER TABLE donations ADD CONSTRAINT donations_refund_bound
    CHECK (refunded_minor <= amount_minor);

-- +goose Down
DROP TABLE IF EXISTS donations;
DROP TABLE IF EXISTS campaigns;
DROP TABLE IF EXISTS legal_requests;
