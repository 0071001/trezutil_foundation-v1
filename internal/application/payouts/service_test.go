package payouts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

type memRepo struct {
	rows  []domain.EarningRow
	paid  []domain.Payout
	rates []domain.CommissionRate
}

func (m *memRepo) Earnings(_ context.Context, org, courier string) ([]domain.EarningRow, error) {
	var out []domain.EarningRow
	for _, r := range m.rows {
		if (org == "" || r.OrganizationID == org) && (courier == "" || r.CourierID == courier) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memRepo) Payouts(_ context.Context, kind, id string) ([]domain.Payout, error) {
	var out []domain.Payout
	for _, p := range m.paid {
		if (kind == "" || p.PayeeType == kind) && (id == "" || p.PayeeID == id) {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *memRepo) Record(_ context.Context, p *domain.Payout) (bool, error) {
	m.paid = append(m.paid, *p)
	return true, nil
}
func (m *memRepo) Rates(context.Context) ([]domain.CommissionRate, error) { return m.rates, nil }
func (m *memRepo) AddRate(_ context.Context, _ string, bps int, from time.Time, _ string) error {
	m.rates = append(m.rates, domain.CommissionRate{BPS: bps, EffectiveFrom: from})
	return nil
}
func (m *memRepo) Payees(_ context.Context, kind string, ids []string) (map[string]domain.Payee, error) {
	out := map[string]domain.Payee{}
	for _, id := range ids {
		out[id] = domain.Payee{Name: kind + " " + id, Phone: "+243810000000"}
	}
	return out, nil
}

type testRoles struct{}

func (testRoles) IsAdmin(_ context.Context, u string) bool            { return u == "admin" }
func (testRoles) CanManage(_ context.Context, org, u string) bool { return u == "owner-"+org }

type noLock struct{}

func (noLock) WithLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func order(id string, net int64, status domain.OrderStatus) domain.EarningRow {
	return domain.EarningRow{OrderID: id, OrganizationID: "shop", Currency: "USD", NetMinor: net, CapturedAt: t0, OrderStatus: status}
}

func find(list []Balance, kind, currency string) Balance {
	for _, b := range list {
		if b.PayeeType == kind && b.Currency == currency {
			return b
		}
	}
	return Balance{}
}

// What is owed is what was handed over; a courier's fee is not the seller's; commission is the one of the day.
func TestBalances(t *testing.T) {
	courier := order("o4", 2300, domain.OrderStatusFulfilled)
	courier.Carrier, courier.FeeMinor, courier.DeliveryStatus, courier.CourierID, courier.CourierPayout = domain.CarrierCourier, 300, domain.ParcelDelivered, "c1", 270
	self := order("o5", 1300, domain.OrderStatusCompleted)
	self.Carrier, self.FeeMinor = domain.CarrierSeller, 300
	francs := order("o6", 500000, domain.OrderStatusFulfilled)
	francs.Currency = "CDF"
	repo := &memRepo{rows: []domain.EarningRow{
		order("o1", 1000, domain.OrderStatusFulfilled),
		order("o2", 800, domain.OrderStatusPaid),      // not handed over yet
		order("o3", 0, domain.OrderStatusRefunded),    // given back
		courier, self, francs,
		order("o7", 700, domain.OrderStatusCancelled), // never counted
	}}
	s := New(repo, testRoles{}, noLock{})
	ctx := context.Background()
	all, err := s.All(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	usd := find(all, domain.PayeeSeller, "USD")
	// 1000 + (2300 - 300 courier fee) + 1300 self-delivered = 4300 earned; 800 pending.
	if usd.EarnedMinor != 4300 || usd.PendingMinor != 800 || usd.OwedMinor != 4300 || usd.Orders != 3 || usd.Name != "seller shop" {
		t.Fatalf("seller: %+v", usd)
	}
	if cdf := find(all, domain.PayeeSeller, "CDF"); cdf.EarnedMinor != 500000 {
		t.Fatalf("currencies are never added together: %+v", cdf)
	}
	if c := find(all, domain.PayeeCourier, "USD"); c.EarnedMinor != 270 || c.PayeeID != "c1" {
		t.Fatalf("courier: %+v", c)
	}
	// A 10 % commission set after the payments does not touch them.
	s.now = func() time.Time { return t0.Add(time.Hour) }
	if err := s.SetCommission(ctx, "admin", 1000); err != nil {
		t.Fatal(err)
	}
	if all, _ = s.All(ctx, "admin"); find(all, domain.PayeeSeller, "USD").EarnedMinor != 4300 {
		t.Fatal("past orders changed with a new rate")
	}
	later := order("o8", 1000, domain.OrderStatusFulfilled)
	later.CapturedAt = t0.Add(2 * time.Hour)
	repo.rows = append(repo.rows, later)
	if all, _ = s.All(ctx, "admin"); find(all, domain.PayeeSeller, "USD").EarnedMinor != 4300+900 {
		t.Fatalf("a later order takes the new rate: %+v", find(all, domain.PayeeSeller, "USD"))
	}
}

func payout(amount int64, key string) domain.Payout {
	return domain.Payout{PayeeType: domain.PayeeSeller, PayeeID: "shop", AmountMinor: amount, Currency: "usd", Method: "mobile_money", Reference: "TX123", RequestKey: key}
}

func TestRecordingAPayout(t *testing.T) {
	repo := &memRepo{rows: []domain.EarningRow{order("o1", 1000, domain.OrderStatusFulfilled), order("o2", 800, domain.OrderStatusPaid)}}
	s := New(repo, testRoles{}, noLock{})
	ctx := context.Background()
	if err := s.Record(ctx, "owner-shop", payout(100, "key-000001")); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("a seller recorded their own payout: %v", err)
	}
	if err := s.Record(ctx, "admin", payout(1001, "key-000001")); !errors.Is(err, domain.ErrPayoutExceedsOwed) {
		t.Fatalf("pending money was paid out: %v", err)
	}
	if err := s.Record(ctx, "admin", payout(600, "key-000002")); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, "admin", payout(600, "key-000002")); err != nil || len(repo.paid) != 1 {
		t.Fatalf("a double click paid twice: %v %d", err, len(repo.paid))
	}
	if err := s.Record(ctx, "admin", payout(500, "key-000003")); !errors.Is(err, domain.ErrPayoutExceedsOwed) {
		t.Fatalf("only 400 left: %v", err)
	}
	st, err := s.Mine(ctx, "owner-shop", "shop")
	if err != nil || st.Balances[0].PaidMinor != 600 || st.Balances[0].OwedMinor != 400 || len(st.Payouts) != 1 {
		t.Fatalf("statement: %+v %v", st, err)
	}
	if _, err := s.Mine(ctx, "owner-other", "shop"); !errors.Is(err, domain.ErrInsufficientPermissions) {
		t.Fatalf("another business read the statement: %v", err)
	}
	// A correction undoes a mistake, with a reason.
	fix := payout(-600, "key-000004")
	fix.Method, fix.Reference = "correction", ""
	if err := s.Record(ctx, "admin", fix); !errors.Is(err, domain.ErrInvalidPayout) {
		t.Fatalf("a correction without a note: %v", err)
	}
	fix.Note = "mauvais numéro, argent revenu"
	if err := s.Record(ctx, "admin", fix); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.All(ctx, "admin"); find(all, domain.PayeeSeller, "USD").OwedMinor != 1000 {
		t.Fatal("after the correction the whole amount is owed again")
	}
	for name, p := range map[string]domain.Payout{
		"negative":          payout(-5, "key-000005"),
		"no reference":      {PayeeType: "seller", PayeeID: "shop", AmountMinor: 10, Currency: "USD", Method: "mobile_money", RequestKey: "key-000006"},
		"unknown method":    {PayeeType: "seller", PayeeID: "shop", AmountMinor: 10, Currency: "USD", Method: "bitcoin", RequestKey: "key-000007"},
		"no key":            {PayeeType: "seller", PayeeID: "shop", AmountMinor: 10, Currency: "USD", Method: "cash"},
		"unknown currency":  {PayeeType: "seller", PayeeID: "shop", AmountMinor: 10, Currency: "EUR", Method: "cash", RequestKey: "key-000008"},
	} {
		if err := s.Record(ctx, "admin", p); !errors.Is(err, domain.ErrInvalidPayout) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
