# Deploying the delivery engine, WhatsApp publishing, the native apps' API access and supplier WhatsApp negotiation

Prepared 2026-12-06 on branch `audit/production-readiness` (merge commit of `mobile/native-app`). **Nothing here has been
run on the server.** Production today runs 10b03b3.

## What this release contains
| Feature | Needs | Off until |
|---|---|---|
| Delivery engine (zones, couriers, seller steps, handover code, live map page `/suivi/…`, `/courier`, `/admin/delivery`, `/business/deliveries`) | migration 000053, `HANDOVER_CODE_SECRET` | the secret is set (order-service and conversation-service log "delivery engine is off" without it) |
| Delivery chosen before paying, on WhatsApp and on the order page | at least one platform zone, or seller zones | a zone exists |
| Delivery notices and the courier/buyer WhatsApp commands | the secret; a Kapso template for people who have not written for 24 h | `DELIVERY_WHATSAPP_TEMPLATE` set (without it, only people who wrote in the last 24 h are notified) |
| Publishing an offer from WhatsApp (photo + a few lines) | migration 000054 | always on once deployed; only sellers with a business, a shop and a seller profile can use it |
| Seller photo upload on the site | migration 000054, `PUBLIC_WEB_URL` (already set) | always on |
| Suppliers answer price requests on WhatsApp | `NEGOTIATION_WHATSAPP_PROVIDER=kapso` and a template | the template is set |
| Native apps (CORS) | `CORS_ALLOWED_ORIGINS` — **already applied on 2026-12-06** | — |

Both migrations are additive (new tables, one new nullable column set on new tables); a rollback of the images leaves
them in place harmlessly. `HANDOVER_CODE_SECRET` must never change once deliveries exist: it derives the codes.

## Before the day
1. **Push the branch** (needs your approval): `git push origin audit/production-readiness`. CI is locked by billing; the
   checks were run locally on the merged tree (Go unit and integration, web typecheck and tests).
2. **Create the Kapso templates** (utility, French; they need Meta approval, usually minutes to hours). Use
   `template_create.py` from the working notes, or the Kapso dashboard:
   - `trezutil_livraison` — "Trezutil : un message sur vos livraisons. {{1}} Répondez ici pour continuer sur WhatsApp."
   - `trezutil_demande_prix` — "Trezutil : mise à jour concernant votre demande de prix. {{1}} Pour répondre ici, écrivez « mes demandes ». Merci."
   Each has exactly one variable (the sentence), as the code sends it.
3. **Decide the delivery fees per zone** (the owner's decision; nothing is invented). The currency of a fee must match the
   currency of the goods: a USD zone cannot serve CDF offers.

## Deployment (on the VPS, as `trezutil-deploy`)
```
cd ~/trezutil && git pull --ff-only          # on audit/production-readiness
bash scripts/ops/deploy.sh                    # checks, backup, build, migrate (000053, 000054), health
bash scripts/ops/enable-delivery.sh           # creates HANDOVER_CODE_SECRET once, recreates order- and conversation-service
bash scripts/ops/seed-delivery-zones.sh USD "Gombe=5" "Limete=7" "Ngaliema=6.5"   # your fees; or use /admin/delivery
```
Then, once the templates are approved, add to `deployments/docker/app.env` (a copy first) and recreate
`conversation-service`:
```
DELIVERY_WHATSAPP_TEMPLATE=trezutil_livraison
DELIVERY_WHATSAPP_TEMPLATE_LANG=fr
NEGOTIATION_WHATSAPP_PROVIDER=kapso
NEGOTIATION_WHATSAPP_TEMPLATE=trezutil_demande_prix
NEGOTIATION_WHATSAPP_TEMPLATE_LANG=fr
```

## Checks after deployment
1. `readyz` 200; no `level":"error"` in the six services for five minutes; `migrations` shows 000053 and 000054.
2. As an admin: `/admin/delivery` lists the zones; approve one test courier.
3. Buyer on WhatsApp: order a listing of a seller that delivers → "livraison" → zone → address → "oui" → the total includes
   the fee → pay.
4. Seller: `/business/deliveries` shows the delivery once paid; "Commencer la préparation", "Marquer prête", "Demander un livreur".
5. Courier on WhatsApp: "en ligne", "livraisons", "prendre xxxx", "en route"; the buyer receives the notice with the code
   and the `/suivi/…` link; both share a position on that page and see each other; "livré <code>" closes the delivery and the order.
6. Seller on WhatsApp: send a photo with "Ciment 50 kg, 12 $, stock 40" → summary → "oui, publier" → the offer appears
   in `/business/catalogue` with its photo. **First real test of the photo download from Kapso**: if the bot answers
   "Je n'ai pas pu lire votre photo", read `docker logs trezutil-conversation-service-1 | grep "photo not downloaded"`
   (the media URL or authentication differs from Meta's; adjust `Sender.FetchMedia`).
7. Supplier on WhatsApp: "mes demandes" → answer a price request.

## Rollback
`bash scripts/ops/rollback.sh` restores the previous images. To switch the delivery engine off without a rollback, remove
`HANDOVER_CODE_SECRET` from `app.env` and recreate the two services: orders stop offering delivery, existing deliveries stay in the database.

## Known limits at release
- AI is not involved in publishing (rule-based reading); the Anthropic account is still out of credit.
- WhatsApp cannot stream a live location: the live map is the web page opened from the link.
- Cash on delivery, courier payouts and ratings are not built (courier earnings are computed and recorded per delivery only).
