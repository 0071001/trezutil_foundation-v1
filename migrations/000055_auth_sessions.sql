-- Server-side record of refresh tokens, so a session can be rotated, detected as stolen, and ended.
-- Additive: nothing existing is changed. A token issued before this migration has no row; the identity service
-- adopts it on its first use (AUTH_ALLOW_LEGACY_REFRESH, on by default for one refresh-token lifetime).
--
-- Only the token's identifier is stored, never the token. Each refresh marks its row used and issues the next row
-- in the same family; a used row presented again after the short race grace revokes the whole family.

-- +goose Up
CREATE TABLE IF NOT EXISTS auth_sessions (
    id          VARCHAR(64) PRIMARY KEY,
    family_id   VARCHAR(64) NOT NULL,
    user_id     VARCHAR(64) NOT NULL,
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMP WITH TIME ZONE NOT NULL,
    used_at     TIMESTAMP WITH TIME ZONE,
    revoked_at  TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS auth_sessions_family_idx ON auth_sessions (family_id);
CREATE INDEX IF NOT EXISTS auth_sessions_user_idx ON auth_sessions (user_id);
CREATE INDEX IF NOT EXISTS auth_sessions_expires_idx ON auth_sessions (expires_at);

-- +goose Down
DROP TABLE IF EXISTS auth_sessions;
