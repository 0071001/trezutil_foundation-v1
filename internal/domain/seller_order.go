package domain

import (
	"context"
	"errors"
	"time"
)

// SellerOrderStatus is where a paid order stands for the seller who has to serve it.
type SellerOrderStatus string

const (
	SellerOrderNew       SellerOrderStatus = "new"       // paid, the seller has not answered
	SellerOrderAccepted  SellerOrderStatus = "accepted"  // the seller prepares it
	SellerOrderReady     SellerOrderStatus = "ready"     // waiting to be collected or carried
	SellerOrderDone      SellerOrderStatus = "done"      // handed over or delivered
	SellerOrderRefused   SellerOrderStatus = "refused"   // the seller cannot serve it: refunded
	SellerOrderCancelled SellerOrderStatus = "cancelled" // cancelled or refunded elsewhere
)

var (
	ErrSellerOrderNotFound = errors.New("order not found")
	ErrSellerOrderState    = errors.New("the order is not at that step")
	ErrSellerOrderInvalid  = errors.New("invalid answer for this order")
)

// SellerOrder is the seller's view of a paid order (meals have FoodOrder).
type SellerOrder struct {
	OrderID        string
	OrganizationID string
	StoreID        string
	BuyerID        string
	Status         SellerOrderStatus
	ReadyWhen      string // what the seller said: "aujourd'hui", "demain"…
	Reason         string
	Summary        string
	GoodsMinor     int64 // without the delivery fee
	Currency       string
	HasDelivery    bool
	RefundState    string
	CreatedAt      time.Time
}

// SellerOrderRepository keeps the seller's side of paid orders.
type SellerOrderRepository interface {
	// NewlyPaid lists orders paid since the given time that are not meals and not followed yet.
	NewlyPaid(ctx context.Context, since time.Time, limit int) ([]string, error)
	Create(ctx context.Context, o *SellerOrder) error
	// Reconcile carries along the steps taken elsewhere (web console, delivery engine, refunds).
	Reconcile(ctx context.Context) error
	// Move saves status, readiness, reason and refund state if the order is still in the given status.
	Move(ctx context.Context, o *SellerOrder, from SellerOrderStatus) error
	// Open lists the unfinished orders, oldest first.
	Open(ctx context.Context, limit int) ([]SellerOrder, error)
	// ToNotify lists orders whose present state is not announced yet.
	ToNotify(ctx context.Context, limit int) ([]SellerOrder, error)
	Notified(ctx context.Context, orderID string, status SellerOrderStatus) error
	// Unanswered lists new orders older than the given time that were not reminded yet.
	Unanswered(ctx context.Context, before time.Time, limit int) ([]SellerOrder, error)
	Reminded(ctx context.Context, orderID string) error
	// SellerPhones are the numbers to alert: the store's and its owners'.
	SellerPhones(ctx context.Context, storeID, organizationID string) ([]string, error)
	// ShopKeeper is the store's number and the member answers from it are recorded as (an owner first); both empty
	// when the business has no active member who may manage it.
	ShopKeeper(ctx context.Context, storeID, organizationID string) (phone, memberID string, err error)
}

// ChatSellerOrder is a question waiting for the seller's answer in the chat: when it will be ready, or why not.
type ChatSellerOrder struct {
	Ref string `json:"ref"`
	Ask string `json:"ask"`
	At  int64  `json:"at"`
}

// ChatSignup is a registration carried on in the chat.
type ChatSignup struct {
	Step     string `json:"step"`
	Business string `json:"business,omitempty"`
	Area     string `json:"area,omitempty"`
	Activity string `json:"activity,omitempty"`
	At       int64  `json:"at"`
}
