package integration

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/application/payouts"
	"github.com/trezutil/trezutil/internal/domain"
)

type payoutRoles struct{}

func (payoutRoles) IsAdmin(_ context.Context, u string) bool         { return u == "admin" }
func (payoutRoles) CanManage(_ context.Context, _, _ string) bool { return true }

// What is owed, on real PostgreSQL (migration 000060): a captured payment of a handed-over order, the failed attempt
// beside it ignored, two administrators unable to pay the same debt, and payouts that cannot be rewritten.
func TestPayouts_OnTheRealSchema(t *testing.T) {
	f := newHotelFixture(t)
	ctx := context.Background()
	db := f.db.DB
	orderID := testUUID()
	exec(t, f.db, `INSERT INTO orders (id, organization_id, seller_id, customer_id, store_id, items, total_amount, currency, status, pricing_snapshot, payment_reference, delivery_reference, customer_reference, seller_reference, version)
		VALUES ($1, $2, $3, $4, $5, '[]', 2000, 'USD', 'fulfilled', '{}', '{}', '{}', '{}', '{}', 1)`, orderID, hOrgA, hSellerA, hGuest, hStoreA)
	provider := testUUID()
	exec(t, f.db, `INSERT INTO providers (id, organization_id, code, name, type, status, capabilities, configuration, secret_ref, health_status)
		VALUES ($1, $2, 'saspay', 'SasPay', 'PAYMENT', 'ACTIVE', '{PAYMENT}', '{}', '', 'HEALTHY')`, provider, hOrgA)
	pay := func(status string, amount, refunded int64) {
		exec(t, f.db, `INSERT INTO payments (id, organization_id, order_id, amount_minor, currency, payment_method_type, payment_method_id, provider_id, status, idempotency_key, refunded_amount_minor, captured_at)
			VALUES ($1, $2, $3, $4, 'USD', 'CARD', 'm', $8, $5, $6, $7, NOW())`, testUUID(), hOrgA, orderID, amount, status, testUUID(), refunded, provider)
	}
	pay("failed", 2000, 0)
	pay("partially_refunded", 2000, 500)

	store := postgres.NewPayoutStore(db)
	svc := payouts.New(store, payoutRoles{}, postgres.NewAdvisoryLocker(db))
	st, err := svc.Mine(ctx, "owner", hOrgA)
	if err != nil || len(st.Balances) != 1 || st.Balances[0].OwedMinor != 1500 || st.Balances[0].Name == "" {
		t.Fatalf("statement: %+v %v", st, err)
	}

	// Two administrators pay the same 15 USD at once: one payout only.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = svc.Record(ctx, "admin", domain.Payout{PayeeType: domain.PayeeSeller, PayeeID: hOrgA, AmountMinor: 1500, Currency: "USD", Method: "cash", RequestKey: "concurrent-" + string(rune('a'+i))})
		}(i)
	}
	wg.Wait()
	refused := 0
	for _, e := range results {
		if errors.Is(e, domain.ErrPayoutExceedsOwed) {
			refused++
		} else if e != nil {
			t.Fatal(e)
		}
	}
	history, _ := store.Payouts(ctx, domain.PayeeSeller, hOrgA)
	if refused != 1 || len(history) != 1 {
		t.Fatalf("refused %d, recorded %d", refused, len(history))
	}
	for _, stmt := range []string{`UPDATE payouts SET amount_minor = 1`, `DELETE FROM payouts`} {
		if _, err := db.ExecContext(ctx, stmt); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%q was not refused: %v", stmt, err)
		}
	}
	if err := svc.SetCommission(ctx, "admin", 800); err != nil {
		t.Fatal(err)
	}
	if bps, err := svc.Commission(ctx, "admin"); err != nil || bps != 800 {
		t.Fatalf("commission: %d %v", bps, err)
	}
}
