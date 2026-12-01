package identity

import (
	"context"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

// DeliveryTracker applies the provider's message statuses (received by the WhatsApp webhook) to the sign-in codes they
// concern, and logs every failure, whatever the message was.
type DeliveryTracker struct {
	store  domain.OTPDeliveryStore
	logger zerolog.Logger
}

// NewDeliveryTracker builds the tracker.
func NewDeliveryTracker(store domain.OTPDeliveryStore, logger zerolog.Logger) *DeliveryTracker {
	return &DeliveryTracker{store: store, logger: logger}
}

// MessageStatus records one status: "sent", "delivered", "read" or "failed" (others are ignored).
func (t *DeliveryTracker) MessageStatus(ctx context.Context, messageID, status, errorCode string) {
	switch status {
	case domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead, domain.DeliveryFailed:
	default:
		return
	}
	isCode := false
	if t.store != nil {
		found, err := t.store.RecordStatus(ctx, messageID, status, errorCode, time.Now().Unix())
		if err != nil {
			t.logger.Warn().Err(err).Str("provider_message_id", messageID).Msg("message status not recorded")
		}
		isCode = found
	}
	switch {
	case status == domain.DeliveryFailed:
		t.logger.Error().Str("event", "whatsapp_delivery_failed").Str("provider_message_id", messageID).
			Str("error_code", errorCode).Bool("sign_in_code", isCode).Msg("WhatsApp could not deliver a message")
	case isCode:
		t.logger.Info().Str("event", "otp_delivery").Str("provider_message_id", messageID).Str("delivery_status", status).Msg("sign-in code status")
	}
}
