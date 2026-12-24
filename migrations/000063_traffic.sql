-- Audience measurement of the public site and the app: page views and a few named events (a search, an offer
-- opened, a cart addition, a negotiation started...), to know who comes, from where and for what.
--
-- Privacy by design:
--   * no cookie and no stored identifier: "visitor" is a hash of the address and the browser mixed with a salt that
--     changes every day, so nobody can be followed from one day to the next, and the address itself is never kept;
--   * no query string, no sign-in token, no free text: paths are stored with identifiers replaced by ":id", and the
--     only text kept from a search is a short term without digits or addresses;
--   * robots, administrators' screens and tracking links are not recorded; a browser that sends Do Not Track or
--     Global Privacy Control is not recorded either;
--   * raw rows are deleted after 180 days (the application purges daily).
-- Additive: nothing existing is changed.

-- +goose Up
CREATE TABLE IF NOT EXISTS traffic_events (
    id          BIGSERIAL PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    visitor     CHAR(32) NOT NULL,
    kind        VARCHAR(8) NOT NULL CHECK (kind IN ('view', 'event')),
    name        VARCHAR(32) NOT NULL DEFAULT '',
    path        VARCHAR(160) NOT NULL DEFAULT '',
    channel     VARCHAR(12) NOT NULL DEFAULT 'direct' CHECK (channel IN ('direct', 'search', 'social', 'email', 'messaging', 'campaign', 'referral', 'internal')),
    source      VARCHAR(80) NOT NULL DEFAULT '',
    medium      VARCHAR(40) NOT NULL DEFAULT '',
    campaign    VARCHAR(80) NOT NULL DEFAULT '',
    country     VARCHAR(2) NOT NULL DEFAULT '',
    device      VARCHAR(8) NOT NULL DEFAULT 'desktop' CHECK (device IN ('desktop', 'mobile', 'tablet')),
    browser     VARCHAR(20) NOT NULL DEFAULT '',
    os          VARCHAR(20) NOT NULL DEFAULT '',
    lang        VARCHAR(2) NOT NULL DEFAULT '',
    vertical    VARCHAR(30) NOT NULL DEFAULT '',
    category    VARCHAR(60) NOT NULL DEFAULT '',
    term        VARCHAR(40) NOT NULL DEFAULT '',
    signed_in   BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX IF NOT EXISTS idx_traffic_events_time ON traffic_events(occurred_at);
CREATE INDEX IF NOT EXISTS idx_traffic_events_visitor ON traffic_events(visitor, occurred_at);
CREATE INDEX IF NOT EXISTS idx_traffic_events_name ON traffic_events(name, occurred_at) WHERE kind = 'event';

-- +goose Down
DROP TABLE IF EXISTS traffic_events;
