package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/api"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// The console reads negotiations from the real schema, and what it answers never carries the buyer's target or
// ceiling, a phone number or the text of a message.
func TestAdminNegotiations_ReadOnlyAndWithoutSecrets(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	db.Cleanup(t)
	ctx := context.Background()

	const (
		owner, buyer      = "5e11e700-0000-4000-8000-0000000000c1", "5e11e700-0000-4000-8000-0000000000c2"
		org               = "5e11e700-0000-4000-8000-00000000000c"
		seller, store     = "5e11e700-0000-4000-8000-0000000005c1", "5e11e700-0000-4000-8000-0000000007c1"
		category, listing = "5e11e700-0000-4000-8000-00000000c002", "5e11e700-0000-4000-8000-0000000001c1"
		neg               = "5e11e700-0000-4000-8000-00000000ec01"
		part, offer       = "5e11e700-0000-4000-8000-00000000ec02", "5e11e700-0000-4000-8000-00000000ec03"
		buyerPhone        = "+243810000062"
		supplierPhone     = "243810000099"
	)
	sellerUser(t, db, ctx, owner, "+243810000061")
	sellerUser(t, db, ctx, buyer, buyerPhone)
	createTestOrganization(t, db, ctx, org)
	createTestSeller(t, db, ctx, seller, owner, org)
	createTestStore(t, db, ctx, store, org)
	createTestCategory(t, db, ctx, category)
	createTestListing(t, db, ctx, listing, org, seller, store, category)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	run(`UPDATE users SET display_name = 'Marie Kalala' WHERE id = $1`, buyer)
	run(`UPDATE organizations SET display_name = 'Depot Limete' WHERE id = $1`, org)
	run(`INSERT INTO negotiations (id, buyer_id, title, quantity, currency, status, deadline) VALUES ($1, $2, 'Ciment 100 sacs', 100, 'USD', 'negotiating', NOW() + INTERVAL '1 day')`, neg, buyer)
	run(`INSERT INTO negotiation_mandates (negotiation_id, version, target_unit_minor, max_unit_minor, max_rounds, auto_counter, granted_by) VALUES ($1, 1, 91111, 93333, 3, true, $2)`, neg, buyer)
	run(`INSERT INTO negotiation_participants (id, negotiation_id, organization_id, listing_id, listing_title, list_unit_minor, status) VALUES ($1, $2, $3, $4, 'Ciment 50 kg', 1200, 'responded')`, part, neg, org, listing)
	run(`INSERT INTO negotiation_offers (id, negotiation_id, participant_id, round, author, source, unit_minor, quantity, delivery_days) VALUES ($1, $2, $3, 1, 'supplier', 'portal', 1100, 100, 4)`, offer, neg, part)
	run(`INSERT INTO negotiation_messages (negotiation_id, participant_id, channel, direction, body, recipient, idempotency_key, state, last_error) VALUES ($1, $2, 'whatsapp', 'out', 'TEXTE-DU-MESSAGE', $3, 'k-admin-1', 'failed', 'ERREUR-AVEC-NUMERO')`, neg, part, supplierPhone)
	run(`INSERT INTO negotiation_events (negotiation_id, participant_id, actor, kind, data) VALUES ($1, $2, 'supplier', 'supplier.offer', '{"secret":"DONNEE-DU-JOURNAL"}')`, neg, part)

	repo := postgres.NewAdminRepository(db.DB)
	for _, f := range []domain.AdminListFilter{{}, {Query: "depot"}, {Query: "marie"}, {Query: "ciment"}, {Status: "open"}, {Status: "negotiating"}} {
		list, total, err := repo.ListNegotiations(ctx, f, 20, 0)
		if err != nil || total != 1 || len(list) != 1 {
			t.Fatalf("filter %+v: %d %v", f, total, err)
		}
		if n := list[0]; n.Suppliers != 1 || n.Answered != 1 || n.BestUnitMinor != 1100 || n.BuyerName != "Marie Kalala" {
			t.Fatalf("line: %+v", n)
		}
	}
	for _, f := range []domain.AdminListFilter{{Status: "unsuccessful"}, {Query: "nobody"}, {Query: "%' OR '1'='1"}, {Query: "%"}} {
		if _, total, err := repo.ListNegotiations(ctx, f, 20, 0); err != nil || total != 0 {
			t.Fatalf("filter %+v should match nothing: %d %v", f, total, err)
		}
	}
	for _, missing := range []string{"5e11e700-0000-4000-8000-00000000ffff", "not-an-id"} {
		if _, err := repo.Negotiation(ctx, missing); !errors.Is(err, domain.ErrNegotiationNotFound) {
			t.Fatalf("%s: %v", missing, err)
		}
	}

	users := postgres.NewUserRepository(db.DB)
	mux := http.NewServeMux()
	api.NewAdminNegotiationHandler(repo, users).Register(mux)
	get := func(user, path string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if user != "" {
			req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{UserID: user}))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	// Neither a visitor nor the buyer themself reads the console.
	if code, _ := get("", "/api/v1/admin/negotiations"); code != http.StatusUnauthorized {
		t.Fatalf("visitor: %d", code)
	}
	if code, _ := get(buyer, "/api/v1/admin/negotiations/"+neg); code != http.StatusForbidden {
		t.Fatalf("buyer: %d", code)
	}
	run(`INSERT INTO roles (name) VALUES ('operator') ON CONFLICT (name) DO NOTHING`)
	if err := users.AssignRole(ctx, owner, domain.RoleOperator); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/admin/negotiations", "/api/v1/admin/negotiations/" + neg} {
		code, body := get(owner, path)
		if code != http.StatusOK || !json.Valid([]byte(body)) {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		for _, secret := range []string{"91111", "93333", buyerPhone[1:], supplierPhone, "TEXTE-DU-MESSAGE", "ERREUR-AVEC-NUMERO", "DONNEE-DU-JOURNAL"} {
			if strings.Contains(body, secret) {
				t.Fatalf("%s leaks %q: %s", path, secret, body)
			}
		}
	}
	if _, body := get(owner, "/api/v1/admin/negotiations/"+neg); !strings.Contains(body, `"state":"failed"`) || !strings.Contains(body, `"unit_minor":1100`) {
		t.Fatalf("detail: %s", body)
	}
}
