-- Durable inbox of incoming WhatsApp messages (production readiness, 2026-11).
--
-- A webhook is acknowledged only once its messages are stored here; they are then processed one at a time per sender,
-- in the order they arrived, retried after a failure and taken over after a restart. A message that keeps failing is
-- set aside ('dead') for a person to look at. Nothing existing is changed or deleted.
--
-- Down drops the table: messages not yet processed would be lost.

-- +goose Up
CREATE TABLE IF NOT EXISTS whatsapp_inbox (
    seq                 BIGSERIAL PRIMARY KEY,                -- order of arrival
    account_external_id TEXT        NOT NULL,                 -- the platform number the message was sent to
    sender              TEXT        NOT NULL,
    provider_message_id TEXT        NOT NULL,
    conversation_ref    TEXT        NOT NULL DEFAULT '',
    message             JSONB       NOT NULL,                 -- the parsed message
    status              VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'done', 'dead')),
    attempts            INTEGER     NOT NULL DEFAULT 0,
    available_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    claimed_at          TIMESTAMP WITH TIME ZONE,
    finished_at         TIMESTAMP WITH TIME ZONE,
    received_at         TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    reply_status        VARCHAR(16) CHECK (reply_status IN ('sent', 'failed', 'none')),
    last_error          TEXT,
    UNIQUE (account_external_id, provider_message_id)
);
-- The unfinished messages, per sender and in order: what a worker looks at.
CREATE INDEX IF NOT EXISTS idx_whatsapp_inbox_open ON whatsapp_inbox (account_external_id, sender, seq) WHERE status IN ('pending', 'processing');
CREATE INDEX IF NOT EXISTS idx_whatsapp_inbox_finished ON whatsapp_inbox (finished_at) WHERE status = 'done';

-- +goose Down
DROP TABLE IF EXISTS whatsapp_inbox;
