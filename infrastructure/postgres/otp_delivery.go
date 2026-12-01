package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/trezutil/trezutil/internal/domain"
)

// Delivery of sign-in codes (domain.OTPDeliveryStore) and single use of sign-in nonces (domain.NonceStore), migration
// 000040.

var (
	_ domain.OTPDeliveryStore = (*OTPChallengeRepository)(nil)
	_ domain.NonceStore       = (*OTPChallengeRepository)(nil)
)

// RecordSend notes the outcome of handing a challenge's message to the provider.
func (r *OTPChallengeRepository) RecordSend(ctx context.Context, challengeID, messageID, status, errorCode string, now int64) error {
	// COALESCE: a status webhook that already arrived for this message is never overwritten by "accepted".
	if _, err := r.db.ExecContext(ctx, `
		UPDATE auth_otp_challenges
		SET provider_message_id = NULLIF($2, ''), delivery_status = COALESCE(delivery_status, $3),
		    delivery_error = COALESCE(delivery_error, NULLIF($4, '')), delivery_updated_at = $5
		WHERE id = $1`, challengeID, messageID, status, errorCode, toTime(now)); err != nil {
		return fmt.Errorf("record code delivery: %w", err)
	}
	return nil
}

// deliveryRank orders the statuses, so a late webhook never takes one back.
const deliveryRank = `WHEN 'accepted' THEN 1 WHEN 'sent' THEN 2 WHEN 'failed' THEN 3 WHEN 'delivered' THEN 4 WHEN 'read' THEN 5 ELSE 0 END`

// RecordStatus applies a provider status to the challenge sent as messageID, never going back.
func (r *OTPChallengeRepository) RecordStatus(ctx context.Context, messageID, status, errorCode string, now int64) (bool, error) {
	if messageID == "" {
		return false, nil
	}
	var found bool
	err := r.db.QueryRowContext(ctx, `
		WITH target AS (SELECT id FROM auth_otp_challenges WHERE provider_message_id = $1),
		moved AS (
			UPDATE auth_otp_challenges SET delivery_status = $2::text, delivery_error = NULLIF($3, ''), delivery_updated_at = $4
			WHERE id IN (SELECT id FROM target)
			  AND CASE $2::text `+deliveryRank+` > CASE COALESCE(delivery_status, '') `+deliveryRank+`
		)
		SELECT EXISTS (SELECT 1 FROM target)`, messageID, status, errorCode, toTime(now)).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("record code status: %w", err)
	}
	return found, nil
}

// Delivery returns what is known of a challenge's message.
func (r *OTPChallengeRepository) Delivery(ctx context.Context, challengeID string) (domain.OTPDelivery, error) {
	out := domain.OTPDelivery{Status: domain.DeliveryUnknown}
	var status, code sql.NullString
	// Compared as text: an id that is not a UUID is simply unknown.
	err := r.db.QueryRowContext(ctx, `SELECT delivery_status, delivery_error FROM auth_otp_challenges WHERE id::text = $1`, challengeID).
		Scan(&status, &code)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("read code delivery: %w", err)
	}
	if status.String != "" {
		out.Status = status.String
	}
	out.ErrorCode = code.String
	return out, nil
}

// ConsumeNonce records a nonce hash once; false when it was already used. Expired entries are removed on the way.
func (r *OTPChallengeRepository) ConsumeNonce(ctx context.Context, hash string, expiresAt, now int64) (bool, error) {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM auth_used_nonces WHERE expires_at < $1`, toTime(now)); err != nil {
		return false, fmt.Errorf("clean used nonces: %w", err)
	}
	res, err := r.db.ExecContext(ctx, `INSERT INTO auth_used_nonces (nonce_hash, expires_at) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		hash, toTime(expiresAt))
	if err != nil {
		return false, fmt.Errorf("record used nonce: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record used nonce: %w", err)
	}
	return n == 1, nil
}
