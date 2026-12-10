package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

// The questions automations ask, on real PostgreSQL (migration 000059).
func TestAutomations_Queries(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := postgres.NewAutomationStore(db.DB)
	f := makeRestaurantStore(t, db, ctx, "auto") // org, store, a published dish "Poulet mayo" at 7.50 USD

	// Storage round trip, due rules, run record.
	now := time.Now().UTC().Truncate(time.Second)
	a := &domain.Automation{ID: domain.NewID(), UserID: "u1", Kind: domain.AutomationPriceAlert, Active: true, CreatedAt: now,
		Params: domain.AutomationParams{Query: "poulet", MaxMinor: 800, Currency: "USD"}}
	if err := store.Create(ctx, a); err != nil {
		t.Fatal(err)
	}
	due, err := store.Due(ctx, now.Add(time.Minute), 10)
	if err != nil || len(due) != 1 || due[0].Params.Query != "poulet" {
		t.Fatalf("due: %+v %v", due, err)
	}
	if err := store.Ran(ctx, a.ID, domain.AutomationState{Told: []string{"x"}}, now, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get(ctx, a.ID); got.LastFiredAt == nil || len(got.State.Told) != 1 {
		t.Fatalf("after run: %+v", got)
	}
	if due, _ := store.Due(ctx, now.Add(-time.Minute), 10); len(due) != 0 {
		t.Fatalf("just run, not due: %d", len(due))
	}

	// Offers under a price: words, accents, currency, and a typed % is not a wildcard.
	found, err := store.OffersUnder(ctx, []string{"poulet", "mayo"}, "USD", 800, "u1", 10)
	if err != nil || len(found) != 1 || found[0].PriceMin != 750 {
		t.Fatalf("found: %+v %v", found, err)
	}
	for name, c := range map[string]struct {
		words    []string
		currency string
		max      int64
	}{
		"too expensive": {[]string{"poulet"}, "USD", 700}, "other currency": {[]string{"poulet"}, "CDF", 10_000_000},
		"other word": {[]string{"ciment"}, "USD", 800}, "a percent": {[]string{"%"}, "USD", 800},
	} {
		if got, _ := store.OffersUnder(ctx, c.words, c.currency, c.max, "u1", 10); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}

	// Stock: only counted offers; a dish at zero is marked sold out, and restored only when it has stock again.
	if low, err := store.LowStock(ctx, f.org, 5); err != nil || len(low) != 0 {
		t.Fatalf("an uncounted offer is never low: %+v %v", low, err)
	}
	exec(t, db, `INSERT INTO listing_availability (listing_id, status, quantity) VALUES ($1, 'in_stock', 3)`, f.dish)
	low, err := store.LowStock(ctx, f.org, 5)
	if err != nil || len(low) != 1 || low[0].Remaining != 3 {
		t.Fatalf("from the offer's count: %+v %v", low, err)
	}
	exec(t, db, `INSERT INTO inventory_resources (tenant_id, listing_id, resource_type, total, consumed) VALUES ($1, $2, 'COUNTABLE', 4, 4)`, f.org, f.dish)
	if low, _ = store.LowStock(ctx, f.org, 5); len(low) != 1 || low[0].Remaining != 0 {
		t.Fatalf("inventory wins over the offer's count: %+v", low)
	}
	exec(t, db, `INSERT INTO restaurants (store_id, organization_id) VALUES ($1, $2)`, f.store, f.org)
	exec(t, db, `INSERT INTO menu_items (listing_id, store_id) VALUES ($1, $2)`, f.dish, f.store)
	if ok, err := store.SoldOutDish(ctx, f.dish); err != nil || !ok {
		t.Fatalf("sold out: %v %v", ok, err)
	}
	if ok, _ := store.SoldOutDish(ctx, f.dish); ok {
		t.Fatal("already sold out")
	}
	if n, err := store.RestoreMenu(ctx, f.store); err != nil || n != 0 {
		t.Fatalf("no stock: it stays sold out: %d %v", n, err)
	}
	exec(t, db, `UPDATE inventory_resources SET total = 10 WHERE listing_id = $1`, f.dish)
	if n, _ := store.RestoreMenu(ctx, f.store); n != 1 {
		t.Fatalf("restored: %d", n)
	}

	if err := store.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, a.ID); !errors.Is(err, domain.ErrAutomationNotFound) {
		t.Fatalf("deleted twice: %v", err)
	}
}
