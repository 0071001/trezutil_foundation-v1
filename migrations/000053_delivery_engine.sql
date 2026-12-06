-- The delivery engine: zones with a fee, seller settings, couriers, deliveries and their timeline.
-- Additive: nothing existing is changed. See docs/architecture/DELIVERY_ENGINE.md.

-- +goose Up
CREATE TABLE IF NOT EXISTS delivery_zones (
    id              VARCHAR(64) PRIMARY KEY,
    organization_id VARCHAR(64),
    name            VARCHAR(80) NOT NULL,
    fee_minor       BIGINT NOT NULL CHECK (fee_minor >= 0),
    currency        CHAR(3) NOT NULL,
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    sort            INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS delivery_zones_org_idx ON delivery_zones (organization_id, active, sort);

CREATE TABLE IF NOT EXISTS delivery_settings (
    organization_id VARCHAR(64) PRIMARY KEY,
    offers          BOOLEAN NOT NULL DEFAULT TRUE,
    self_delivery   BOOLEAN NOT NULL DEFAULT TRUE,
    courier_allowed BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS couriers (
    id              VARCHAR(64) PRIMARY KEY,
    user_id         VARCHAR(64) NOT NULL UNIQUE,
    name            VARCHAR(80) NOT NULL,
    phone           VARCHAR(32) NOT NULL,
    vehicle         VARCHAR(16) NOT NULL,
    zone_ids        TEXT[] NOT NULL DEFAULT '{}',
    online          BOOLEAN NOT NULL DEFAULT FALSE,
    approved        BOOLEAN NOT NULL DEFAULT FALSE,
    deliveries_done INTEGER NOT NULL DEFAULT 0,
    organization_id VARCHAR(64),
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS couriers_org_idx ON couriers (organization_id) WHERE organization_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS deliveries (
    id                VARCHAR(64) PRIMARY KEY,
    order_id          VARCHAR(64) NOT NULL UNIQUE,
    organization_id   VARCHAR(64) NOT NULL,
    buyer_id          VARCHAR(64) NOT NULL,
    status            VARCHAR(20) NOT NULL,
    zone_id           VARCHAR(64) NOT NULL,
    zone_name         VARCHAR(80) NOT NULL,
    fee_minor         BIGINT NOT NULL CHECK (fee_minor >= 0),
    currency          CHAR(3) NOT NULL,
    address           VARCHAR(300) NOT NULL,
    receiver_name     VARCHAR(80) NOT NULL,
    receiver_phone    VARCHAR(32) NOT NULL,
    note              VARCHAR(300) NOT NULL DEFAULT '',
    carrier           VARCHAR(10) NOT NULL DEFAULT '',
    carrier_name      VARCHAR(80) NOT NULL DEFAULT '',
    carrier_phone     VARCHAR(32) NOT NULL DEFAULT '',
    courier_id        VARCHAR(64),
    courier_payout    BIGINT NOT NULL DEFAULT 0,
    handover_attempts INTEGER NOT NULL DEFAULT 0,
    failure_reason    VARCHAR(300) NOT NULL DEFAULT '',
    notified_status   VARCHAR(20) NOT NULL DEFAULT '',   -- the last status the buyer was told about on WhatsApp
    board_alerted_at  TIMESTAMP WITH TIME ZONE,          -- couriers were alerted of this request on WhatsApp
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS deliveries_org_idx ON deliveries (organization_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS deliveries_buyer_idx ON deliveries (buyer_id, created_at DESC);
CREATE INDEX IF NOT EXISTS deliveries_board_idx ON deliveries (zone_id, created_at) WHERE status = 'SEEKING_COURIER';
CREATE INDEX IF NOT EXISTS deliveries_courier_idx ON deliveries (courier_id, status) WHERE courier_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS delivery_events (
    id          VARCHAR(64) PRIMARY KEY,
    delivery_id VARCHAR(64) NOT NULL REFERENCES deliveries (id) ON DELETE CASCADE,
    kind        VARCHAR(20) NOT NULL,
    actor_id    VARCHAR(64) NOT NULL DEFAULT '',
    note        VARCHAR(300) NOT NULL DEFAULT '',
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS delivery_events_delivery_idx ON delivery_events (delivery_id, created_at);

-- The last known position of each side of an active delivery (the courier, the buyer). One row per side, replaced on
-- every report, and removed when the delivery ends: nothing here is a history of where anyone went.
CREATE TABLE IF NOT EXISTS delivery_positions (
    delivery_id VARCHAR(64) NOT NULL REFERENCES deliveries (id) ON DELETE CASCADE,
    party       VARCHAR(10) NOT NULL,
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    accuracy_m  INTEGER NOT NULL DEFAULT 0,
    recorded_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (delivery_id, party)
);

-- +goose Down
DROP TABLE IF EXISTS delivery_positions;
DROP TABLE IF EXISTS delivery_events;
DROP TABLE IF EXISTS deliveries;
DROP TABLE IF EXISTS couriers;
DROP TABLE IF EXISTS delivery_settings;
DROP TABLE IF EXISTS delivery_zones;
