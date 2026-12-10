-- Food ordering, phase 1: restaurant profiles, opening hours and menus.
-- Additive: nothing existing changes. See docs/architecture/FOOD_ORDERING.md.
--
-- A restaurant is a store with a profile; a dish is a listing of that store with a menu entry and option groups. The
-- coordinates are the restaurant's own (for "near me"); a customer's position is only ever used in a query, never kept.

-- +goose Up
CREATE TABLE IF NOT EXISTS restaurants (
    store_id        UUID PRIMARY KEY REFERENCES stores (id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    status          VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending_review', 'approved', 'suspended')),
    accepting       BOOLEAN NOT NULL DEFAULT TRUE,
    cuisines        TEXT[] NOT NULL DEFAULT '{}',
    prep_minutes    INTEGER NOT NULL DEFAULT 25 CHECK (prep_minutes BETWEEN 1 AND 240),
    min_order_minor BIGINT NOT NULL DEFAULT 0 CHECK (min_order_minor >= 0),
    currency        CHAR(3) NOT NULL DEFAULT 'USD',
    pickup_allowed  BOOLEAN NOT NULL DEFAULT TRUE,
    latitude        DOUBLE PRECISION CHECK (latitude BETWEEN -90 AND 90),
    longitude       DOUBLE PRECISION CHECK (longitude BETWEEN -180 AND 180),
    review_note     VARCHAR(300) NOT NULL DEFAULT '',
    rating_sum      BIGINT NOT NULL DEFAULT 0,
    rating_count    INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CHECK ((latitude IS NULL) = (longitude IS NULL))
);
CREATE INDEX IF NOT EXISTS restaurants_org_idx ON restaurants (organization_id);
CREATE INDEX IF NOT EXISTS restaurants_near_idx ON restaurants (latitude, longitude) WHERE status = 'approved' AND latitude IS NOT NULL;

CREATE TABLE IF NOT EXISTS restaurant_hours (
    id           BIGSERIAL PRIMARY KEY,
    store_id     UUID NOT NULL REFERENCES restaurants (store_id) ON DELETE CASCADE,
    weekday      SMALLINT NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    open_minute  INTEGER NOT NULL CHECK (open_minute BETWEEN 0 AND 1439),
    close_minute INTEGER NOT NULL CHECK (close_minute BETWEEN 0 AND 1440),
    CHECK (open_minute <> close_minute)
);
CREATE INDEX IF NOT EXISTS restaurant_hours_store_idx ON restaurant_hours (store_id, weekday);

CREATE TABLE IF NOT EXISTS restaurant_closures (
    store_id UUID NOT NULL REFERENCES restaurants (store_id) ON DELETE CASCADE,
    day      DATE NOT NULL,
    PRIMARY KEY (store_id, day)
);

CREATE TABLE IF NOT EXISTS menu_sections (
    id       VARCHAR(64) PRIMARY KEY,
    store_id UUID NOT NULL REFERENCES restaurants (store_id) ON DELETE CASCADE,
    name     VARCHAR(80) NOT NULL,
    sort     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS menu_sections_store_idx ON menu_sections (store_id, sort);

CREATE TABLE IF NOT EXISTS menu_items (
    listing_id   UUID PRIMARY KEY REFERENCES listings (id) ON DELETE CASCADE,
    store_id     UUID NOT NULL REFERENCES restaurants (store_id) ON DELETE CASCADE,
    section_id   VARCHAR(64) REFERENCES menu_sections (id) ON DELETE SET NULL,
    available    BOOLEAN NOT NULL DEFAULT TRUE,
    allergens    TEXT[] NOT NULL DEFAULT '{}',
    prep_minutes INTEGER CHECK (prep_minutes BETWEEN 1 AND 240),
    sort         INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS menu_items_store_idx ON menu_items (store_id, sort);

CREATE TABLE IF NOT EXISTS menu_option_groups (
    id         VARCHAR(64) PRIMARY KEY,
    listing_id UUID NOT NULL REFERENCES menu_items (listing_id) ON DELETE CASCADE,
    name       VARCHAR(60) NOT NULL,
    min_select INTEGER NOT NULL DEFAULT 0 CHECK (min_select >= 0),
    max_select INTEGER NOT NULL DEFAULT 1 CHECK (max_select >= 1),
    sort       INTEGER NOT NULL DEFAULT 0,
    CHECK (min_select <= max_select)
);
CREATE INDEX IF NOT EXISTS menu_option_groups_listing_idx ON menu_option_groups (listing_id, sort);

CREATE TABLE IF NOT EXISTS menu_options (
    id                VARCHAR(64) PRIMARY KEY,
    group_id          VARCHAR(64) NOT NULL REFERENCES menu_option_groups (id) ON DELETE CASCADE,
    name              VARCHAR(60) NOT NULL,
    price_delta_minor BIGINT NOT NULL DEFAULT 0 CHECK (price_delta_minor >= 0),
    available         BOOLEAN NOT NULL DEFAULT TRUE,
    sort              INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS menu_options_group_idx ON menu_options (group_id, sort);

-- +goose Down
DROP TABLE IF EXISTS menu_options;
DROP TABLE IF EXISTS menu_option_groups;
DROP TABLE IF EXISTS menu_items;
DROP TABLE IF EXISTS menu_sections;
DROP TABLE IF EXISTS restaurant_closures;
DROP TABLE IF EXISTS restaurant_hours;
DROP TABLE IF EXISTS restaurants;
