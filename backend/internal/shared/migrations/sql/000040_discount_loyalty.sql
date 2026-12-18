-- +migrate Up
-- Volume rules express tiers as multiple rows for the same target with
-- increasing min_quantity. The engine picks one best rule per line.
CREATE TABLE IF NOT EXISTS discount_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('all', 'product', 'category')),
    product_id UUID REFERENCES products(id) ON DELETE CASCADE,
    category TEXT,
    min_quantity BIGINT NOT NULL DEFAULT 1 CHECK (min_quantity >= 1),
    discount_type TEXT NOT NULL CHECK (discount_type IN ('percent', 'fixed')),
    value BIGINT NOT NULL CHECK (value > 0),
    priority INTEGER NOT NULL DEFAULT 0,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT discount_rules_scope_target CHECK (
        (scope = 'product' AND product_id IS NOT NULL AND (category IS NULL OR btrim(category) = ''))
        OR (scope = 'category' AND product_id IS NULL AND category IS NOT NULL AND length(btrim(category)) > 0)
        OR (scope = 'all' AND product_id IS NULL AND (category IS NULL OR btrim(category) = ''))
    ),
    CONSTRAINT discount_rules_percent_range CHECK (discount_type <> 'percent' OR value <= 10000)
);

CREATE INDEX IF NOT EXISTS idx_discount_rules_business_active
    ON discount_rules(business_id, active);

CREATE TABLE IF NOT EXISTS promo_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    discount_type TEXT NOT NULL CHECK (discount_type IN ('percent', 'fixed')),
    value BIGINT NOT NULL CHECK (value > 0),
    min_subtotal BIGINT NOT NULL DEFAULT 0 CHECK (min_subtotal >= 0),
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    max_uses BIGINT NOT NULL DEFAULT 0 CHECK (max_uses >= 0),
    used_count BIGINT NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT promo_codes_percent_range CHECK (discount_type <> 'percent' OR value <= 10000),
    CONSTRAINT promo_codes_window CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at > starts_at),
    CONSTRAINT promo_codes_usage CHECK (max_uses = 0 OR used_count <= max_uses)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_promo_codes_business_code
    ON promo_codes(business_id, lower(code));
CREATE INDEX IF NOT EXISTS idx_promo_codes_business_active
    ON promo_codes(business_id, active);

CREATE TABLE IF NOT EXISTS loyalty_settings (
    business_id UUID PRIMARY KEY REFERENCES businesses(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    earn_points_per_100 BIGINT NOT NULL DEFAULT 1 CHECK (earn_points_per_100 >= 0),
    point_value_cents BIGINT NOT NULL DEFAULT 100 CHECK (point_value_cents > 0),
    min_redeem_points BIGINT NOT NULL DEFAULT 100 CHECK (min_redeem_points >= 0),
    max_redeem_percent BIGINT NOT NULL DEFAULT 50 CHECK (max_redeem_percent BETWEEN 0 AND 100),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS loyalty_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    points_balance BIGINT NOT NULL DEFAULT 0 CHECK (points_balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT loyalty_accounts_customer UNIQUE (business_id, customer_id)
);

CREATE TABLE IF NOT EXISTS loyalty_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    sale_id UUID REFERENCES sales(id) ON DELETE SET NULL,
    kind TEXT NOT NULL CHECK (kind IN ('earn', 'redeem', 'adjust', 'return')),
    points BIGINT NOT NULL CHECK (points <> 0),
    balance_after BIGINT NOT NULL CHECK (balance_after >= 0),
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_loyalty_transactions_customer
    ON loyalty_transactions(business_id, customer_id, created_at DESC);

ALTER TABLE sales
    ADD COLUMN IF NOT EXISTS promo_code TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rule_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS promo_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS loyalty_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS manual_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS loyalty_points_redeemed BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS loyalty_points_earned BIGINT NOT NULL DEFAULT 0;

-- Existing flat discounts become manual discounts so the breakdown invariant
-- holds for historical rows.
UPDATE sales SET manual_discount = discount WHERE manual_discount = 0 AND discount > 0;

ALTER TABLE sales
    ADD CONSTRAINT sales_discount_breakdown CHECK (
        discount = rule_discount + promo_discount + loyalty_discount + manual_discount
    ),
    ADD CONSTRAINT sales_discount_components CHECK (
        rule_discount >= 0 AND promo_discount >= 0 AND loyalty_discount >= 0
        AND manual_discount >= 0 AND loyalty_points_redeemed >= 0
        AND loyalty_points_earned >= 0
    );

ALTER TABLE sale_line_items
    ADD COLUMN IF NOT EXISTS discount_amount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discount_rule_id UUID,
    ADD COLUMN IF NOT EXISTS discount_rule_name TEXT NOT NULL DEFAULT '';

-- +migrate Down
ALTER TABLE sale_line_items
    DROP COLUMN IF EXISTS discount_rule_name,
    DROP COLUMN IF EXISTS discount_rule_id,
    DROP COLUMN IF EXISTS discount_amount;

ALTER TABLE sales
    DROP CONSTRAINT IF EXISTS sales_discount_components,
    DROP CONSTRAINT IF EXISTS sales_discount_breakdown,
    DROP COLUMN IF EXISTS loyalty_points_earned,
    DROP COLUMN IF EXISTS loyalty_points_redeemed,
    DROP COLUMN IF EXISTS manual_discount,
    DROP COLUMN IF EXISTS loyalty_discount,
    DROP COLUMN IF EXISTS promo_discount,
    DROP COLUMN IF EXISTS rule_discount,
    DROP COLUMN IF EXISTS promo_code;

DROP TABLE IF EXISTS loyalty_transactions;
DROP TABLE IF EXISTS loyalty_accounts;
DROP TABLE IF EXISTS loyalty_settings;
DROP TABLE IF EXISTS promo_codes;
DROP TABLE IF EXISTS discount_rules;
