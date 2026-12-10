# Food ordering and delivery

Branch `feature/food-ordering` (from `security/fortress`). Decisions of the product owner, 2026-12-09:
**extend the deployed delivery engine** (not the old dispatch core), **online payment only** (card or mobile money, paid before the restaurant prepares), **open restaurant sign-up with administrator validation**.

A restaurant is a **Store** with a restaurant profile; a dish is a **Listing** (`food`, vertical RESTAURANT) with options; a food order is an ordinary **Order** (several lines, delivery fee as the `delivery:<zone>` line) paid through Payment Core; the delivery is the existing **delivery** (zones, couriers, handover code, live map). Nothing about payments, the ledger or sessions is duplicated.

## Journeys (all must work end to end; each has an owner and a test)

### Customer
| # | Journey | Notes |
|---|---|---|
| C1 | Find a restaurant: list by open now, cuisine, zone, rating; search a dish | Closed restaurants shown with their next opening, not hidden |
| C2 | Read a menu: sections, dishes, photos, allergens, sold-out dishes greyed | Prices from the server |
| C3 | Build a cart with options (size, extras, remove), quantity, a note per dish | One restaurant per cart; switching asks to empty it |
| C4 | Checkout: address + landmark + phone, zone and delivery fee, order total, minimum order, estimated time | Quote endpoint: nothing is created until the customer confirms |
| C5 | Pay online (mobile money / card) | Existing payment flow; unpaid orders expire |
| C6 | Wait for the restaurant: "awaiting acceptance" with a countdown; accepted with a preparation time, or rejected with the reason and an automatic refund | Auto-reject after the acceptance window, with refund |
| C7 | Track: preparing, ready, courier assigned, on the way, live map, handover code | Reuses `/suivi/<token>` and the WhatsApp notices |
| C8 | Cancel: free before acceptance (refund); after acceptance only through the restaurant/support | |
| C9 | Receive: give the code, order completed | |
| C10 | Rate the restaurant (and the delivery) once delivered; see past orders; **reorder** in one tap | |
| C11 | Self-pickup instead of delivery (no fee, "ready for pickup" notice) | Pickup code |
| C12 | The same on **WhatsApp**: "j'ai faim" → restaurants → menu → cart → address → confirm → pay link → notices | |

### Restaurant
| # | Journey | Notes |
|---|---|---|
| R1 | Sign up as a restaurant, fill profile, hours, delivery zones; submit for validation | Admin approves (A1) |
| R2 | Manage the menu: sections, dishes, photos, prices, option groups, allergens; **sold-out toggle in one tap** | Also by WhatsApp photo (existing publishing) |
| R3 | Open/closed: weekly hours, exceptional closures, **pause orders** (busy mode) | Closed restaurants cannot receive orders |
| R4 | Receive orders: sound/badge on the console, WhatsApp notice | Notice loop already exists |
| R5 | Accept with a preparation time (or reject with a reason, which refunds) | Timer; auto-reject if no answer |
| R6 | Preparing → ready; the courier is requested (or the restaurant delivers itself) | Existing READY step |
| R7 | Hand over to the courier with the pickup code | Prevents the wrong courier taking the bag |
| R8 | See today's orders, history, takings, ratings | |

### Courier
Existing: go online, board of requests per zone, take, pick up, deliver with the code. Added: the request shows the restaurant, the preparation ETA and the pickup code to ask for; the courier cannot mark "picked up" without the pickup code.

### Administrator
| # | Journey |
|---|---|
| A1 | Validate or refuse a restaurant (with reason); suspend/reactivate |
| A2 | See all food orders, stuck ones (not accepted, no courier), and refund history |
| A3 | Moderate reviews |

