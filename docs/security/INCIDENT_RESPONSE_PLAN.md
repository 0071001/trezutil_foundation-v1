# Trezutil — Incident response plan

Who: the owner is the incident lead until someone else is named here. Keep a running log (time, action, who) from the first minute: it is the evidence and the post-mortem.
Where things are: server `ssh trezutil-vps` (deployment account, no root), logs `docker logs trezutil-<service>-1`, backups `~/backups/daily`, rollback `bash scripts/ops/rollback.sh`, alerts `infrastructure/prometheus/alerts.yml` (security group), audit trail table `audit_events` (append-only).

## Common steps for every incident
1. **Detect** — an alert, a user report, a provider notice. Write down the time and what was seen.
2. **Qualify** — what is touched (accounts, money, data, availability)? Is it still happening? Severity: *page* (money, admin access, data leak, outage) or *ticket*.
3. **Contain** — the smallest action that stops the harm without destroying evidence (below, per incident).
4. **Preserve evidence** — before restarting anything: `docker logs --since 48h trezutil-<svc>-1 > /tmp/incident-<svc>.log` for each service, a fresh dump (`bash scripts/ops/backup.sh`), copy `audit_events` rows for the period. Do not delete logs, do not "clean up".
5. **Eradicate** — remove the cause (rotate the secret, fix the code, close the account), not just the symptom.
6. **Restore** — return to normal service; verify (`/readyz`, a real sign-in, a test payment on a sandbox if money was involved).
7. **Communicate** — users affected (WhatsApp/e-mail, plain words: what happened, what we did, what they should do), providers (Stripe, SasPay, Meta/Kapso) when their keys or flows are involved, authorities if personal data left and the law requires it (to be confirmed with counsel once the legal entity is set).
8. **Learn** — within 7 days: a written post-mortem (timeline, cause, what worked, what did not), and a ticket for each fix.

## Emergency secret rotation (any suspected leak)
Order matters: rotate, redeploy, then verify the old one no longer works. Edit `deployments/docker/app.env` after `cp app.env app.env.bak-<date>`; recreate the services that read it (`deploy.sh` or `docker compose … up -d <service>`).
| Secret | Effect of rotating | Notes |
|---|---|---|
| `JWT_SECRET` | **Every session ends** (access and refresh tokens stop verifying); everyone signs in again | Use for any suspicion of token forgery. 32+ random chars, different from `OTP_CODE_SECRET`. |
| `OTP_CODE_SECRET` | Pending sign-in codes stop working (5-minute codes) | Harmless to rotate. |
| `HANDOVER_CODE_SECRET` | Open delivery handover codes change; couriers/buyers must be given the new ones | Rotate only between deliveries if possible. |
| `STRIPE_SECRET_KEY`, webhook secret | Roll in the Stripe dashboard first, then `app.env` | Webhooks fail between the two steps: do them back to back. |
| SasPay credentials / webhook secret | As above, in SasPay's console | |
| Kapso API key, `WHATSAPP_*` tokens, WhatsApp app secret | Revoke in Kapso/Meta, create new, set with `scripts/ops/set-whatsapp-token.sh` etc. | Webhook signature secret: rotate in Kapso, then `app.env`. |
| `ANTHROPIC_API_KEY` | `scripts/ops/set-anthropic-key.sh` | Check provider usage for abuse. |
| `POSTGRES_PASSWORD` | Change in PostgreSQL **and** `app.env` together, restart all services | Never only one side. |
| `METRICS_TOKEN` | Monitoring scrape must be updated | |
| Staff passwords | Admin console → account password reset; or `trezutil-admin` CLI | Ends no session by itself: also rotate `JWT_SECRET` if compromise is suspected. |

