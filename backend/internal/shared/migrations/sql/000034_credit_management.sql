-- +migrate Up
ALTER TABLE customers ADD COLUMN IF NOT EXISTS credit_hold BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE customers ADD COLUMN IF NOT EXISTS reminders_opt_out BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS credit_reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    days_overdue INTEGER NOT NULL CHECK (days_overdue >= 0),
    channel TEXT NOT NULL DEFAULT 'email',
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One reminder per invoice per cadence threshold prevents duplicate dunning.
CREATE UNIQUE INDEX IF NOT EXISTS ux_credit_reminders_invoice_threshold
    ON credit_reminders(invoice_id, days_overdue);
CREATE INDEX IF NOT EXISTS idx_credit_reminders_business_sent
    ON credit_reminders(business_id, sent_at);
CREATE INDEX IF NOT EXISTS idx_credit_reminders_customer
    ON credit_reminders(customer_id);

-- +migrate Down
DROP TABLE IF EXISTS credit_reminders;
ALTER TABLE customers DROP COLUMN IF EXISTS reminders_opt_out;
ALTER TABLE customers DROP COLUMN IF EXISTS credit_hold;
