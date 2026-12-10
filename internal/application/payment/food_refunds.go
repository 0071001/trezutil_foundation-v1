package payment

import (
	"context"
	"errors"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Refunds of food orders that will not be served (refused, unanswered, or cancelled in time). The restaurant side only
// records that a refund is due; this service, which alone moves money, sends it, through the same refund path as any
// other, with one idempotency key per payment so it can never be sent twice.

// FoodRefundQueue is the list of refunds due.
type FoodRefundQueue interface {
	RefundsDue(ctx context.Context, limit int) ([]domain.FoodOrder, error)
	SettleRefund(ctx context.Context, orderID, state string) (attempts int, err error)
}

// PaymentsOfOrder lists every payment attempt of an order.
type PaymentsOfOrder interface {
	ByOrder(ctx context.Context, organizationID, orderID string) ([]*domain.Payment, error)
}

// maxFoodRefundAttempts: after this many tries a person must look (the order is marked failed and logged).
const maxFoodRefundAttempts = 20

const systemFoodActor = "system:food"

// RefundDueFoodOrders sends the refunds that are due and returns how many were settled.
func (s *PaymentService) RefundDueFoodOrders(ctx context.Context, queue FoodRefundQueue, payments PaymentsOfOrder) (int, error) {
	due, err := queue.RefundsDue(ctx, 50)
	if err != nil {
		return 0, err
	}
	settled := 0
	for _, f := range due {
		state := domain.RefundDone
		if err := s.refundOrder(ctx, payments, f.OrganizationID, f.OrderID); err != nil {
			state = domain.RefundRequested
			s.logger.Error().Err(err).Str("order_id", f.OrderID).Msg("food order refund not sent yet")
		}
		attempts, err := queue.SettleRefund(ctx, f.OrderID, state)
		if err != nil {
			continue
		}
		if state == domain.RefundDone {
			settled++
		} else if attempts >= maxFoodRefundAttempts {
			_, _ = queue.SettleRefund(ctx, f.OrderID, domain.RefundFailed)
			s.logger.Error().Str("order_id", f.OrderID).Str("event", "food_refund_failed").Msg("a food order refund needs a person")
		}
	}
	return settled, nil
}

// refundOrder gives back everything captured for the order, and voids what was only authorized.
func (s *PaymentService) refundOrder(ctx context.Context, payments PaymentsOfOrder, organizationID, orderID string) error {
	list, err := payments.ByOrder(ctx, organizationID, orderID)
	if err != nil {
		return err
	}
	found := false
	for _, p := range list {
		switch {
		case p.CanRefund():
			found = true
			_, _, err := s.RefundPayment(ctx, organizationID, systemFoodActor, p.ID, "food-refund:"+p.ID, nil)
			if err != nil && !errors.Is(err, domain.ErrRefundAlreadyExists) {
				return err
			}
		case p.Status == domain.PaymentStatusRefunded:
			found = true
		case p.Status == domain.PaymentStatusAuthorized:
			found = true
			if _, err := s.CancelPayment(ctx, organizationID, systemFoodActor, p.ID, "food-cancel:"+p.ID); err != nil {
				return err
			}
		}
	}
	if !found {
		// The order says it was paid and no payment shows it: do not mark this as refunded.
		return errors.New("no captured payment found for a refund")
	}
	return nil
}

// RunFoodRefunds sends due refunds every interval until the context ends.
func (s *PaymentService) RunFoodRefunds(ctx context.Context, queue FoodRefundQueue, payments PaymentsOfOrder, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.RefundDueFoodOrders(ctx, queue, payments); err != nil {
				s.logger.Warn().Err(err).Msg("food refunds could not be read")
			}
		}
	}
}
