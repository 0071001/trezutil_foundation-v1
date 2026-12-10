package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrFoodOrderNotFound = errors.New("food order not found")
	ErrFoodNotOrderable  = errors.New("this order cannot be placed")
	ErrFoodWrongState    = errors.New("the order is no longer in that state")
)

// Fulfilment modes of a food order.
const (
	FoodDelivery = "delivery"
	FoodPickup   = "pickup"
)

// Refund states of a food order: the restaurant side asks, the payment service sends.
const (
	RefundNone      = ""
	RefundRequested = "requested"
	RefundDone      = "done"
	RefundFailed    = "failed" // given up after several tries: a person must look
)

// FoodOrder is the restaurant side of an order: acceptance, preparation and how it reaches the customer. The money is
// the order's and the payment's; the courier's trip is the delivery's.
type FoodOrder struct {
	OrderID        string
	StoreID        string
	OrganizationID string
	CustomerID     string
	RestaurantName string
	Mode           string
	Status         FoodStatus
	PrepMinutes    int
	AcceptDeadline *time.Time
	PaidAt         *time.Time
	AcceptedAt     *time.Time
	ReadyAt        *time.Time
	Reason         string // why it was rejected or cancelled
	Note           string // the customer's note to the restaurant
	Summary        string // "2 x Poulet braisé (Frites) ; 1 x Jus"
	TotalMinor     int64
	Currency       string
	RefundState    string
	CreatedAt      time.Time
}

// FoodOrderRepository stores food orders. Every state change is conditional on the state it starts from, so two
// requests (or a request and the sweeper) can never both act on one order.
type FoodOrderRepository interface {
	Create(ctx context.Context, o *FoodOrder) error
	Get(ctx context.Context, orderID string) (*FoodOrder, error)
	ForCustomer(ctx context.Context, customerID string, limit int) ([]FoodOrder, error)
	ForStore(ctx context.Context, storeID string, statuses []FoodStatus, limit int) ([]FoodOrder, error)
	InStatus(ctx context.Context, statuses []FoodStatus, limit int) ([]FoodOrder, error)
	// Move saves o if the stored status is still from; otherwise ErrFoodWrongState.
	Move(ctx context.Context, o *FoodOrder, from FoodStatus) error
	// RefundsDue lists orders whose refund is requested (organization and order id).
	RefundsDue(ctx context.Context, limit int) ([]FoodOrder, error)
	// SettleRefund records what became of a requested refund: done, still requested (one more try counted) or failed.
	SettleRefund(ctx context.Context, orderID, state string) (attempts int, err error)
	// ToNotify lists orders whose present state has not been announced; Notified records that it has.
	ToNotify(ctx context.Context, limit int) ([]FoodOrder, error)
	Notified(ctx context.Context, orderID string, status FoodStatus) error
}
