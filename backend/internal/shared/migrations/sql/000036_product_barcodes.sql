-- +migrate Up
-- Barcode/QR values are separate from SKU: SKU is a human catalogue code while
-- barcode is the exact value read by a scanner. Empty values are allowed so a
-- product can be created before a label is assigned.
ALTER TABLE products ADD COLUMN IF NOT EXISTS barcode TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS ux_products_business_barcode
    ON products(business_id, barcode) WHERE barcode <> '';

-- +migrate Down
DROP INDEX IF EXISTS ux_products_business_barcode;
ALTER TABLE products DROP COLUMN IF EXISTS barcode;
