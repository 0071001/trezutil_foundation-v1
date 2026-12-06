-- Photos of offers that arrive from WhatsApp (and later from the site): kept by Trezutil, served at
-- /api/v1/listing-images/{id}. Additive: offers keep referring to a photo by its address.

-- +goose Up
CREATE TABLE IF NOT EXISTS listing_images (
    id         VARCHAR(64) PRIMARY KEY,
    owner_id   VARCHAR(64) NOT NULL,
    mime       VARCHAR(32) NOT NULL,
    size_bytes INTEGER NOT NULL CHECK (size_bytes > 0),
    data       BYTEA NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS listing_images_owner_idx ON listing_images (owner_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS listing_images;
