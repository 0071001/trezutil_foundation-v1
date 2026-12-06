# Trezutil — Authentication and session security (batch 2)

## What exists, as read in the code
- **Phone code**: 6 digits, 5 minutes, HMAC-stored (never the code), 5 attempts, per-phone limit (5 per hour), per-address limit, lockout. Codes are not logged.
- **Google**: ID token verified, nonce usable once (`auth_used_nonces`).
- **Staff**: e-mail + password (hashed), lockout after 5 failures for 15 minutes, own per-address limiter.
- **Access token**: HS256 JWT, 15 minutes, issuer/audience/type checked, `alg` pinned. Roles are re-read from the database on privileged routes, so a revoked role stops at once.
- **Refresh token**: 30 days.

## What changed (SEC-003)
Refresh tokens are now **recorded on the server** (`auth_sessions`, migration 000055; only the token's id is stored, never the token).

| Event | Result |
|---|---|
| Sign-in (code, Google, staff) | A session family starts; its first refresh token is recorded. A failure to record it fails the sign-in (no token that the server could not recognise later). |
| Refresh | The presented token is **spent**; a new one in the same family is issued. |
| Same token presented twice within 10 s | The second is refused (401), nothing is revoked: two tabs or an app and a tab racing. The site's client treats this as "another tab renewed it" and keeps the session. |
| A spent token presented after 10 s | **Theft suspected**: the whole family is revoked and a `security.refresh_token_reuse` event is logged. |
| `POST /auth/logout` `{refresh_token}` | Ends that sign-in. Always answers 204 (it reveals nothing). The site calls it when signing out. |
| `POST /auth/logout-all` (signed in) | Ends every sign-in of the user on every device. |
| Suspended user | Refresh refused (as before). |

**Old tokens at release**: tokens issued before the migration have no record. With `AUTH_ALLOW_LEGACY_REFRESH=true` (default) each is adopted once on its first refresh and then follows the new rules, so nobody is signed out by the deployment. Set it to `false` 30 days after the release (one refresh-token lifetime); from then, an unknown token is refused.

**Residual risks**
- An access token already issued stays valid for up to 15 minutes after sign-out (stateless by design; shorten `JWT_ACCESS_TTL` if that is too long).
- Tokens live in the browser's `localStorage`: a cross-site-scripting flaw would expose them. A strict CSP is the compensating control and is still in report-only mode (SEC-008). Moving to HttpOnly cookies needs CSRF protection and a change of the native apps: proposed for a later batch, not done here.
- Per-process, in-memory limiters on sign-in (single instance today).
- Detection of unusual sign-ins (new country/device) is not built.

## Tests
`internal/application/identity/sessions_test.go` (rotation, reuse, race grace, logout, logout-all isolation between users, legacy window open/closed, suspended user); `infrastructure/postgres/integration/auth_sessions_test.go` (8 concurrent spends of one token: exactly one wins; theft revokes the family; expiry; sign-out everywhere); `web/frontend/src/api/api.test.ts` (another tab renewed first; sign-out calls the server).

## Access-control probe
`scripts/security/route_matrix.py <staging url>` calls every route registered in the services with no token and with a bogus token and fails on any route that answers other than a refusal and is not in `scripts/security/public_routes.txt`. Run on the staging stack (the image of the production version): 207 routes, 5 intentionally public (refresh, hotel availability, public seller and store pages, site content), and 9 payment/organisation routes that answered 400 instead of 401 to an anonymous caller. Those 9 are now refused with 401 first (SEC-010); that change is covered by unit tests, and the probe must be re-run on a staging stack built from this branch before release. The probe never touches production (it refuses a `trezutil.com` address) and skips the routes that send messages or lock accounts.
