-- +migrate Up
-- Tax rates are per business. A VAT rate may be overridden per product; a
-- withholding rate is applied to received purchase invoices.
CREATE TABLE IF NOT EXISTS tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'vat' CHECK (kind IN ('vat', 'withholding')),
    rate_bps BIGINT NOT NULL CHECK (rate_bps >= 0 AND rate_bps <= 10000),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_tax_rates_business_name
    ON tax_rates(business_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS ux_tax_rates_business_default_kind
    ON tax_rates(business_id, kind) WHERE is_default;
CREATE INDEX IF NOT EXISTS idx_tax_rates_business_kind
    ON tax_rates(business_id, kind);

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS tax_rate_id UUID REFERENCES tax_rates(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS price_includes_tax BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX IF NOT EXISTS idx_products_tax_rate_id ON products(tax_rate_id);

ALTER TABLE sales
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);
ALTER TABLE invoices
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);

ALTER TABLE sale_line_items
    ADD COLUMN IF NOT EXISTS tax_rate_id UUID REFERENCES tax_rates(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS tax_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tax_rate_bps BIGINT NOT NULL DEFAULT 0 CHECK (tax_rate_bps >= 0 AND tax_rate_bps <= 10000),
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS net_amount BIGINT NOT NULL DEFAULT 0 CHECK (net_amount >= 0),
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);
UPDATE sale_line_items SET net_amount = subtotal WHERE net_amount = 0 AND tax_amount = 0;

ALTER TABLE sale_returns
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);

ALTER TABLE sale_return_items
    ADD COLUMN IF NOT EXISTS tax_rate_id UUID REFERENCES tax_rates(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS tax_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tax_rate_bps BIGINT NOT NULL DEFAULT 0 CHECK (tax_rate_bps >= 0 AND tax_rate_bps <= 10000),
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);

ALTER TABLE purchases
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0),
    ADD COLUMN IF NOT EXISTS withholding_rate_bps BIGINT NOT NULL DEFAULT 0 CHECK (withholding_rate_bps >= 0 AND withholding_rate_bps <= 10000),
    ADD COLUMN IF NOT EXISTS withholding_tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (withholding_tax_amount >= 0);

ALTER TABLE purchase_line_items
    ADD COLUMN IF NOT EXISTS tax_rate_id UUID REFERENCES tax_rates(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS tax_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tax_rate_bps BIGINT NOT NULL DEFAULT 0 CHECK (tax_rate_bps >= 0 AND tax_rate_bps <= 10000),
    ADD COLUMN IF NOT EXISTS tax_inclusive BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS net_unit_cost BIGINT NOT NULL DEFAULT 0 CHECK (net_unit_cost >= 0),
    ADD COLUMN IF NOT EXISTS net_amount BIGINT NOT NULL DEFAULT 0 CHECK (net_amount >= 0),
    ADD COLUMN IF NOT EXISTS tax_amount BIGINT NOT NULL DEFAULT 0 CHECK (tax_amount >= 0);
UPDATE purchase_line_items
SET net_unit_cost = unit_cost, net_amount = subtotal
WHERE net_amount = 0 AND tax_amount = 0;

-- +migrate Down
ALTER TABLE purchase_line_items
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS net_amount,
    DROP COLUMN IF EXISTS net_unit_cost,
    DROP COLUMN IF EXISTS tax_inclusive,
    DROP COLUMN IF EXISTS tax_rate_bps,
    DROP COLUMN IF EXISTS tax_name,
    DROP COLUMN IF EXISTS tax_rate_id;
ALTER TABLE purchases
    DROP COLUMN IF EXISTS withholding_tax_amount,
    DROP COLUMN IF EXISTS withholding_rate_bps,
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS tax_inclusive;
ALTER TABLE sale_return_items
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS tax_inclusive,
    DROP COLUMN IF EXISTS tax_rate_bps,
    DROP COLUMN IF EXISTS tax_name,
    DROP COLUMN IF EXISTS tax_rate_id;
ALTER TABLE sale_returns DROP COLUMN IF EXISTS tax_amount;
ALTER TABLE sale_line_items
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS net_amount,
    DROP COLUMN IF EXISTS tax_inclusive,
    DROP COLUMN IF EXISTS tax_rate_bps,
    DROP COLUMN IF EXISTS tax_name,
    DROP COLUMN IF EXISTS tax_rate_id;
ALTER TABLE invoices DROP COLUMN IF EXISTS tax_amount;
ALTER TABLE sales DROP COLUMN IF EXISTS tax_amount;
DROP INDEX IF EXISTS idx_products_tax_rate_id;
ALTER TABLE products
    DROP COLUMN IF EXISTS price_includes_tax,
    DROP COLUMN IF EXISTS tax_rate_id;
DROP TABLE IF EXISTS tax_rates;
