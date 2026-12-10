-- Automations: rules a person or a business switches on, run by Trezutil. Additive.
-- None of them moves money: they watch and tell, or put a menu back in order.

-- +goose Up
CREATE TABLE IF NOT EXISTS automations (
    id              VARCHAR(64) PRIMARY KEY,
    user_id         VARCHAR(64) NOT NULL,           -- who created it and is told
    organization_id UUID,                            -- for a business rule
    kind            VARCHAR(24) NOT NULL CHECK (kind IN ('price_alert', 'stock_alert', 'menu_reset')),
    params          JSONB NOT NULL,
    state           JSONB NOT NULL DEFAULT '{}',    -- what was already told, to say each thing once
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at     TIMESTAMP WITH TIME ZONE,
    last_fired_at   TIMESTAMP WITH TIME ZONE,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS automations_user_idx ON automations (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS automations_due_idx ON automations (last_run_at NULLS FIRST) WHERE active;

-- +goose Down
DROP TABLE IF EXISTS automations;
