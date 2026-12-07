-- +migrate Up
-- Preferred supplier + reorder settings live on the product. When unset, the
-- effective reorder point and quantity default to the stock level's low-stock
-- threshold at read time (no copying needed).
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS supplier_id UUID REFERENCES suppliers(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS reorder_point BIGINT,
    ADD COLUMN IF NOT EXISTS reorder_quantity BIGINT;

ALTER TABLE products DROP CONSTRAINT IF EXISTS products_reorder_point_check;
ALTER TABLE products ADD CONSTRAINT products_reorder_point_check
    CHECK (reorder_point IS NULL OR reorder_point >= 0);
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_reorder_quantity_check;
ALTER TABLE products ADD CONSTRAINT products_reorder_quantity_check
    CHECK (reorder_quantity IS NULL OR reorder_quantity >= 0);

CREATE INDEX IF NOT EXISTS idx_products_supplier_id
    ON products(supplier_id) WHERE supplier_id IS NOT NULL;

-- Purchases record where they came from and the stock snapshot that triggered
-- an automated reorder draft.
ALTER TABLE purchases
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'manual',
    ADD COLUMN IF NOT EXISTS reorder_snapshot JSONB;

ALTER TABLE purchases DROP CONSTRAINT IF EXISTS purchases_source_check;
ALTER TABLE purchases ADD CONSTRAINT purchases_source_check
    CHECK (source IN ('manual', 'reorder'));

-- +migrate Down
ALTER TABLE purchases DROP CONSTRAINT IF EXISTS purchases_source_check;
ALTER TABLE purchases
    DROP COLUMN IF EXISTS reorder_snapshot,
    DROP COLUMN IF EXISTS source;

DROP INDEX IF EXISTS idx_products_supplier_id;
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_reorder_quantity_check;
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_reorder_point_check;
ALTER TABLE products
    DROP COLUMN IF EXISTS reorder_quantity,
    DROP COLUMN IF EXISTS reorder_point,
    DROP COLUMN IF EXISTS supplier_id;
