-- +migrate Up
-- Manual quality ratings live on the supplier. Rejected quantities live on the
-- purchase line so receipt accuracy can be measured without a separate table.
ALTER TABLE suppliers ADD COLUMN IF NOT EXISTS quality_rating SMALLINT;
ALTER TABLE suppliers ADD COLUMN IF NOT EXISTS quality_note TEXT NOT NULL DEFAULT '';

ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS suppliers_quality_rating_check;
ALTER TABLE suppliers ADD CONSTRAINT suppliers_quality_rating_check
    CHECK (quality_rating IS NULL OR (quality_rating BETWEEN 1 AND 5));

ALTER TABLE purchase_line_items ADD COLUMN IF NOT EXISTS discrepancy_qty BIGINT NOT NULL DEFAULT 0;

-- The subtraction avoids overflow while still bounding the rejected quantity
-- against the amount that has not already been received.
ALTER TABLE purchase_line_items DROP CONSTRAINT IF EXISTS purchase_line_items_discrepancy_qty_check;
ALTER TABLE purchase_line_items ADD CONSTRAINT purchase_line_items_discrepancy_qty_check
    CHECK (discrepancy_qty >= 0 AND discrepancy_qty <= quantity - received_qty);

-- +migrate Down
ALTER TABLE purchase_line_items DROP CONSTRAINT IF EXISTS purchase_line_items_discrepancy_qty_check;
ALTER TABLE purchase_line_items DROP COLUMN IF EXISTS discrepancy_qty;

ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS suppliers_quality_rating_check;
ALTER TABLE suppliers DROP COLUMN IF EXISTS quality_note;
ALTER TABLE suppliers DROP COLUMN IF EXISTS quality_rating;
