# Deploying payouts and seller order alerts

Branch `feature/automations`. Migrations **000060** (payouts) and **000061** (seller_orders), both additive. No new required setting (`SELLER_ORDER_REMINDER_MINUTES` defaults to 120).

## Checked on production on 2026-12-10 (read only)

- Runs `3b7901e`; neither new table exists yet.
- `HANDOVER_CODE_SECRET`, `DELIVERY_WHATSAPP_TEMPLATE` and its language are set.
- 57 GB free; recent backups present (`deploy.sh` takes another before migrating).
- No order paid in the last 24 h, so the first start announces nothing. Two orders paid on 2026-11-30 and 12-01 (`CE8A15`, `656C6E`) are still `paid`: they will not be announced and need a person.
- 46 of 47 stores have no active owner, and the 47 stores share three numbers (very likely demonstration data). Without an owner, admin or manager their orders cannot be answered, yet their offers can be ordered: decide what to do with them.

## Steps

```bash
# on the workstation, after the full test suite has passed
git push origin feature/automations

# on the server
cd ~/trezutil
git fetch origin feature/automations
git checkout -B feature/automations origin/feature/automations
bash scripts/ops/deploy.sh --check
bash scripts/ops/deploy.sh
```

## After

- Six services up, `readyz` ok, no errors in their logs, both tables present.
- `/api/v1/admin/payouts` and `/api/v1/sellers/payouts` answer 401 without a session.
- With a real phone: pay a small order from a test store whose owner has that number, answer `accepter`, then `remise`.

## Rollback

`bash scripts/ops/rollback.sh`. The two new tables can stay: the previous version ignores them.
