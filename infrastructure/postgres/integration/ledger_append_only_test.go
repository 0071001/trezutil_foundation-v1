package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

// Posted money and credit lines cannot be changed or removed by ordinary statements (migration 000056): a correction
// is a new line. Inserting stays free.
func TestLedgers_AreAppendOnly(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	tenant := testUUID()
	createTestOrganization(t, db, ctx, tenant)
	account := seedAccount(t, db, ctx, tenant, 0)
	granter := postgres.NewCreditAccountRepository(db.DB)
	if ok, _, err := granter.GrantCreditsTx(ctx, account, "append-only-1", domain.CreditGrantSourceManual, 100, tenant, "test-period", nil, "test"); err != nil || !ok {
		t.Fatalf("grant: %v %v", ok, err)
	}
	if _, err := db.DB.ExecContext(ctx, `INSERT INTO payment_ledger (organization_id, account, entry_type, amount_minor, currency, idempotency_key, status, posted_at)
		VALUES ($1, 'cash', 'DEBIT', 1000, 'USD', 'append-only-line', 'posted', NOW())`, tenant); err != nil {
		t.Fatalf("inserting a ledger line must stay possible: %v", err)
	}
	for _, c := range []struct{ name, stmt string }{
		{"payment ledger update", `UPDATE payment_ledger SET amount_minor = 1 WHERE idempotency_key = 'append-only-line'`},
		{"payment ledger delete", `DELETE FROM payment_ledger WHERE idempotency_key = 'append-only-line'`},
		{"usage ledger update", `UPDATE usage_ledger SET amount = 999999 WHERE account_id = $1`},
		{"usage ledger delete", `DELETE FROM usage_ledger WHERE account_id = $1`},
		{"credit grant update", `UPDATE credit_grants SET amount = 999999 WHERE account_id = $1`},
		{"credit grant delete", `DELETE FROM credit_grants WHERE account_id = $1`},
	} {
		args := []interface{}{}
		if strings.Contains(c.stmt, "$1") {
			args = append(args, account)
		}
		if _, err := db.DB.ExecContext(ctx, c.stmt, args...); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s was not refused: %v", c.name, err)
		}
	}
	var n int
	if err := db.DB.QueryRowContext(ctx, `SELECT count(*) FROM usage_ledger WHERE account_id = $1`, account).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the ledger line is gone or duplicated: %d %v", n, err)
	}
}
