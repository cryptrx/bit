-- +goose Up
-- Delil, vaka oluşmadan da yüklenebilir (ön kayıt). case_id nullable olmalı.
ALTER TABLE evidence_items ALTER COLUMN case_id DROP NOT NULL;

-- Vaka silinirse delil silinmez (delil korunur), yalnız bağ kopar.
ALTER TABLE evidence_items
    DROP CONSTRAINT IF EXISTS evidence_items_case_id_fkey;

-- Aynı vaka için hızlı arama (nullable uyumlu)
CREATE INDEX IF NOT EXISTS evidence_case_nullable_idx ON evidence_items (case_id);

-- +goose Down
ALTER TABLE evidence_items ALTER COLUMN case_id SET NOT NULL;
DROP INDEX IF EXISTS evidence_case_nullable_idx;
