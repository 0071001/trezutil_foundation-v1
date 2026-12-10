-- What Trezutil has paid out to sellers and couriers, and the commission in force over time. Additive.
-- A payout row records money a person sent by hand (mobile money, cash); nothing here moves money. Rows are
-- append-only, like the other money records: a mistake is corrected by a row of the opposite sign.

-- +goose Up
CREATE TABLE IF NOT EXISTS payouts (
    id           VARCHAR(64) PRIMARY KEY,
    payee_type   VARCHAR(16) NOT NULL CHECK (payee_type IN ('seller', 'courier')),
    payee_id     VARCHAR(64) NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor <> 0),
    currency     CHAR(3) NOT NULL,
    method       VARCHAR(24) NOT NULL,
    reference    VARCHAR(80) NOT NULL DEFAULT '',
    note         VARCHAR(300) NOT NULL DEFAULT '',
    request_key  VARCHAR(80) NOT NULL,
    created_by   VARCHAR(64) NOT NULL,
    created_at   TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (request_key)
);
CREATE INDEX IF NOT EXISTS payouts_payee_idx ON payouts (payee_type, payee_id, created_at DESC);

CREATE TABLE IF NOT EXISTS commission_rates (
    id             VARCHAR(64) PRIMARY KEY,
    bps            INTEGER NOT NULL CHECK (bps BETWEEN 0 AND 5000),
    effective_from TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    created_by     VARCHAR(64) NOT NULL
);

DROP TRIGGER IF EXISTS trg_payouts_append_only ON payouts;
CREATE TRIGGER trg_payouts_append_only
    BEFORE UPDATE OR DELETE ON payouts
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

DROP TRIGGER IF EXISTS trg_commission_rates_append_only ON commission_rates;
CREATE TRIGGER trg_commission_rates_append_only
    BEFORE UPDATE OR DELETE ON commission_rates
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- +goose Down
DROP TABLE IF EXISTS commission_rates;
DROP TABLE IF EXISTS payouts;
