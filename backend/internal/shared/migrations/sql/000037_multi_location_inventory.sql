-- +migrate Up
-- Locations split the single stock pool into physical shops/warehouses. Every
-- existing business gets a default location so current stock and documents keep
-- working without a manual assignment step.
CREATE TABLE IF NOT EXISTS locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    code TEXT NOT NULL DEFAULT '',
    address TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT TRUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_locations_business_name
    ON locations(business_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS ux_locations_business_code
    ON locations(business_id, code) WHERE code <> '';
CREATE UNIQUE INDEX IF NOT EXISTS ux_locations_business_default
    ON locations(business_id) WHERE is_default;
CREATE INDEX IF NOT EXISTS idx_locations_business_active
    ON locations(business_id, active);

INSERT INTO locations (business_id, name, is_default)
SELECT b.id, 'Main store', TRUE
FROM businesses b
WHERE NOT EXISTS (
    SELECT 1 FROM locations l WHERE l.business_id = b.id AND l.is_default
);

CREATE TABLE IF NOT EXISTS stock_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    from_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    to_location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    note TEXT NOT NULL DEFAULT '',
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (from_location_id <> to_location_id)
);
CREATE INDEX IF NOT EXISTS idx_stock_transfers_business_created
    ON stock_transfers(business_id, created_at);

ALTER TABLE stock_levels ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE RESTRICT;
UPDATE stock_levels sl SET location_id = l.id
FROM locations l
WHERE l.business_id = sl.business_id AND l.is_default AND sl.location_id IS NULL;
ALTER TABLE stock_levels ALTER COLUMN location_id SET NOT NULL;

DO $$
DECLARE constraint_name TEXT;
BEGIN
    FOR constraint_name IN
        SELECT conname FROM pg_constraint
        WHERE conrelid = 'stock_levels'::regclass
          AND contype = 'u'
          AND pg_get_constraintdef(oid) LIKE 'UNIQUE (product_id)%'
    LOOP
        EXECUTE format('ALTER TABLE stock_levels DROP CONSTRAINT %I', constraint_name);
    END LOOP;
END $$;
DROP INDEX IF EXISTS idx_stock_levels_product_id;
CREATE UNIQUE INDEX IF NOT EXISTS ux_stock_levels_business_product_location
    ON stock_levels(business_id, product_id, location_id);
CREATE INDEX IF NOT EXISTS idx_stock_levels_business_location
    ON stock_levels(business_id, location_id);

ALTER TABLE stock_movements ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE RESTRICT;
ALTER TABLE stock_movements ADD COLUMN IF NOT EXISTS transfer_id UUID REFERENCES stock_transfers(id) ON DELETE SET NULL;
UPDATE stock_movements sm SET location_id = l.id
FROM locations l
WHERE l.business_id = sm.business_id AND l.is_default AND sm.location_id IS NULL;
ALTER TABLE stock_movements ALTER COLUMN location_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_stock_movements_business_location
    ON stock_movements(business_id, location_id);
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_type_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_type_check
    CHECK (type IN ('restock', 'sale', 'adjustment', 'return', 'transfer_in', 'transfer_out'));

ALTER TABLE sales ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE RESTRICT;
UPDATE sales s SET location_id = l.id
FROM locations l
WHERE l.business_id = s.business_id AND l.is_default AND s.location_id IS NULL;
ALTER TABLE sales ALTER COLUMN location_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sales_business_location ON sales(business_id, location_id);

ALTER TABLE purchases ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE RESTRICT;
UPDATE purchases p SET location_id = l.id
FROM locations l
WHERE l.business_id = p.business_id AND l.is_default AND p.location_id IS NULL;
ALTER TABLE purchases ALTER COLUMN location_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchases_business_location ON purchases(business_id, location_id);

ALTER TABLE sale_returns ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE RESTRICT;
UPDATE sale_returns sr SET location_id = l.id
FROM locations l
WHERE l.business_id = sr.business_id AND l.is_default AND sr.location_id IS NULL;
ALTER TABLE sale_returns ALTER COLUMN location_id SET NOT NULL;

ALTER TABLE notifications ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_notifications_location ON notifications(location_id);

-- +migrate Down
ALTER TABLE notifications DROP COLUMN IF EXISTS location_id;
ALTER TABLE sale_returns DROP COLUMN IF EXISTS location_id;
DROP INDEX IF EXISTS idx_purchases_business_location;
ALTER TABLE purchases DROP COLUMN IF EXISTS location_id;
DROP INDEX IF EXISTS idx_sales_business_location;
ALTER TABLE sales DROP COLUMN IF EXISTS location_id;
DROP INDEX IF EXISTS idx_stock_movements_business_location;
ALTER TABLE stock_movements DROP COLUMN IF EXISTS transfer_id;
ALTER TABLE stock_movements DROP COLUMN IF EXISTS location_id;
DROP INDEX IF EXISTS idx_stock_levels_business_location;
DROP INDEX IF EXISTS ux_stock_levels_business_product_location;
ALTER TABLE stock_levels DROP COLUMN IF EXISTS location_id;
DROP TABLE IF EXISTS stock_transfers;
DROP TABLE IF EXISTS locations;
