package identity

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/trezutil/trezutil/internal/domain"
)

// Handing a code to the provider and keeping what is known of it. The provider taking the message ("accepted") does
// not mean it arrived: that only comes later, from its status webhooks (DeliveryTracker).

// deliver sends the code of a new challenge. When the provider does not take it, the challenge is used up (a code
// nobody received must not stay valid) and the failure is recorded with the provider's error code. It still counts
// towards the hourly limit: a failing provider is not a reason to send without bound.
func (s *Service) deliver(ctx context.Context, challenge *domain.OTPChallenge, code string) error {
	var messageID string
	var err error
	if p, ok := s.cfg.Sender.(domain.OTPReceiptProvider); ok {
		messageID, err = p.SendWithReceipt(ctx, challenge.Phone, code)
	} else {
		err = s.cfg.Sender.Send(ctx, challenge.Phone, code)
	}
	// What happened is recorded even when the person stopped waiting.
	keep := context.WithoutCancel(ctx)
	now := s.cfg.Clock()
	if err != nil {
		errorCode := deliveryErrorCode(err)
		s.cfg.Logger.Error().Err(err).Str("event", "otp_delivery").Str("challenge_id", challenge.ID).
			Str("delivery_status", domain.DeliveryFailed).Str("error_code", errorCode).Msg("OTP delivery failed")
		if _, cerr := s.cfg.Challenges.Consume(keep, challenge.ID, now); cerr != nil {
			s.cfg.Logger.Warn().Err(cerr).Str("challenge_id", challenge.ID).Msg("undelivered code not invalidated")
		}
		s.recordSend(keep, challenge.ID, "", domain.DeliveryFailed, errorCode, now)
		return fmt.Errorf("otp delivery failed: %w", err)
	}
	if _, followed := s.cfg.Sender.(domain.OTPReceiptProvider); followed && messageID == "" {
		s.cfg.Logger.Warn().Str("event", "otp_delivery").Str("challenge_id", challenge.ID).
			Msg("the provider answered without a message id: delivery cannot be followed (check the API address)")
	}
	s.cfg.Logger.Info().Str("event", "otp_delivery").Str("challenge_id", challenge.ID).Str("provider_message_id", messageID).
		Str("delivery_status", domain.DeliveryAccepted).Msg("OTP accepted by the provider (delivery not yet confirmed)")
	s.recordSend(keep, challenge.ID, messageID, domain.DeliveryAccepted, "", now)
	return nil
}

func (s *Service) recordSend(ctx context.Context, challengeID, messageID, status, errorCode string, now int64) {
	if s.cfg.Deliveries == nil {
		return
	}
	if err := s.cfg.Deliveries.RecordSend(ctx, challengeID, messageID, status, errorCode, now); err != nil {
		s.cfg.Logger.Warn().Err(err).Str("challenge_id", challengeID).Msg("code delivery not recorded")
	}
}

// deliveryErrorCode names a failure in a few characters: the provider's code, "timeout", or "unreachable".
func deliveryErrorCode(err error) string {
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) {
		return coded.ErrorCode()
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return "timeout"
	}
	return "unreachable"
}

// OTPDelivery reports what is known of the message that carried a challenge's code. The challenge id is the
// capability: only the person who asked for the code has it.
func (s *Service) OTPDelivery(ctx context.Context, challengeID string) (domain.OTPDelivery, error) {
	if s.cfg.Deliveries == nil || challengeID == "" {
		return domain.OTPDelivery{Status: domain.DeliveryUnknown}, nil
	}
	return s.cfg.Deliveries.Delivery(ctx, challengeID)
}
