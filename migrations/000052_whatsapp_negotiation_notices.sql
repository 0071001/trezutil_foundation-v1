-- Negotiations started from WhatsApp, so that the buyer is told there when suppliers answer. A row is removed once the
-- negotiation is closed and reported, or after thirty days. Additive: nothing existing is changed.

-- +goose Up
CREATE TABLE IF NOT EXISTS whatsapp_negotiation_notices (
    negotiation_id VARCHAR(64) PRIMARY KEY,
    user_id        VARCHAR(64) NOT NULL,
    phone          VARCHAR(32) NOT NULL,
    language       VARCHAR(16) NOT NULL DEFAULT '',
    seen           TEXT[] NOT NULL DEFAULT '{}',
    created_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS whatsapp_negotiation_notices;
