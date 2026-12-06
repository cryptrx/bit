-- +goose Up
-- content: makaleler
CREATE TABLE articles (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         TEXT NOT NULL,
    locale       TEXT NOT NULL DEFAULT 'tr',
    title        TEXT NOT NULL,
    summary      TEXT NOT NULL DEFAULT '',
    body         TEXT NOT NULL,
    state        TEXT NOT NULL DEFAULT 'draft',
    author_id    TEXT NOT NULL DEFAULT '',
    tags         TEXT[] NOT NULL DEFAULT '{}',
    published_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- slug + dil benzersiz
CREATE UNIQUE INDEX articles_slug_locale_uniq ON articles (slug, locale);
CREATE INDEX articles_state_locale_idx ON articles (state, locale, published_at DESC);

-- +goose Down
DROP TABLE IF EXISTS articles;
