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
| SEC-003 | **P1** | No sign-out and no server-side revocation: refresh tokens were stateless, valid 30 days, not rotated. A stolen refresh token could not be cut off short of suspending the account. | `internal/application/identity/service.go` `Refresh`, `packages/auth/auth.go` | **Fixed in batch 2** (see `AUTHENTICATION_SECURITY.md`): server-side sessions (migration 000055), rotation, theft detection, `POST /auth/logout` and `/auth/logout-all`. Tests: `sessions_test.go`, `integration/auth_sessions_test.go`, `api.test.ts`. **Residual**: an access token already issued stays valid up to 15 minutes after sign-out. |
| SEC-009 | **P1** | A real-looking administrator e-mail and password were written in two test files and are in the git history (commit 473461b onward), which is on the GitHub remote. Whether it is the live password is not known to this audit. | `internal/application/identity/staff_test.go`, `packages/auth/password_test.go` | **Partly fixed**: replaced by a throwaway value in the working tree. The history still holds it: **if that was ever the real admin password, change it now** (the value is not repeated here). Check that the repository is private. |
| SEC-010 | **P1** | The payment handlers let every request through when no access policy was wired (`h.access == nil`), and answered 400 (missing `organization_id`) before checking that the caller was signed in. Production wiring sets the policy, so this was a latent fail-open, not an active hole. | `internal/api/payment_handlers.go` `authorize`; `cmd/payment-service/main.go` | **Fixed**: fail closed (403), and every `/api/v1/payments*` route answers 401 to an anonymous caller before any handler logic (`auth.RequireUserFor`). Tests: `TestPaymentHandlerWithoutAPolicyFailsClosed`, `TestRequireUserForRefusesAnonymousBeforeTheHandlerRuns`. |
| SEC-011 | **P1 (release hazard)** | In production the gateway container does not receive `TRUSTED_PROXY_HOPS` (its `environment` block in the compose file does not merge the shared one: checked read-only on the server, value empty on the gateway, `1` on identity). With the SEC-001 fix alone, every visitor would have shared the proxy's address and the new edge limits would have throttled everyone together. | `deployments/docker/docker-compose.app.yml` api-gateway | **Fixed before it could bite**: the variable is passed to the gateway; the gateway warns at start when it is 0 in production. **To do at deploy**: check `docker exec <gateway> printenv TRUSTED_PROXY_HOPS` prints 1. |
| SEC-012 | P2 | The OpenAPI contract did not describe the delivery, photo and sign-out routes (a contract test was failing since the delivery release). | `api/openapi/openapi.yaml` | **Fixed**; the contract test passes. |
| SEC-013 | **P1** | A code request costs a WhatsApp message. Only per-phone (5/hour) and per-address (20 per 10 min) limits protected it: a script with many addresses and many numbers could run up the bill and flood strangers. | `internal/api/identity_handlers.go` `RequestOTPH` | **Mitigated**: adaptive Turnstile challenge past 3 requests per address per 10 minutes (off until keys are set), honeypot field, edge limits. **Residual**: with no keys set nothing new applies; a country-prefix allowlist is not built. Tests: `botguard_handlers_test.go`, `botguard_test.go`, `challenge.test.tsx`. |
| SEC-014 | P2 | `GET /inventory` and the provider list took `limit`/`offset` without bounds (negative, huge). | `internal/api/handlers.go`, `provider_handlers.go` | **Fixed**: one bounded helper (`paging.go`, max 100, offset <= 10000) also used by the customer lists. Test: `paging_test.go`. |
| SEC-015 | **P0/P1** | A signed payment webhook reporting `captured` settled the payment without comparing the amount or the currency the provider reported with the recorded ones (the Stripe adapter already extracted both, the handler ignored them). A provider-side partial or different-currency payment would have marked the order paid in full. | `internal/application/payment/webhook_handler.go` `reconcilePayment`, `reconcileRefund` | **Fixed**: currency must match (case-insensitive) and an integer minor-unit amount must match exactly, for captures, authorizations and refund confirmations; a mismatch changes nothing and keeps the event for review. Test: `TestWebhookHandler_AmountOrCurrencyMismatchIsKeptForReview`. **Residual**: SasPay reports decimal amounts whose exact shape is unverified with the real provider, so only its currency is compared today. |
| SEC-016 | **P1 (latent)** | `UsageService.Grant` read an account, added to `granted` and wrote the whole row back: it could erase a concurrent reservation or consumption, and a retry granted twice (no idempotency key). No production code called it. | `internal/application/usage.go` | **Closed**: it now refuses (`ErrNotImplemented`); credits are added only through `GrantCreditsTx` (one transaction, one key, one ledger line). Test: `TestUsage_ConcurrentGrantsWithOneKeyApplyOnce` (12 concurrent callers, one grant). |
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
