// Package payouts says what Trezutil owes sellers and couriers, and records what was sent to them. It moves no money:
// a person pays by mobile money or cash and records it here.
package payouts

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Roles says who may see everything and record payouts (administrators), and who may see one business's figures.
type Roles interface {
	IsAdmin(ctx context.Context, userID string) bool
	CanManage(ctx context.Context, organizationID, userID string) bool
}

// Locker serialises the payouts of one payee, so two people cannot both pay the same debt.
type Locker interface {
	WithLock(ctx context.Context, key string, fn func(context.Context) error) error
}

// Service computes balances.
type Service struct {
	repo  domain.PayoutRepository
	roles Roles
	lock  Locker
	now   func() time.Time
}

// New creates the service.
func New(repo domain.PayoutRepository, roles Roles, lock Locker) *Service {
	return &Service{repo: repo, roles: roles, lock: lock, now: time.Now}
}

// Balance is where one payee stands in one currency. Owed can be negative when an order was refunded after it was paid
// out: the amount is then taken from what comes next.
type Balance struct {
	PayeeType    string
	PayeeID      string
	Name         string
	Phone        string
	Currency     string
	EarnedMinor  int64 // delivered or collected: payable
	PendingMinor int64 // paid by the customer, not handed over yet: not payable
	PaidMinor    int64 // already sent
	OwedMinor    int64 // earned - paid
	Orders       int   // orders counted in earned
}

// rateAt is the commission in force at a moment (0 before the first rate).
func rateAt(rates []domain.CommissionRate, at time.Time) int {
	bps := 0
	var from time.Time
	for _, r := range rates {
		if !r.EffectiveFrom.After(at) && !r.EffectiveFrom.Before(from) {
			bps, from = r.BPS, r.EffectiveFrom
		}
	}
	return bps
}

type key struct{ payeeType, payeeID, currency string }

// compute shares each paid order between its seller and, when a courier carried it, the courier.
func compute(rows []domain.EarningRow, paid []domain.Payout, rates []domain.CommissionRate) map[key]*Balance {
	out := map[key]*Balance{}
	at := func(kind, id, currency string) *Balance {
		k := key{kind, id, currency}
		if out[k] == nil {
			out[k] = &Balance{PayeeType: kind, PayeeID: id, Currency: currency}
		}
		return out[k]
	}
	for _, r := range rows {
		if r.NetMinor <= 0 || r.OrderStatus == domain.OrderStatusCancelled || r.OrderStatus == domain.OrderStatusRefunded {
			continue
		}
		goods := r.NetMinor
		if r.Carrier == domain.CarrierCourier {
			// The delivery fee is not the seller's when a Trezutil courier carries.
			goods -= r.FeeMinor
			if goods < 0 {
				goods = 0
			}
		}
		share := goods - goods*int64(rateAt(rates, r.CapturedAt))/10000
		handedOver := r.OrderStatus == domain.OrderStatusFulfilled || r.OrderStatus == domain.OrderStatusCompleted
		b := at(domain.PayeeSeller, r.OrganizationID, r.Currency)
		if handedOver {
			b.EarnedMinor += share
			b.Orders++
		} else {
			b.PendingMinor += share
		}
		if r.Carrier == domain.CarrierCourier && r.CourierID != "" && r.CourierPayout > 0 {
			c := at(domain.PayeeCourier, r.CourierID, r.Currency)
			if r.DeliveryStatus == domain.ParcelDelivered {
				c.EarnedMinor += r.CourierPayout
				c.Orders++
			} else {
				c.PendingMinor += r.CourierPayout
			}
		}
	}
	for _, p := range paid {
		at(p.PayeeType, p.PayeeID, p.Currency).PaidMinor += p.AmountMinor
	}
	for _, b := range out {
		b.OwedMinor = b.EarnedMinor - b.PaidMinor
	}
	return out
}

