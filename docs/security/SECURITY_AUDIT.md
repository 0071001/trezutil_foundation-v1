# Trezutil — Security audit, batch 1 (inventory and first findings)

Branch `security/fortress`, from `seo/foundations` @ 7bd8c6e (the version in production). Date: 2026-12-06.
Nothing in this batch was run against production. Every finding below was read in code; the ones marked **fixed** have a test.

## 1. What this batch covers, and what it does not

Covered: the gateway, the sign-in and session code, the payment webhook path, the sign-in and upload handlers, the
deployment files, and the existing security documentation (`docs/SECURITY.md`, `docs/finalization/HARDENING_PASS_1.md`).
**Not yet audited** (later batches): the whole route-by-route authorization review, the ledger and refund code line by
line, the WhatsApp webhook, AI tool execution, the real state of the VPS (firewall, SSH, PostgreSQL roles, backups
restore), Cloudflare. No part of this is declared secure by this document.

## 2. Map (from the code)

| Layer | What exists |
|---|---|
| Edge | nginx on the host (TLS), one published port (gateway 8080). Cloudflare: not in front today (to confirm on the VPS). |
| Gateway | `internal/gateway`: routing to 5 upstreams, body cap (1 MiB), security headers, CSP (report-only), CORS allowlist, request ids, metrics behind a token. |
| Services | identity, search, conversation, order(commerce), payment; private compose network; PostgreSQL 16, OpenSearch 2.17 (security plugin off, internal only). |
| Sign-in | phone OTP by WhatsApp (5 min code, per-phone and per-address limits, lockout 15 min), Google (nonce used once), staff e-mail + password (own limiter). Access token 15 min, refresh token 30 days. |
| Payments | Stripe and SasPay adapters; webhook: signature check, event persisted then claimed once, amounts and references compared, mismatches kept for review (`payment_webhook_events`, unique posting index on `payment_ledger`). |
| Limits that existed | per phone (OTP), per address on sign-in endpoints, per user on conversation messages, per sender on WhatsApp. All in process memory. No Redis in the application stack. |

## 3. Findings

| Id | Risk | Finding | Where | Status |
|---|---|---|---|---|
| SEC-001 | **P1** | With `TRUSTED_PROXY_HOPS=0` (the default) the gateway took the **last** `X-Forwarded-For` entry as the client address. With no proxy in front, that entry is written by the client: changing it on every request defeats every per-address limit. | `internal/gateway/gateway.go` `clientIP` | **Fixed**: the header is only read when at least one trusted proxy is configured. Tests: `TestEdgeLimitIgnoresForgedForwardedFor`, `TestEdgeLimitBehindOneProxyKeysOnTheAddressItAppended`. Production sets the value to 1, so it was not exploitable there as configured (to confirm on the server). |
| SEC-002 | **P1** | No general rate limit at the edge: only sign-in endpoints and conversation messages were limited. Search, offers, photos, order and payment creation, delivery endpoints and uploads could be called without bound (scraping, resource use). | gateway (absent) | **Fixed**: `internal/gateway/ratelimit.go`, five classes (AUTH 40, UPLOAD 30, WRITE 90, PUBLIC 240, OTHER 600 per minute per address), configurable `RATE_LIMIT_<CLASS>` (0 = off), 429 with `Retry-After`, webhooks never limited. Tests in `ratelimit_test.go`. **Residual**: counters are per process (fine for one gateway; with several, the edge must share them); limits are per address, so they stop scripts, not distributed ones. |
| SEC-003 | **P1** | No sign-out and no server-side revocation: refresh tokens are stateless, valid 30 days, not rotated, and `Refresh` only re-checks that the user is not suspended. A stolen refresh token cannot be cut off short of suspending the account. | `internal/application/identity/service.go` `Refresh` (l.212), `packages/auth/auth.go` l.62 | **Open**. Proposed: refresh token with an id stored in a table, rotation on each use with reuse detection, `POST /auth/logout`, "sign out everywhere"; needs a migration, so it is submitted for validation first. |
| SEC-004 | **P1** | Every service and the migrations use the same PostgreSQL account, which in the compose file is the container's superuser (`POSTGRES_USER`). A flaw in any service has full database rights. | `deployments/docker/docker-compose.app.yml` (`DATABASE_URL`, `postgres` service) | **Open**. Proposed: a migration role and a limited application role (no DDL, no superuser); needs a tested switch on staging, so not done here. |
| SEC-005 | P2 | Listing photos are stored in PostgreSQL; there is no per-seller quota (only the 30/min edge limit now). | `internal/api/listing_image_handlers.go` | Open. Proposed: a per-organization count/size cap. |
| SEC-006 | P2 | Database connections use `sslmode=disable` by default (private network). OpenSearch security plugin is off (private network). | compose file | Accepted while the network stays private; document and re-check. |
| SEC-007 | P2 | Audit trail for general actions is a log stream; only some tables are protected against rewrite. | `docs/finalization/HARDENING_PASS_1.md` §5 | Open (batch 4/7). |
| SEC-008 | P2 | CSP is `report-only` in production until a real payment has been made under the enforced policy. | gateway CSP | Open; blocked on a real payment test. |

## 4. Checked and found sound (by reading, not by attack)

- Payment webhooks: signature required, duplicates idempotent, events that contradict recorded state are kept for review.
- Identity comes from the verified token; the admin and role checks read the database, so a revoked role stops at once.
- Photo upload requires a seller, caps the size, and the image is validated by the application; served with `nosniff` and a sandbox CSP.
- Sign-in codes are never logged (existing log-scan check in the hardening pass).

## 5. Next batches (each submitted before any risky step)

2. Sessions (SEC-003) and access control, route by route with a generated matrix test.
3. Anti-bot: challenge on repeated sign-in failures, honeypot, anti-scraping beyond the edge limit.
4. Ledger, credits and refunds, line by line; concurrency tests.
5. VPS (read-only inspection first), Cloudflare plan, database roles (SEC-004), backups restore proof.
6. WhatsApp webhook, AI tool execution.
7. Monitoring and alerts, incident plan. 8. CI security scans, final report with residual risks.