## Scenarios
### 1. Administrator account compromised
*Detect*: alert `TrezutilStaffLoginFailures`, an unexpected admin action in `audit_events`, a report. *Contain*: suspend the account (admin console, or another admin), rotate `JWT_SECRET` (ends the attacker's sessions), reset that person's password. *Evidence*: `audit_events` by `actor_id` for the period; identity-service logs by `request_id`; the sources of the sign-ins. *Eradicate*: find how it got in (reused password? phished?), check what the account changed (roles granted, credits granted, providers disabled, prices) and reverse it with correcting entries. *Restore/communicate*: confirm no other admin was touched; tell the owner of any data they could see.

### 2. User account theft
*Detect*: `TrezutilRefreshTokenReuse`, a user says "I did not do this". *Contain*: `POST /auth/logout-all` for that user (or revoke through the database/admin), suspend if money is moving. A refresh-token reuse already revoked that sign-in. *Evidence*: logs for `security.refresh_token_reuse`, orders and payments of the user in the period. *Eradicate*: the phone is the credential — ask whether the SIM or WhatsApp was taken over; unlink and relink the number once the person is verified. *Communicate*: the user, in plain words.

### 3. Payment fraud
*Detect*: `TrezutilPaymentFailures`, webhook events kept for review (`payment_webhook_events.status = 'review'`), a mismatch between provider and ledger. *Contain*: disable the provider for the organization if it is being abused (admin console), pause refunds. *Evidence*: the webhook event bodies (stored), ledger lines, provider dashboard exports. *Eradicate*: never loosen verification to "make it work". Reconcile (`reconcile.go` report): any difference is a person's decision, with a correcting ledger line (the ledger is append-only). *Communicate*: the provider's fraud contact; affected buyers/sellers.

### 4. Data leak
*Detect*: a report, a provider notice, unexpected public data (anonymous seller views are redacted by design: a phone number visible anonymously is a bug). *Contain*: disable the leaking endpoint or route at nginx/gateway, rotate keys if they were exposed. *Evidence*: access logs for the endpoint and period; which fields, which rows. *Communicate*: scope (who, what), legal duty to notify (see step 7), the people affected.

### 5. Automated attack
*Detect*: `TrezutilEdgeRateLimitSurge`, `TrezutilBotSignals`, CPU/latency. *Contain*: identify the source addresses in the "edge rate limit reached" warnings; block at nginx (`deny`) or Cloudflare; lower `RATE_LIMIT_<CLASS>` temporarily; set the Turnstile keys to enable the challenge. Do not block shared mobile ranges wholesale. *Restore*: relax limits once calm.

### 6. Platform unavailable
*Detect*: `TrezutilServiceDown` / `TrezutilNotReady`, users. *Contain/restore*: `docker compose ps`, service logs; the last deployment suspected → `bash scripts/ops/rollback.sh`; disk full → free space (`docker system df`, old backups) before anything else; database unreachable → PostgreSQL logs, then the recovery runbook in `BACKUP_DISASTER_RECOVERY.md`. *Communicate*: a short status on WhatsApp/home banner if longer than 15 minutes.

### 7. API keys compromised
Rotate (table above), then read the provider's usage/audit for what was done with them (Stripe events, Meta/Kapso messages sent, Anthropic usage). Treat anything sent in that window as suspect.

### 8. Fraudulent ledger modification
The ledgers (`payment_ledger`, `usage_ledger`, `credit_grants`) refuse UPDATE/DELETE (migration 000056). A change therefore needs a privileged database account: check `pg_stat_activity`, the server's SSH log (`/var/log/auth.log`, needs root) and `docker exec` history. *Contain*: change the database password, rotate `POSTGRES_PASSWORD`, take a dump now. *Verify*: re-run the reconciliation; compare against the latest verified backups (`restore-check.sh`) to find the first difference. Re-enabling a trigger someone disabled is a correction, not a fix: find who.

## Contacts to fill in (empty on purpose: not invented)
Owner phone: ____ · Backup person: ____ · Hosting support: ____ · Stripe / SasPay / Kapso incident contacts: ____ · Lawyer / data-protection contact: ____
