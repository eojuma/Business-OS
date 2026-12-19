-- +migrate Up
-- Monthly sales targets are scoped to the whole business, one product, or one
-- product category. Amounts and progress use the same net-revenue basis as
-- analytics: completed cash/credit sales after discounts, minus completed
-- returns created in the month. Quotations are excluded.
CREATE TABLE IF NOT EXISTS sales_targets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    month DATE NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('business', 'product', 'category')),
    product_id UUID REFERENCES products(id) ON DELETE CASCADE,
    category TEXT,
    target_amount BIGINT NOT NULL CHECK (target_amount > 0),
    alert_threshold_percent INTEGER NOT NULL DEFAULT 80
        CHECK (alert_threshold_percent BETWEEN 1 AND 100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT sales_targets_month_first_day CHECK (EXTRACT(DAY FROM month) = 1),
    CONSTRAINT sales_targets_scope_target CHECK (
        (scope = 'business' AND product_id IS NULL AND (category IS NULL OR btrim(category) = ''))
        OR (scope = 'product' AND product_id IS NOT NULL AND (category IS NULL OR btrim(category) = ''))
        OR (scope = 'category' AND product_id IS NULL AND category IS NOT NULL AND btrim(category) <> '')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_sales_targets_business_month
    ON sales_targets(business_id, month) WHERE scope = 'business';
CREATE UNIQUE INDEX IF NOT EXISTS ux_sales_targets_product_month
    ON sales_targets(business_id, month, product_id) WHERE scope = 'product';
CREATE UNIQUE INDEX IF NOT EXISTS ux_sales_targets_category_month
    ON sales_targets(business_id, month, lower(btrim(category))) WHERE scope = 'category';
CREATE INDEX IF NOT EXISTS idx_sales_targets_business_month
    ON sales_targets(business_id, month);

-- Durable milestone markers keep the notification scheduler idempotent even
-- after an alert has been marked read. Markers are cleared when a target's
-- amount or threshold changes.
CREATE TABLE IF NOT EXISTS sales_target_alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    target_id UUID NOT NULL REFERENCES sales_targets(id) ON DELETE CASCADE,
    milestone TEXT NOT NULL CHECK (milestone IN ('threshold', 'achieved')),
    triggered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (target_id, milestone)
);

-- +migrate Down
DROP TABLE IF EXISTS sales_target_alerts;
DROP TABLE IF EXISTS sales_targets;
