package delivery

import (
	"context"
	"errors"

	"github.com/trezutil/trezutil/internal/domain"
)

// Steps other parts of the system take on a delivery, without a person: used in process, never over HTTP.

// OfOrder returns the delivery of an order.
func (s *Service) OfOrder(ctx context.Context, orderID string) (*domain.Delivery, error) {
	return s.repo.FindDeliveryByOrder(ctx, orderID)
}

// CancelForOrder drops the delivery of an order that will not happen (a rejected, expired or cancelled food order).
// No delivery, or one already over, is not an error.
func (s *Service) CancelForOrder(ctx context.Context, orderID, reason string) error {
	d, err := s.repo.FindDeliveryByOrder(ctx, orderID)
	if errors.Is(err, domain.ErrDeliveryNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !d.Status.CanMoveTo(domain.ParcelCancelled) {
		return nil
	}
	_, err = s.step(ctx, d, domain.ParcelCancelled, domain.DeliveryChange{ClearCourier: d.CourierID != nil}, "system", clip(reason, domain.MaxDeliveryNoteLen))
	return err
}
