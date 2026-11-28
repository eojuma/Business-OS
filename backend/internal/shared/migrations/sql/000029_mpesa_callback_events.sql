-- +migrate Up
-- Durable buffer for provider callbacks that arrive before their transaction
-- row is available (for example a B2C result that races the conversation-id
-- save). Without it, acknowledging such a callback loses the result.
CREATE TABLE IF NOT EXISTS mpesa_callback_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL,
    provider_ref text NOT NULL,
    body text NOT NULL,
    processed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_mpesa_callback_events_pending
    ON mpesa_callback_events(kind, provider_ref)
    WHERE processed_at IS NULL;

-- +migrate Down
DROP TABLE IF EXISTS mpesa_callback_events;
