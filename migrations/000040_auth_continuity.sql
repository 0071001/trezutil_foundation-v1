-- Sign-in continuity and delivery of sign-in codes. Additive only: existing rows keep their meaning.
-- (000038 and 000039 belong to the payments work; cmd/migrate applies every pending file, whatever the order in which
-- the files reach a deployment.)

-- +goose Up

-- What a one-time code is for ('' signs in, 'link' adds the number to user_id), and what is known of its message:
-- accepted by the provider is not delivered; sent / delivered / read / failed come from the provider's webhooks.
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS purpose VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS provider_message_id VARCHAR(255);
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS delivery_status VARCHAR(20);
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS delivery_error VARCHAR(64);
ALTER TABLE auth_otp_challenges ADD COLUMN IF NOT EXISTS delivery_updated_at TIMESTAMP WITH TIME ZONE;
CREATE INDEX IF NOT EXISTS idx_auth_otp_challenges_message_id ON auth_otp_challenges (provider_message_id)
    WHERE provider_message_id IS NOT NULL;

-- A Google sign-in nonce is accepted once. Only its hash is kept, until it expires.
CREATE TABLE IF NOT EXISTS auth_used_nonces (
    nonce_hash VARCHAR(64) PRIMARY KEY,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_auth_used_nonces_expires_at ON auth_used_nonces (expires_at);

-- +goose Down

DROP INDEX IF EXISTS idx_auth_used_nonces_expires_at;
DROP TABLE IF EXISTS auth_used_nonces;
DROP INDEX IF EXISTS idx_auth_otp_challenges_message_id;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS delivery_updated_at;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS delivery_error;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS delivery_status;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS provider_message_id;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS user_id;
ALTER TABLE auth_otp_challenges DROP COLUMN IF EXISTS purpose;
