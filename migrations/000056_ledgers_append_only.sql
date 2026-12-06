-- Money and credit ledgers become append-only for ordinary operations: a posted line is never changed or removed by
-- the application, a bug or a stray statement; a correction is a new, opposite line. The same guard already protects
-- audit_events (000025). A database owner can still disable a trigger on purpose; that is a deliberate act that
-- leaves its own trace (the DDL), not an accident.
--
-- Additive: no data changes. Nothing in the application updates or deletes these rows (checked), and the
-- foreign keys from payments/accounts to them are never exercised by a delete.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ledger_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% is append-only (% refused): record a correcting line instead', TG_TABLE_NAME, TG_OP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_payment_ledger_append_only ON payment_ledger;
CREATE TRIGGER trg_payment_ledger_append_only
    BEFORE UPDATE OR DELETE ON payment_ledger
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

DROP TRIGGER IF EXISTS trg_usage_ledger_append_only ON usage_ledger;
CREATE TRIGGER trg_usage_ledger_append_only
    BEFORE UPDATE OR DELETE ON usage_ledger
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

DROP TRIGGER IF EXISTS trg_credit_grants_append_only ON credit_grants;
CREATE TRIGGER trg_credit_grants_append_only
    BEFORE UPDATE OR DELETE ON credit_grants
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- +goose Down
DROP TRIGGER IF EXISTS trg_credit_grants_append_only ON credit_grants;
DROP TRIGGER IF EXISTS trg_usage_ledger_append_only ON usage_ledger;
DROP TRIGGER IF EXISTS trg_payment_ledger_append_only ON payment_ledger;
DROP FUNCTION IF EXISTS ledger_append_only();
