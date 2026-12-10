# Seller order alerts on WhatsApp

Every paid order that is not a meal (meals: [FOOD_ORDERING.md](FOOD_ORDERING.md)).

## Journey

| Seller writes or taps | Effect | Buyer is told |
|---|---|---|
| (alert) buttons `accepter`, `rupture`, `détails` | — | — |
| `accepter REF`, then `Aujourd’hui` / `Demain` / `Dans 2-3 jours` | order confirmed (stock consumed) and processing; parcel preparing | accepted, then when; collection code if no delivery |
| `prête REF` | order ready; for a delivery a courier is asked | collect, with the code (no delivery) |
| `remise REF 1234` | order fulfilled (no delivery); amount appears on the payout statement | — |
| `rupture REF` then a reason, or `refuser REF motif` | refused, parcel cancelled, refund queued (payment-service) | reason and full refund |
| `détails REF`, `commandes reçues` | read only | — |

`REF` is the first six characters of the order id.

## Rules

- Alerts go to the store's number and the owners' numbers. A member who may manage the business answers as themself. The shop's own number may answer that shop's orders too: its answers are carried out as a managing member (owner first); a business without one cannot be answered.
- Only orders paid in the last 24 hours are picked up, so a first start does not announce old ones.
- An unanswered order is recalled once (`SELLER_ORDER_REMINDER_MINUTES`, 120). **Silence refunds nothing.**
- Refusal is only possible before acceptance.
- Steps taken in the web console or by a courier are followed (`Reconcile`); they never move backwards.
- Outside WhatsApp's 24-hour window a message goes as `DELIVERY_WHATSAPP_TEMPLATE`, without buttons. Without a template it is lost after a few tries.

## Parts

Table `seller_orders` (migration 000061); `internal/application/sellerorders`; chat `internal/application/conversation/seller_order_chat.go`; sending `internal/application/whatsapp/seller_watch.go`. The sweep runs every 15 s in conversation-service and needs `HANDOVER_CODE_SECRET`.
