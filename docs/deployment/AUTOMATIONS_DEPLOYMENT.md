# Deploying automations

Branch `feature/automations`, on top of what production runs (`feature/food-ordering`, fb55485).
**Nothing is done until you push and say so.**

## What changes
- Price alerts (WhatsApp and web), low-stock alerts (a dish at zero is marked sold out), daily menu reset.
- A page `/automations` replacing the "soon" menu entry.
- **One migration**, additive: `000059_automations`.
- **No new setting and no new secret.** The conversation service runs the rules every minute (each rule at most every 5 minutes).
- Nothing about payments, orders or sign-in changes.

## 1. Push (you)
```
cd D:\dev\Projects\trezutil-food
git push origin feature/automations
```

## 2. Deploy (tell me "poussé" and I run it)
```
cd ~/trezutil
git fetch origin feature/automations && git checkout -B feature/automations origin/feature/automations
bash scripts/ops/deploy.sh --check
bash scripts/ops/deploy.sh        # backup, build, migrate, start, health
```

## 3. Checks right after
1. `/readyz` 200; `check-seo.sh https://trezutil.com` passes.
2. `schema_migrations` contains 59.
3. No `"level":"error"` in the six services for five minutes; no "automations could not be run" in the conversation service.
4. `GET /api/v1/automations` without a token is 401.

## 4. First real test (one phone)
| # | Do | Expect |
|---|---|---|
| 1 | WhatsApp: "préviens-moi quand ciment est à moins de 1000 $" | "Alerte créée" |
| 2 | Wait up to 6 minutes (if such an offer exists) | One message listing the offers, once |
| 3 | "mes alertes", then "supprimer alerte 1" | The list, then "Supprimée" |
| 4 | `/automations` signed in | The rules, pause and delete work |

## Rollback
`bash scripts/ops/rollback.sh` restores the previous images; the `automations` table stays, unused. To stop all messages without a rollback: `UPDATE automations SET active = FALSE;` (ask first: it changes people's settings).

## Known limits
- Outside WhatsApp's 24 hours an alert goes through the delivery template (`DELIVERY_WHATSAPP_TEMPLATE`), classed "marketing" by Meta; a dedicated template is advised before many people use alerts.
- A person without a phone number on their account receives nothing.
- No real message has been sent yet; the full integration suite result is the one to wait for before pushing.
