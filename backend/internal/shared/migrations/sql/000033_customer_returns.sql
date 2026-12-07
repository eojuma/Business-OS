-- +migrate Up
-- Track how much of each sold line has been returned, so returns can never
-- exceed the quantity that was sold.
ALTER TABLE sale_line_items ADD COLUMN IF NOT EXISTS returned_qty BIGINT NOT NULL DEFAULT 0;
ALTER TABLE sale_line_items DROP CONSTRAINT IF EXISTS sale_line_items_returned_qty_check;
ALTER TABLE sale_line_items ADD CONSTRAINT sale_line_items_returned_qty_check
    CHECK (returned_qty >= 0 AND returned_qty <= quantity);

CREATE TABLE IF NOT EXISTS sale_returns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    sale_id UUID NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'completed',
    refund_method TEXT NOT NULL,
    refund_amount BIGINT NOT NULL CHECK (refund_amount >= 0),
    cost_amount BIGINT NOT NULL DEFAULT 0 CHECK (cost_amount >= 0),
    restock BOOLEAN NOT NULL DEFAULT TRUE,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Status is atomic for now; the column is reserved so later phases can add
-- pending/cancelled states without a data migration.
ALTER TABLE sale_returns DROP CONSTRAINT IF EXISTS sale_returns_status_check;
ALTER TABLE sale_returns ADD CONSTRAINT sale_returns_status_check
    CHECK (status IN ('completed'));
ALTER TABLE sale_returns DROP CONSTRAINT IF EXISTS sale_returns_method_check;
ALTER TABLE sale_returns ADD CONSTRAINT sale_returns_method_check
    CHECK (refund_method IN ('cash', 'credit_note'));

CREATE TABLE IF NOT EXISTS sale_return_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    return_id UUID NOT NULL REFERENCES sale_returns(id) ON DELETE CASCADE,
    sale_line_item_id UUID NOT NULL REFERENCES sale_line_items(id),
    product_id UUID NOT NULL REFERENCES products(id),
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    unit_price BIGINT NOT NULL CHECK (unit_price >= 0),
    unit_cost BIGINT NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    subtotal BIGINT NOT NULL CHECK (subtotal >= 0),
    net_amount BIGINT NOT NULL CHECK (net_amount >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sale_returns_business_created
    ON sale_returns(business_id, created_at);
CREATE INDEX IF NOT EXISTS idx_sale_returns_sale ON sale_returns(sale_id);
CREATE INDEX IF NOT EXISTS idx_sale_return_items_return ON sale_return_items(return_id);
CREATE INDEX IF NOT EXISTS idx_sale_return_items_product ON sale_return_items(product_id);

-- +migrate Down
DROP TABLE IF EXISTS sale_return_items;
DROP TABLE IF EXISTS sale_returns;
ALTER TABLE sale_line_items DROP CONSTRAINT IF EXISTS sale_line_items_returned_qty_check;
ALTER TABLE sale_line_items DROP COLUMN IF EXISTS returned_qty;