## Food order lifecycle (on top of the order and the delivery)
`paid` → **awaiting_acceptance** → `accepted(prep_minutes)` | `rejected(reason)` | `expired` (no answer) → `preparing` → `ready` → (delivery engine: seeking courier → assigned → in transit) → `delivered` (code) → order `completed`.
Rejected or expired → the order is cancelled and **refunded in full** (payment captured, so a real refund through Payment Core; if the refund cannot be sent now it stays queued and retried: the existing pending-refund mechanism).
Pickup orders skip the delivery: `ready` → `picked_up` (pickup code).

## Data (migration 000057 and following)
- `restaurants` (one per store): cuisine tags, prep minutes default, minimum order, accepting flag (busy mode), pickup allowed, approval status, rating cache.
- `restaurant_hours`, `restaurant_closures`: weekly opening windows (a window may cross midnight) and closed days, in the restaurant's timezone (Africa/Kinshasa, UTC+1, no daylight saving).
- `menu_sections`, `menu_items` (the extra facts of a dish listing: section, available/sold-out, allergens, prep minutes), `menu_option_groups` (min/max choices), `menu_options` (price delta).
- `order_item_options`: the chosen options frozen on the order line, with their prices at the time. `order_items.note`.
- `food_orders` (one per order): acceptance state, prep minutes, accept deadline, rejection reason, pickup code, fulfilment mode, customer note.
- `food_reviews`.

## Rules that protect money and trust
- The price of a line is computed **on the server** from the dish and the chosen options; the client sends only ids. Unknown, unavailable or too many/few options are refused.
- A sold-out dish, a closed or paused restaurant, an order under the minimum, or an address outside the restaurant's zones is refused at quote time and again at creation.
- The acceptance window and the refund are enforced by a server-side sweeper, not by the restaurant's goodwill.
- The pickup and handover codes are HMACs of ids (never stored), attempts limited.
- Restaurant staff see only their restaurant's orders; customers only their own; couriers only their open board and own jobs (existing rules).
- Every acceptance, rejection, refund and sold-out change is written to the audit trail.

## Phases
1. **Core domain and storage** (opening hours, options pricing, lifecycle rules; migration; stores) — tests in memory and on PostgreSQL.
2. **API**: public restaurants and menus, quote, place order, restaurant console actions, acceptance sweeper with refund, reviews.
3. **Web**: customer screens, cart, checkout, tracking, reorder, reviews; restaurant console (orders board, menu, hours); admin validation.
4. **WhatsApp**: customer ordering journey, restaurant notices and commands.
5. **End-to-end journeys** on the staging stack, load of a lunch rush at small scale, deployment guide.

## Not in this module (stated, not forgotten)
Cash on delivery (decided), scheduled orders for later, group orders, promo codes and loyalty, courier batching, route-based fees (zone fees are used), courier payouts (finance module), disputes (trust roadmap A4).

## State on 2026-12-10 (branch `feature/food-ordering`, not deployed)
| Journeys | State |
|---|---|
| C1–C9, C11 (find, menu, cart with options, checkout, pay, wait, follow, cancel, receive, pickup) | Built: web and API; tests on PostgreSQL (`food_ordering_test.go`) |
| C10 rate and reorder | **Not built** |
| C12 WhatsApp | Built (`conversation/food_chat.go`); payment is a **link to the web page**, not a payment inside the chat |
| R1–R6, R8 (sign-up, menu, hours, orders board, accept/reject, ready) | Built: console and WhatsApp commands. R8 shows recent orders, no takings report |
| R7 pickup code given to the courier | **Not built** (the courier is not asked for a code at the restaurant) |
| A1 validation | Built (`/admin/restaurants`) |
| A2 stuck orders and refunds, A3 review moderation | **Not built**; a refund that fails 20 times is logged (`food_refund_failed`) |

Refunds of refused, unanswered or cancelled orders are sent by the payment service (`FOOD_REFUND_SECONDS`, default 30). The acceptance window is `FOOD_ACCEPT_MINUTES` (default 5). Orders unpaid for 30 minutes are cancelled. Delivery needs zones in the restaurant's currency (none exist in production today) and `HANDOVER_CODE_SECRET`.
