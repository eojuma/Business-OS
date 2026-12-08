-- +migrate Up
ALTER TABLE businesses ADD COLUMN IF NOT EXISTS logo_url TEXT NOT NULL DEFAULT '';

-- +migrate Down
ALTER TABLE businesses DROP COLUMN IF EXISTS logo_url;
