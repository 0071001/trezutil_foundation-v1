-- Food ordering, phase 2: the restaurant side of an order (acceptance, preparation, refund requests).
-- Additive. The order, its payment and its delivery keep their own tables; see docs/architecture/FOOD_ORDERING.md.

-- +goose Up
CREATE TABLE IF NOT EXISTS food_orders (
    order_id        VARCHAR(64) PRIMARY KEY,
    store_id        UUID NOT NULL,
    organization_id UUID NOT NULL,
    customer_id     VARCHAR(64) NOT NULL,
    restaurant_name VARCHAR(255) NOT NULL DEFAULT '',
    mode            VARCHAR(10) NOT NULL CHECK (mode IN ('delivery', 'pickup')),
    status          VARCHAR(24) NOT NULL CHECK (status IN ('awaiting_payment', 'awaiting_acceptance', 'accepted', 'preparing', 'ready', 'completed', 'rejected', 'expired', 'cancelled')),
    prep_minutes    INTEGER NOT NULL DEFAULT 0 CHECK (prep_minutes BETWEEN 0 AND 240),
    accept_deadline TIMESTAMP WITH TIME ZONE,
    paid_at         TIMESTAMP WITH TIME ZONE,
    accepted_at     TIMESTAMP WITH TIME ZONE,
    ready_at        TIMESTAMP WITH TIME ZONE,
    reason          VARCHAR(300) NOT NULL DEFAULT '',
    note            VARCHAR(300) NOT NULL DEFAULT '',
    summary         TEXT NOT NULL DEFAULT '',
    total_minor     BIGINT NOT NULL CHECK (total_minor >= 0),
    currency        CHAR(3) NOT NULL,
    refund_state    VARCHAR(10) NOT NULL DEFAULT '' CHECK (refund_state IN ('', 'requested', 'done', 'failed')),
    refund_attempts INTEGER NOT NULL DEFAULT 0,
    notified        VARCHAR(24) NOT NULL DEFAULT '',   -- the last state announced on WhatsApp
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS food_orders_store_idx ON food_orders (store_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS food_orders_customer_idx ON food_orders (customer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS food_orders_open_idx ON food_orders (status, created_at) WHERE status IN ('awaiting_payment', 'awaiting_acceptance', 'preparing', 'ready');
CREATE INDEX IF NOT EXISTS food_orders_refund_idx ON food_orders (updated_at) WHERE refund_state = 'requested';

-- +goose Down
DROP TABLE IF EXISTS food_orders;
