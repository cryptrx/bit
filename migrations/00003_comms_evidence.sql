-- +goose Up
-- comms: görüşmeler, mesajlar, okundu
CREATE TABLE threads (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id    UUID,
    kind       TEXT NOT NULL,
    state      TEXT NOT NULL DEFAULT 'open',
    opened_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at  TIMESTAMPTZ
);

CREATE INDEX threads_case_idx ON threads (case_id);
CREATE INDEX threads_state_idx ON threads (state);

CREATE TABLE thread_participants (
    thread_id UUID NOT NULL REFERENCES threads (id) ON DELETE CASCADE,
    user_id   TEXT NOT NULL,
    role      TEXT NOT NULL,
    PRIMARY KEY (thread_id, user_id)
);

CREATE INDEX thread_participants_user_idx ON thread_participants (user_id);

CREATE TABLE messages (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    thread_id  UUID NOT NULL REFERENCES threads (id) ON DELETE CASCADE,
    sender_id  TEXT NOT NULL,
    body       TEXT NOT NULL,
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);

CREATE INDEX messages_thread_sent_idx ON messages (thread_id, sent_at);

-- evidence: delil kasası + değişmez zincir
CREATE TABLE evidence_items (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id      UUID,
    uploaded_by  TEXT NOT NULL,
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    state        TEXT NOT NULL DEFAULT 'uploaded',
    digest       TEXT NOT NULL DEFAULT '',
    sha256       TEXT NOT NULL DEFAULT '',
    signature    TEXT NOT NULL DEFAULT '',
    public_key   TEXT NOT NULL DEFAULT '',
    sealed_at    TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX evidence_case_idx ON evidence_items (case_id);
CREATE INDEX evidence_state_idx ON evidence_items (state);

CREATE TABLE custody_entries (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    evidence_id UUID NOT NULL REFERENCES evidence_items (id) ON DELETE CASCADE,
    action      TEXT NOT NULL,
    actor_id    TEXT NOT NULL,
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    note        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX custody_evidence_at_idx ON custody_entries (evidence_id, at);

-- Zincir değişmezliği: güncelleme/silme engeli (append-only)
CREATE RULE custody_no_update AS ON UPDATE TO custody_entries DO INSTEAD NOTHING;
CREATE RULE custody_no_delete AS ON DELETE TO custody_entries DO INSTEAD NOTHING;

-- +goose Down
DROP TABLE IF EXISTS custody_entries;
DROP TABLE IF EXISTS evidence_items;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS thread_participants;
DROP TABLE IF EXISTS threads;
