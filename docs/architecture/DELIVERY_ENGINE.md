# Delivery engine

Status: 2026-12-06, design agreed with the product owner. Decisions: **sellers and Trezutil couriers both deliver**, fees by **zone**, **proof by handover code**, **online payment only** (no cash on delivery in v1).

This replaces the GPS/food/ride design of `DISPATCH_FOOD_AND_RIDES.md` for goods delivery: Kinshasa addresses are landmarks, not coordinates, so the engine works with zones and a written address. The dispatch core of migration 000022 stays untouched (rides and food can still use it later).

## Principles
- Easy: the buyer picks a zone, writes a landmark and a phone number; the seller presses one button per step; a courier sees a board and taps "Take it".
- Trusted: the buyer holds a 4-digit code and tells it to whoever hands over the goods. No code, no "delivered". Five wrong codes lock it.
- Safe with money: the delivery fee is **a line of the order** (`delivery:<zone>`), so the order total, the payment and any refund already cover it. Nothing about payments changes.

## Model (migration 000053)
| Table | Purpose |
|---|---|
| `delivery_zones` | A zone with a fee. `organization_id` NULL = platform zone (admin-managed); a seller who defines its own zones uses only those. |
| `delivery_settings` | Per seller organization: offers delivery, delivers itself, accepts Trezutil couriers. |
| `deliveries` | One per order: zone, fee, address, receiver, status, who carries (seller or courier), handover attempts, failure reason. |
| `delivery_events` | Timeline shown to the buyer, the seller and the courier. |
| `couriers` | A person (user) who delivers: vehicle, zones served, online/offline, approved by an admin. |

## Lifecycle
`PLACED -> PREPARING -> READY -> IN_TRANSIT -> DELIVERED`, plus `SEEKING_COURIER -> ASSIGNED` between READY and IN_TRANSIT when a courier is used, and `FAILED` (retry goes back to READY) / `CANCELLED`.

- Created with the order, but the seller only sees it once the order is paid.
- READY: the seller chooses "I deliver" (-> IN_TRANSIT, with the carrier's name and phone) or "Ask a courier" (-> SEEKING_COURIER).
- SEEKING_COURIER: every approved, online courier serving that zone sees it. **First to accept wins** (one conditional UPDATE), limited to 3 open deliveries per courier. A courier can release it before pick-up; it returns to the board.
- IN_TRANSIT -> DELIVERED needs the buyer's code. The order is then fulfilled.
- Courier earnings = fee minus the platform commission (`DELIVERY_COMMISSION_BPS`, default 1000 = 10 %), frozen at assignment. Payout itself belongs to the finance module (not in v1).

## Handover code
`HMAC-SHA256(HANDOVER_CODE_SECRET, delivery_id)` reduced to four digits. Never stored, so a database leak does not reveal codes. Only the buyer can read it. Attempts are counted atomically in SQL.

## Rights
- Buyer: place with the order, read own delivery and code, cancel until READY.
- Seller members (owner, admin, manager, sales): see their organization's deliveries, advance them, choose the carrier.
- Courier: manage own profile and availability, read the board of their zones, accept, release, pick up, confirm with the code. Never reads the buyer's code.
- Admin: zones, courier approval, resolve locked deliveries.

## Not in v1
Cash on delivery, live GPS tracking, route/distance pricing, batching, courier payouts, ratings, disputes (A4 of the trust roadmap).
