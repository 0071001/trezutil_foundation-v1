# Trezutil — Financial integrity audit (batch 4)

Read in code and re-proved on a throwaway PostgreSQL (never production). Nothing here was run against a real payment provider.

## What was verified sound
| Property | Mechanism | Proof |
|---|---|---|
| A payment is paid only by the provider's signed word | Webhook signature (Stripe `t=…,v1=` HMAC with tolerance; SasPay HMAC), then persisted and claimed once, then state machine | existing webhook tests; the frontend's "paid" is never trusted |
| No double processing of one event | `payment_webhook_events` claimed once, reclaimed only when abandoned | `TestAccounting_WebhookEventsAreClaimedOnceAndReclaimedOnlyWhenAbandoned`, `TestPaymentIntegration_ConcurrentWebhook` |
| No double ledger posting | unique index `uq_payment_ledger_posting` (migration 000038) | `TestPaymentIntegration_LedgerExactlyOnce` |
| No double capture or refund under concurrency | per-payment advisory lock across instances (`AdvisoryLocker`), refunds in flight count against what remains | `TestPaymentIntegration_ConcurrentCapture`, `ConcurrentRefund`, `ConcurrentFullRefunds_ExactlyOneProviderRefund`, `RefundExceedsAmount` |
| Idempotent create / refund | idempotency key per organisation, conflict when the same key carries other terms | `IdempotencyCreate`, `IdempotencyConflict`, `RefundIdempotency` |
| Credits never overdrawn | balance-guard `UPDATE` on `credit_accounts` | `TestUsage_ConcurrentReservations_OverdrawPrevented`, `ConcurrentMixedSizeReservations`, `ConcurrentGrantAndReserve` |
| A credit grant applies once | `credit_grants` unique idempotency key, same transaction as the balance and the ledger line | `TestCreditGrant_Idempotent`, `TestUsage_ConcurrentGrantsWithOneKeyApplyOnce` |
| Clients cannot set credits or prices | grants are admin-only (`adminmanage.GrantCredits`, 1..1,000,000, reason required, audited); credit-purchase metadata keys (`credit_pack`, `plan_id`, `owner_*`…) are stripped from client input; order prices come from the listing, quantity is positive and capped | code reading + `payment_handlers.go` |
| Capture/refund need staff | `AccessPolicy.CanManage`; buyers may only create, view and cancel their own | `identity_security_test.go` |
| Orders are never paid by intent alone | an order becomes paid from the payment's captured state (`syncOrderWithPayment`) | `order_sync.go` |

## Findings of this batch
- **SEC-015 (fixed)**: webhook amount and currency were never compared. Now enforced, with tests.
- **SEC-016 (closed)**: the unsafe read-modify-write `UsageService.Grant`.
- Noted, not a defect: `FindByIDForUpdate` runs outside a transaction (its row lock is released at once); mutual exclusion really comes from the advisory lock, which production wires (`postgres.NewAdvisoryLocker`). A handler built without a locker would lose it: keep the wiring test in mind when adding services.
- Noted: `pendingRefunds` reads at most 100 refunds of a payment; more than 100 pending refunds on one payment is not a real case.

## Open items
1. **SasPay amount check**: its `amount`/`charged` fields are decimals with possible fees added on top; compare them once a real transaction's payload is available (today only the currency is compared). A wrong comparison would stall genuine payments, so it is deliberately not guessed.
2. **Audit trail is a log stream** for most actions; only the admin audit table is protected against rewrite (SEC-007). A hash-chained or write-once ledger audit is proposed for batch 7.
3. **Reconciliation**: `reconcile.go` exists; a scheduled run with an alert on any difference is a batch 7 item (monitoring).
4. **Real providers untested**: Stripe and SasPay behaviour is proven against emulators and signatures only.
