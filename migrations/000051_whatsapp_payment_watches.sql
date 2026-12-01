-- Payments asked for in a WhatsApp chat whose outcome the payer has not been told yet. Kept so that a restart of the
-- conversation service does not forget to tell them; a row is removed once the payer is told or the watch gives up.
-- Additive: nothing existing is changed.

-- +goose Up
CREATE TABLE IF NOT EXISTS whatsapp_payment_watches (
    payment_id      VARCHAR(64) PRIMARY KEY,
    user_id         VARCHAR(64) NOT NULL,
    organization_id VARCHAR(64) NOT NULL,
    order_id        VARCHAR(64) NOT NULL,
    phone           VARCHAR(32) NOT NULL,
    language        VARCHAR(16) NOT NULL DEFAULT '',
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS whatsapp_payment_watches;
