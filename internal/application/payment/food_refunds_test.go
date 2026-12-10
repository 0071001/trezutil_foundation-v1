package payment

import (
	"context"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

type refundQueue struct {
	due      []domain.FoodOrder
	states   map[string][]string
	attempts int
}

func (q *refundQueue) RefundsDue(context.Context, int) ([]domain.FoodOrder, error) { return q.due, nil }
func (q *refundQueue) SettleRefund(_ context.Context, id, state string) (int, error) {
	if q.states == nil {
		q.states = map[string][]string{}
	}
	q.states[id] = append(q.states[id], state)
	q.attempts++
	return q.attempts, nil
}

type orderPayments struct {
	list []*domain.Payment
	err  error
}

func (p orderPayments) ByOrder(context.Context, string, string) ([]*domain.Payment, error) {
	return p.list, p.err
}

// A refund is never reported done unless money was actually returned (or already had been).
func TestFoodRefundsAreOnlyMarkedDoneWhenMoneyWentBack(t *testing.T) {
	svc := NewPaymentService(PaymentServiceConfig{Logger: zerolog.Nop()})
	due := []domain.FoodOrder{{OrderID: "o1", OrganizationID: "org"}}
	for name, c := range map[string]struct {
		payments orderPayments
		want     string
	}{
		"nothing captured":           {orderPayments{list: []*domain.Payment{{ID: "p", Status: domain.PaymentStatusFailed}}}, domain.RefundRequested},
		"no payment at all":          {orderPayments{}, domain.RefundRequested},
		"the database does not answer": {orderPayments{err: errors.New("down")}, domain.RefundRequested},
		"already refunded":           {orderPayments{list: []*domain.Payment{{ID: "p", Status: domain.PaymentStatusRefunded}}}, domain.RefundDone},
	} {
		q := &refundQueue{due: due}
		if _, err := svc.RefundDueFoodOrders(context.Background(), q, c.payments); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := q.states["o1"]; len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: %v, want %s", name, got, c.want)
		}
	}
}

func TestAFoodRefundThatKeepsFailingIsHandedToAPerson(t *testing.T) {
	svc := NewPaymentService(PaymentServiceConfig{Logger: zerolog.Nop()})
	q := &refundQueue{due: []domain.FoodOrder{{OrderID: "o1", OrganizationID: "org"}}, attempts: maxFoodRefundAttempts - 1}
	if _, err := svc.RefundDueFoodOrders(context.Background(), q, orderPayments{}); err != nil {
		t.Fatal(err)
	}
	if got := q.states["o1"]; len(got) != 2 || got[1] != domain.RefundFailed {
		t.Fatalf("states: %v", got)
	}
}
