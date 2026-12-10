# Deploying food ordering and security batches 6 to 8

Branch `feature/food-ordering`. Production runs `security/fortress` at 5ca3a2b (security batches 1 to 4).
**Nothing in this document is done until you push and say so.**

## What this release changes
- **Food ordering**: restaurants (console, admin validation), "near me", menus, cart, orders with delivery or pickup, restaurant answers, automatic refunds, WhatsApp ordering. A photo sent alone on WhatsApp now asks "publish or search?".
- **Security batches 6 to 8** (committed since the last deployment): WhatsApp replay age limit, media download guard (production only), stronger AI output filter, inbound text cap, append-only ledgers, security metrics and alerts, stricter image checks.
- **Migrations**, forward-only, additive: `000056_ledgers_append_only` (triggers; no data touched), `000057_restaurants`, `000058_food_orders`.
- **New settings**, all optional with defaults: `FOOD_ACCEPT_MINUTES` (5), `FOOD_REFUND_SECONDS` (30). No new secret: `HANDOVER_CODE_SECRET` (already set) also derives pickup codes.

## 1. Push (you)
```
cd D:\dev\Projects\trezutil-food
git push origin feature/food-ordering
```

## 2. Deploy (on the VPS, as `trezutil-deploy`; or tell me "poussé" and I run it)
```
cd ~/trezutil
git fetch origin feature/food-ordering && git checkout -B feature/food-ordering origin/feature/food-ordering
bash scripts/ops/deploy.sh --check     # changes nothing
bash scripts/ops/deploy.sh             # backup, build, migrate, start, health
```
The backup taken by `deploy.sh` is the way back for the data.

## 3. Checks right after
1. `docker exec trezutil-api-gateway-1 printenv TRUSTED_PROXY_HOPS` prints `1`.
2. `curl -s https://trezutil.com/readyz` is 200; `bash scripts/ops/check-seo.sh https://trezutil.com` passes.
3. `schema_migrations` contains 56, 57 and 58.
4. No `"level":"error"` in the six services for five minutes.
5. `curl -s -o /dev/null -w "%{http_code}" "https://trezutil.com/api/v1/food/nearby?lat=-4.31&lng=15.3"` is 200 (an empty list is expected).
6. The order service does not log "the delivery engine is off".

## 4. Set up before the first order (owner)
1. **Delivery zones** in `/admin/delivery`, in the restaurants' currency (or `bash scripts/ops/seed-delivery-zones.sh USD "Gombe=5" ...` with your own fees). Without zones only pickup works.
2. **A way to pay**: an online payment provider must be active (SasPay or Stripe). Without one an order can be placed but never paid, and expires after 30 minutes.
3. A test restaurant: sign up the business at `/supplier`, then `/business/restaurant` (card with location, hours, 3 dishes with photos), "send for review", approve in `/admin/restaurants`.
4. The restaurant's phone number (its point of sale) is where WhatsApp alerts go: use a real one.

## 5. First real test, on two phones (small amounts)
| # | Do | Expect |
|---|---|---|
| 1 | Customer opens `/food`, "find near me" | The test restaurant, distance, "open" |
| 2 | Add a dish with a choice, pickup, pay | Order page: "sent to the restaurant"; the restaurant's phone is alerted |
| 3 | Restaurant accepts in the console (20 min), then "ready" | Customer sees each step; the pickup code appears; entering it closes the order |
| 4 | New order, restaurant refuses with a reason | Customer reads the reason; **check the refund arrives at the payment provider** |
| 5 | New order, nobody answers | Expires after 5 minutes, refunded |
| 6 | Customer on WhatsApp: "j'ai faim", share position | Restaurants, menu **with photos**, choices, total, payment link |
| 7 | Restaurant on WhatsApp: "accepter REF 20" then "prête REF" | Same as the console |
| 8 | Delivery order (once zones exist) | Courier board, handover code, order completed |
| 9 | Send a photo alone on WhatsApp | The question "publier ou rechercher ?"; answer 1 then 2 on two photos |

## Rollback
`bash scripts/ops/rollback.sh` restores the previous images. The new tables stay (unused by the old version); the append-only triggers of 000056 also stay and do not affect the old version, which never rewrote those ledgers. To stop food orders without a rollback: pause or suspend the restaurants (`/admin/restaurants`).

## Known limits at release
- WhatsApp payment is a link to the website, not inside the chat.
- Alerts to a restaurant that has not written to Trezutil in 24 hours go through the delivery template (`DELIVERY_WHATSAPP_TEMPLATE`), classed "marketing" by Meta. A dedicated "new order" template is advised.
- Not built: ratings, reorder, pickup code for the courier, admin view of stuck orders and failed refunds (watch the logs for `food_refund_failed`).
- Photo search asks for words: no vision model is connected.
- The `/food` page has no link in the site menu yet.
- Never tried on a real browser or phone before this release; the photo download from Kapso has never been exercised for real.
