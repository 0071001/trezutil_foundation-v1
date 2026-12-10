-- Company procurement with sealed pro forma quotes (docs/architecture/PROCUREMENT.md). Additive.
-- Quotes and events are append-only: a revision is a new row, and nothing already written changes.

-- +goose Up
CREATE TABLE IF NOT EXISTS procurement_profiles (
    organization_id    UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    legal_name         VARCHAR(255) NOT NULL,
    rccm               VARCHAR(60) NOT NULL DEFAULT '',
    id_nat             VARCHAR(60) NOT NULL DEFAULT '',
    nif                VARCHAR(60) NOT NULL DEFAULT '',
    address            VARCHAR(500) NOT NULL DEFAULT '',
    min_quotes         INTEGER NOT NULL DEFAULT 3 CHECK (min_quotes BETWEEN 1 AND 10),
    min_response_hours INTEGER NOT NULL DEFAULT 72 CHECK (min_response_hours BETWEEN 1 AND 720),
    second_approval    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS procurement_requests (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id   UUID NOT NULL REFERENCES procurement_profiles(organization_id) ON DELETE CASCADE,
    number            VARCHAR(24) NOT NULL,
    title             VARCHAR(200) NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'consulting'
                      CHECK (status IN ('consulting', 'opened', 'awaiting_approval', 'awarded', 'cancelled')),
    currency          CHAR(3) NOT NULL,
    delivery_place    VARCHAR(300) NOT NULL DEFAULT '',
    delivery_date     DATE,
    budget_minor      BIGINT CHECK (budget_minor IS NULL OR budget_minor > 0),  -- never shown to a supplier
    conditions        VARCHAR(2000) NOT NULL DEFAULT '',
    min_quotes        INTEGER NOT NULL CHECK (min_quotes BETWEEN 1 AND 10),     -- the policy when it was launched
    second_approval   BOOLEAN NOT NULL,
    deadline          TIMESTAMPTZ NOT NULL,
    created_by        UUID NOT NULL,
    opened_by         UUID,
    opened_at         TIMESTAMPTZ,
    derogation        VARCHAR(1000) NOT NULL DEFAULT '',
    awarded_invitation UUID,
    justification     VARCHAR(2000) NOT NULL DEFAULT '',
    awarded_by        UUID,
    awarded_at        TIMESTAMPTZ,
    approved_by       UUID,
    approved_at       TIMESTAMPTZ,
    cancel_reason     VARCHAR(1000) NOT NULL DEFAULT '',
    version           INTEGER NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, number)
);
CREATE INDEX IF NOT EXISTS procurement_requests_org_idx ON procurement_requests (organization_id, created_at DESC);

CREATE TABLE IF NOT EXISTS procurement_lines (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id  UUID NOT NULL REFERENCES procurement_requests(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL CHECK (position >= 1),
    designation VARCHAR(300) NOT NULL,
    quantity_x100 BIGINT NOT NULL CHECK (quantity_x100 > 0),
    unit        VARCHAR(40) NOT NULL DEFAULT '',
    specs       VARCHAR(1000) NOT NULL DEFAULT '',
    UNIQUE (request_id, position)
);

-- A supplier is invited by phone number: only an account holding that number may answer.
CREATE TABLE IF NOT EXISTS procurement_invitations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id  UUID NOT NULL REFERENCES procurement_requests(id) ON DELETE CASCADE,
    name        VARCHAR(255) NOT NULL,
    phone       VARCHAR(24) NOT NULL,          -- international digits
    declined_at TIMESTAMPTZ,
    decline_reason VARCHAR(500) NOT NULL DEFAULT '',
    invited_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (request_id, phone)
);
CREATE INDEX IF NOT EXISTS procurement_invitations_phone_idx ON procurement_invitations (phone, invited_at DESC);

CREATE TABLE IF NOT EXISTS procurement_quotes (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id  UUID NOT NULL REFERENCES procurement_invitations(id) ON DELETE RESTRICT,
    revision       INTEGER NOT NULL CHECK (revision >= 1),
    submitted_by   UUID NOT NULL,
    supplier_name  VARCHAR(255) NOT NULL,
    rccm           VARCHAR(60) NOT NULL DEFAULT '',
    id_nat         VARCHAR(60) NOT NULL DEFAULT '',
    nif            VARCHAR(60) NOT NULL DEFAULT '',
    lines          JSONB NOT NULL,
    vat_bps        INTEGER NOT NULL CHECK (vat_bps BETWEEN 0 AND 5000),
    delivery_days  INTEGER NOT NULL CHECK (delivery_days BETWEEN 0 AND 730),
    validity_days  INTEGER NOT NULL CHECK (validity_days BETWEEN 1 AND 365),
    payment_terms  VARCHAR(500) NOT NULL DEFAULT '',
    note           VARCHAR(1000) NOT NULL DEFAULT '',
    subtotal_minor BIGINT NOT NULL CHECK (subtotal_minor >= 0),
    vat_minor      BIGINT NOT NULL CHECK (vat_minor >= 0),
    total_minor    BIGINT NOT NULL CHECK (total_minor >= 0),
    complete       BOOLEAN NOT NULL,
    submitted_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, revision)
);

CREATE TABLE IF NOT EXISTS procurement_events (
    id         BIGSERIAL PRIMARY KEY,
    request_id UUID NOT NULL REFERENCES procurement_requests(id) ON DELETE RESTRICT,
    actor_id   UUID NOT NULL,
    kind       VARCHAR(40) NOT NULL,
    detail     VARCHAR(2000) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS procurement_events_request_idx ON procurement_events (request_id, id);

CREATE TRIGGER procurement_quotes_append_only BEFORE UPDATE OR DELETE ON procurement_quotes
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();
CREATE TRIGGER procurement_events_append_only BEFORE UPDATE OR DELETE ON procurement_events
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- +goose Down
DROP TABLE IF EXISTS procurement_events;
DROP TABLE IF EXISTS procurement_quotes;
DROP TABLE IF EXISTS procurement_invitations;
DROP TABLE IF EXISTS procurement_lines;
DROP TABLE IF EXISTS procurement_requests;
DROP TABLE IF EXISTS procurement_profiles;
