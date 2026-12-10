package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidPayout     = errors.New("invalid payout")
	ErrPayoutExceedsOwed = errors.New("the payout is more than what is owed")
)

// Who is paid.
const (
	PayeeSeller  = "seller"  // an organization
	PayeeCourier = "courier" // a courier
)

// EarningRow is one paid order, as far as sharing its money goes.
type EarningRow struct {
	OrderID        string
	OrganizationID string
	Currency       string
	NetMinor       int64 // captured minus refunded
	CapturedAt     time.Time
	OrderStatus    OrderStatus
	Carrier        Carrier // empty: no delivery
	FeeMinor       int64
	DeliveryStatus DeliveryStatus
	CourierID      string
	CourierPayout  int64
}

// CommissionRate is the platform's share of the goods from a moment on, in basis points (100 = 1 %).
type CommissionRate struct {
	BPS           int
	EffectiveFrom time.Time
}

// Payout is money sent by hand to a seller or a courier, as recorded.
type Payout struct {
	ID          string
	PayeeType   string
	PayeeID     string
	AmountMinor int64
	Currency    string
	Method      string
	Reference   string
	Note        string
	RequestKey  string
	CreatedBy   string
	CreatedAt   time.Time
}

// Payee is who a balance belongs to.
type Payee struct {
	Name  string
	Phone string
}

// PayoutRepository reads what was earned and keeps what was paid.
type PayoutRepository interface {
	// Earnings lists paid orders; organizationID and courierID narrow it when set.
	Earnings(ctx context.Context, organizationID, courierID string) ([]EarningRow, error)
	// Payouts lists recorded payouts, newest first; payeeType and payeeID narrow it when set.
	Payouts(ctx context.Context, payeeType, payeeID string) ([]Payout, error)
	// Record stores a payout; the same request key twice stores it once and returns false the second time.
	Record(ctx context.Context, p *Payout) (bool, error)
	Rates(ctx context.Context) ([]CommissionRate, error)
	AddRate(ctx context.Context, id string, bps int, from time.Time, by string) error
	Payees(ctx context.Context, payeeType string, ids []string) (map[string]Payee, error)
}
