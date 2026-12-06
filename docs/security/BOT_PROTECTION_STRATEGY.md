# Trezutil — Bot and abuse protection (batch 3)

Principle: **nobody sees a defence on a normal visit.** Layers get stricter only as behaviour looks automated, and no layer blocks everyone behind one address.

## Layers, outside in
| Layer | State | Notes |
|---|---|---|
| Cloudflare (WAF, Bot Fight, rate rules) | **Planned, batch 5** | Needs the DNS change and the owner's account. Webhook paths (`/api/v1/webhooks/*`) must be exempted before any rule is switched on. |
| Edge rate limits (gateway) | **Done (batch 1)** | Per address and minute: AUTH 40, UPLOAD 30, WRITE 90, PUBLIC 240, OTHER 600; configurable; webhooks never limited. The address is the one our own proxy appended, never a client header. |
| Sign-in challenge (Turnstile) | **Built, off until keys are set** | Code requests: the first 3 per address per 10 minutes are free; the 4th gets `428 CHALLENGE_REQUIRED` with the public site key; the site shows the widget, then repeats the request by itself. A refused token is `403`. If Cloudflare cannot be reached the request is let through and logged (an outage must not lock people out; the other limits still apply). |
| Honeypot | **Done** | The code-request form has a field people never see (off-screen, not in tab order, autofill-proof name). A filled field gets a fake success and nothing is sent; a `security.honeypot` event is logged. |
| Per phone / per address on sign-in | Existing | 5 codes per phone per hour, 20 per address per 10 minutes, lockout after 5 wrong codes, staff lockout. |
| Pagination limits | **Done** | Search page 100 max, suggestions 20, lists 100, offset <= 10000. |
| Public data minimisation | Existing | Anonymous seller/store views are redacted (no phone, no e-mail); listing photos are public by design. |

## Anti-scraping
What a scraper can reach without signing in: search, offers, categories, photos, public seller pages. Controls: the PUBLIC edge class (240/min/address), page-size and depth caps, redaction of contact data, request ids and per-request logs. **Not done**: per-session scoring, user-agent or header heuristics (cheap to fake and prone to blocking real phones), honeytoken listings. Those are better done at Cloudflare (batch 5) where traffic from known bad networks is visible.

## To enable the challenge
1. Cloudflare dashboard → Turnstile → add a widget for `trezutil.com` (managed mode).
2. Put `TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET_KEY` in `app.env` (the secret never goes in git) and redeploy the identity service.
3. Check: five code requests from one address in 10 minutes → the widget appears on the sign-in page.
The CSP already allows `challenges.cloudflare.com` (script and frame).

## Residual risks
- Distributed abuse from many addresses stays under every per-address limit; only the per-phone limit and Cloudflare reduce it.
- In-memory counters are per process (one instance today).
- A person whose autofill fills the honeypot would get a silent "success" and no code; the field name is chosen to avoid this, and the event is logged so it would show up.
- Turnstile fails open on a provider outage by design.
