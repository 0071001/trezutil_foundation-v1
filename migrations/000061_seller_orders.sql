-- The seller's side of a paid order that is not a meal: told on WhatsApp, answered there (accept, ready, handed over,
-- out of stock). Additive; the order, its payment and its delivery keep their own tables.

-- +goose Up
CREATE TABLE IF NOT EXISTS seller_orders (
    order_id        VARCHAR(64) PRIMARY KEY,
    organization_id UUID NOT NULL,
    store_id        UUID NOT NULL,
    buyer_id        VARCHAR(64) NOT NULL,
    status          VARCHAR(12) NOT NULL CHECK (status IN ('new', 'accepted', 'ready', 'done', 'refused', 'cancelled')),
    ready_when      VARCHAR(60) NOT NULL DEFAULT '',
    reason          VARCHAR(300) NOT NULL DEFAULT '',
    summary         TEXT NOT NULL DEFAULT '',
    goods_minor     BIGINT NOT NULL CHECK (goods_minor >= 0),   -- without the delivery fee
    currency        CHAR(3) NOT NULL,
    has_delivery    BOOLEAN NOT NULL DEFAULT FALSE,
    refund_state    VARCHAR(10) NOT NULL DEFAULT '' CHECK (refund_state IN ('', 'requested', 'done', 'failed')),
    refund_attempts INTEGER NOT NULL DEFAULT 0,
    notified        VARCHAR(12) NOT NULL DEFAULT '',            -- the last state announced on WhatsApp
    reminded_at     TIMESTAMP WITH TIME ZONE,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS seller_orders_open_idx ON seller_orders (status, created_at) WHERE status IN ('new', 'accepted', 'ready');
CREATE INDEX IF NOT EXISTS seller_orders_org_idx ON seller_orders (organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS seller_orders_notice_idx ON seller_orders (created_at) WHERE notified <> status;
CREATE INDEX IF NOT EXISTS seller_orders_refund_idx ON seller_orders (updated_at) WHERE refund_state = 'requested';

-- +goose Down
DROP TABLE IF EXISTS seller_orders;
