-- +migrate Up
ALTER TABLE sales
    ADD COLUMN IF NOT EXISTS status TEXT,
    ADD COLUMN IF NOT EXISTS valid_until TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS converted_sale_id UUID REFERENCES sales(id),
    ADD COLUMN IF NOT EXISTS source_quotation_id UUID REFERENCES sales(id);

-- Status is only meaningful for quotations (draft/sent/accepted). Cash and
-- credit sales carry no quotation status. "expired" is derived from
-- valid_until at read time and is never stored.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sales_quotation_status_chk'
    ) THEN
        ALTER TABLE sales ADD CONSTRAINT sales_quotation_status_chk
            CHECK (
                (sale_type = 'quotation' AND (status IS NULL OR status IN ('draft', 'sent', 'accepted')))
                OR (sale_type <> 'quotation' AND status IS NULL)
            );
    END IF;
END $$;

-- A given quotation can produce at most one child sale. This unique partial
-- index is the last line of defence against double conversion.
CREATE UNIQUE INDEX IF NOT EXISTS ux_sales_source_quotation
    ON sales(source_quotation_id) WHERE source_quotation_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sales_business_type_status
    ON sales(business_id, sale_type, status);

-- Give quotations created before this migration a usable lifecycle.
UPDATE sales
SET status = 'draft',
    valid_until = COALESCE(valid_until, created_at + INTERVAL '14 days')
WHERE sale_type = 'quotation' AND status IS NULL;

-- +migrate Down
DROP INDEX IF EXISTS idx_sales_business_type_status;
DROP INDEX IF EXISTS ux_sales_source_quotation;
ALTER TABLE sales DROP CONSTRAINT IF EXISTS sales_quotation_status_chk;
ALTER TABLE sales
    DROP COLUMN IF EXISTS source_quotation_id,
    DROP COLUMN IF EXISTS converted_sale_id,
    DROP COLUMN IF EXISTS valid_until,
    DROP COLUMN IF EXISTS status;