func (s *Service) balances(ctx context.Context, organizationID, courierID, payeeType, payeeID string) ([]Balance, error) {
	rows, err := s.repo.Earnings(ctx, organizationID, courierID)
	if err != nil {
		return nil, err
	}
	paid, err := s.repo.Payouts(ctx, payeeType, payeeID)
	if err != nil {
		return nil, err
	}
	rates, err := s.repo.Rates(ctx)
	if err != nil {
		return nil, err
	}
	var out []Balance
	for _, b := range compute(rows, paid, rates) {
		if (payeeType != "" && b.PayeeType != payeeType) || (payeeID != "" && b.PayeeID != payeeID) {
			continue
		}
		out = append(out, *b)
	}
	// Names and numbers, to pay without looking elsewhere.
	for _, kind := range []string{domain.PayeeSeller, domain.PayeeCourier} {
		var ids []string
		for _, b := range out {
			if b.PayeeType == kind {
				ids = append(ids, b.PayeeID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		who, err := s.repo.Payees(ctx, kind, ids)
		if err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].PayeeType == kind {
				out[i].Name, out[i].Phone = who[out[i].PayeeID].Name, who[out[i].PayeeID].Phone
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].OwedMinor != out[j].OwedMinor {
			return out[i].OwedMinor > out[j].OwedMinor
		}
		return out[i].Name+out[i].Currency < out[j].Name+out[j].Currency
	})
	return out, nil
}

// All is every balance, the largest debts first (administrators).
func (s *Service) All(ctx context.Context, actorID string) ([]Balance, error) {
	if !s.roles.IsAdmin(ctx, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.balances(ctx, "", "", "", "")
}

// History is the payouts recorded (administrators).
func (s *Service) History(ctx context.Context, actorID string) ([]domain.Payout, error) {
	if !s.roles.IsAdmin(ctx, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	return s.repo.Payouts(ctx, "", "")
}

// Statement is a business's own balances and the payouts it received.
type Statement struct {
	Balances []Balance
	Payouts  []domain.Payout
	BPS      int // commission in force now
}

// Mine is what Trezutil owes one business, for its owners and managers.
func (s *Service) Mine(ctx context.Context, actorID, organizationID string) (*Statement, error) {
	if organizationID == "" || !s.roles.CanManage(ctx, organizationID, actorID) {
		return nil, domain.ErrInsufficientPermissions
	}
	balances, err := s.balances(ctx, organizationID, "", domain.PayeeSeller, organizationID)
	if err != nil {
		return nil, err
	}
	paid, err := s.repo.Payouts(ctx, domain.PayeeSeller, organizationID)
	if err != nil {
		return nil, err
	}
	rates, err := s.repo.Rates(ctx)
	if err != nil {
		return nil, err
	}
	return &Statement{Balances: balances, Payouts: paid, BPS: rateAt(rates, s.now())}, nil
}

var methods = map[string]bool{"mobile_money": true, "cash": true, "bank": true, "correction": true}

// Record notes a payment made by hand. It cannot exceed what is owed; "correction" (a negative amount) undoes a
// mistake. The same request key records it once.
func (s *Service) Record(ctx context.Context, actorID string, p domain.Payout) error {
	if !s.roles.IsAdmin(ctx, actorID) {
		return domain.ErrInsufficientPermissions
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	p.Reference, p.Note = strings.TrimSpace(p.Reference), strings.TrimSpace(p.Note)
	invalid := func(why string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidPayout, why) }
	switch {
	case p.PayeeType != domain.PayeeSeller && p.PayeeType != domain.PayeeCourier, p.PayeeID == "":
		return invalid("who is paid")
	case p.Currency != "USD" && p.Currency != "CDF":
		return invalid("the currency is USD or CDF")
	case !methods[p.Method]:
		return invalid("the method is mobile_money, cash, bank or correction")
	case p.Method == "correction" && (p.AmountMinor >= 0 || p.Note == ""):
		return invalid("a correction is a negative amount with a note")
	case p.Method != "correction" && p.AmountMinor <= 0:
		return invalid("the amount must be positive")
	case p.Method == "mobile_money" && p.Reference == "":
		return invalid("give the mobile money transaction reference")
	case len([]rune(p.Reference)) > 80 || len([]rune(p.Note)) > 300:
		return invalid("the reference or the note is too long")
	case len(p.RequestKey) < 8 || len(p.RequestKey) > 80:
		return invalid("a request key is required")
	}
	p.ID, p.CreatedBy, p.CreatedAt = domain.NewID(), actorID, s.now()
	return s.lock.WithLock(ctx, "payout:"+p.PayeeType+":"+p.PayeeID, func(ctx context.Context) error {
		done, err := s.repo.Payouts(ctx, p.PayeeType, p.PayeeID)
		if err != nil {
			return err
		}
		for _, old := range done {
			if old.RequestKey == p.RequestKey {
				return nil // already recorded: the same answer
			}
		}
		if p.AmountMinor > 0 {
			org, courier := "", ""
			if p.PayeeType == domain.PayeeSeller {
				org = p.PayeeID
			} else {
				courier = p.PayeeID
			}
			balances, err := s.balances(ctx, org, courier, p.PayeeType, p.PayeeID)
			if err != nil {
				return err
			}
			var owed int64
			for _, b := range balances {
				if b.Currency == p.Currency {
					owed = b.OwedMinor
				}
			}
			if p.AmountMinor > owed {
				return fmt.Errorf("%w (%d %s)", domain.ErrPayoutExceedsOwed, owed, p.Currency)
			}
		}
		_, err = s.repo.Record(ctx, &p)
		return err
	})
}

// Commission is the rate in force now.
func (s *Service) Commission(ctx context.Context, actorID string) (int, error) {
	if !s.roles.IsAdmin(ctx, actorID) {
		return 0, domain.ErrInsufficientPermissions
	}
	rates, err := s.repo.Rates(ctx)
	if err != nil {
		return 0, err
	}
	return rateAt(rates, s.now()), nil
}

// SetCommission changes the rate for the payments captured from now on; earlier orders keep their rate.
func (s *Service) SetCommission(ctx context.Context, actorID string, bps int) error {
	if !s.roles.IsAdmin(ctx, actorID) {
		return domain.ErrInsufficientPermissions
	}
	if bps < 0 || bps > 5000 {
		return fmt.Errorf("%w: the commission is between 0 and 50 %%", domain.ErrInvalidPayout)
	}
	return s.repo.AddRate(ctx, domain.NewID(), bps, s.now(), actorID)
}
