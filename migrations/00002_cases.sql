-- +goose Up
-- Başvuru yaşam döngüsü (cases bağlamı — applications)
CREATE TABLE applications (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    applicant_id  TEXT NOT NULL DEFAULT '',
    category      TEXT NOT NULL,
    description   TEXT NOT NULL,
    contact       TEXT NOT NULL DEFAULT '',
    anonymous     BOOLEAN NOT NULL DEFAULT FALSE,
    status        TEXT NOT NULL DEFAULT 'new',
    score         INT NOT NULL DEFAULT 0,
    priority      TEXT NOT NULL DEFAULT '',
    sla_hours     INT NOT NULL DEFAULT 0,
    triaged_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX applications_status_idx ON applications (status);
CREATE INDEX applications_created_idx ON applications (created_at DESC);

-- Vaka (cases bağlamı)
CREATE TABLE cases (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID REFERENCES applications (id) ON DELETE SET NULL,
    subject_id     TEXT NOT NULL DEFAULT '',
    category       TEXT NOT NULL,
    state          TEXT NOT NULL DEFAULT 'open',
    priority       TEXT NOT NULL DEFAULT '',
    title          TEXT NOT NULL DEFAULT '',
    opened_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at      TIMESTAMPTZ
);

CREATE INDEX cases_state_idx ON cases (state);

-- Atama
CREATE TABLE assignments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id     UUID NOT NULL REFERENCES cases (id) ON DELETE CASCADE,
    expert_id   TEXT NOT NULL,
    role        TEXT NOT NULL,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at    TIMESTAMPTZ
);

CREATE INDEX assignments_case_idx ON assignments (case_id);

-- Randevu
CREATE TABLE appointments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id      UUID NOT NULL REFERENCES cases (id) ON DELETE CASCADE,
    expert_id    TEXT NOT NULL,
    starts_at    TIMESTAMPTZ NOT NULL,
    duration_min INT NOT NULL DEFAULT 60,
    status       TEXT NOT NULL DEFAULT 'scheduled',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX appointments_expert_starts_idx ON appointments (expert_id, starts_at);

-- +goose Down
DROP TABLE IF EXISTS appointments;
DROP TABLE IF EXISTS assignments;
DROP TABLE IF EXISTS cases;
DROP TABLE IF EXISTS applications;
