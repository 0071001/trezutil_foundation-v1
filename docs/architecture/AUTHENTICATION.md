# Authentication and conversation continuity

Reference for how people sign in to Trezutil and how a conversation follows them. The audit that led to the current
design is in `docs/audit/AUTHENTICATION_AND_CONVERSATION_CONTINUITY_REPORT.md`.

## One identity, one session

| Way in | Proof | Result |
|---|---|---|
| Phone code (web) | 6-digit code received on WhatsApp | `identity.Service` session (access + refresh JWT) |
| Google (web) | Google ID token + server nonce | the same session |
| Staff (Control Center) | email + password | the same session, staff roles only |
| WhatsApp conversation | webhook signed by Meta or Kapso, sender number reported by the provider | **no web session, no token**: the message acts as the account of that number inside that WhatsApp conversation |

All accounts live in `users`. A phone number is unique (`uq_users_phone`); a Google account is linked through
`external_identities` (provider + subject, never the email). Accounts are never linked or merged automatically on an
email address or an unverified number.

Access tokens live 15 minutes (`JWT_ACCESS_TTL`), refresh tokens 30 days (`JWT_REFRESH_TTL`). The web app keeps both in
`localStorage` and renews on a 401, including for `/auth/users/me`. A session is dropped only when the server refuses
to renew it, not when it cannot be reached. Refresh tokens are stateless: there is no server-side revocation.

## Routes (identity-service, under `/api/v1/auth`)

| Route | Who | Purpose |
|---|---|---|
| `GET /providers` | public | which ways in are offered; Google's public client id |
| `POST /request-otp` `{phone}` | public | sends a sign-in code; answers `{request_id, expires_at, phone}` (E.164 as understood) |
| `POST /verify-otp` `{request_id, code}` | public | session |
| `POST /otp-status` `{request_id}` | holder of the id | `accepted`, `sent`, `delivered`, `read`, `failed` or `unknown` |
| `POST /google/nonce` | public | nonce, valid 10 minutes, accepted once |
| `POST /google` `{credential, nonce}` | public | session |
| `POST /refresh` `{refresh_token}` | holder | new session |
| `GET`, `PATCH /users/me` | signed in | profile |
| `GET /identities`, `POST /google/link`, `DELETE /identities/google` | signed in | Google link |
| `POST /phone/request-otp` `{phone}`, `POST /phone/verify` `{request_id, code}` | signed in, account without a number, not staff | adds a WhatsApp number to the account |

## Phone numbers

`domain.ParsePhone` (libphonenumber, default country `CD`) reads what a person types: `+243…`, `00243…`, `243…`,
`0…`, nine local digits, a trunk zero left after `+243`, separators, and other countries with `+` or `00`. A Congolese
number must have nine national digits starting with 8 or 9. The number reported by WhatsApp goes through
`domain.NormalizePhone`, which keeps it as written. The web app sends the number as typed.

## One-time codes

- Generated with `crypto/rand`; only an HMAC-SHA256 keyed by `OTP_CODE_SECRET` is stored (`auth_otp_challenges`).
- Valid 5 minutes, 5 attempts, single use (atomic). Attempts are counted before the comparison.
- `OTP_MAX_PER_PHONE_HOUR` (default 5) per number, `OTP_MAX_PER_IP_10MIN` (default 20) per address. A failed send
  counts too.
- A code has a purpose: sign-in, or adding the number to one account. One is never accepted for the other.
- When the provider refuses or does not answer, the code is invalidated, the failure is recorded
  (`delivery_status = failed`, `delivery_error` = Meta code, `timeout` or `unreachable`) and the person gets a 503.

### Accepted is not delivered

`accepted` means WhatsApp answered with a message id. `sent`, `delivered`, `read` and `failed` come only from the
status webhooks received by conversation-service (`POST /api/v1/webhooks/whatsapp`, signature checked), matched on the
message id. Those webhooks must be configured on the Meta app of the number that sends the codes.

Log events: `otp_delivery` (identity-service: `accepted` or `failed` with `error_code`; conversation-service: later
statuses), `whatsapp_delivery_failed` (any message WhatsApp could not deliver). Codes are never logged outside
`APP_ENV=development` without WhatsApp credentials.

## Google

The browser uses Google Identity Services (official button, popup flow with a JavaScript callback). There is no
redirect URI, no authorization code, no client secret and no `state` parameter in this flow. Protection:

- the ID token is verified server-side (RS256 with Google's published keys, issuer, audience = our client id, expiry);
- the nonce is issued and signed by the server, must be the token's, expires after 10 minutes and works once
  (`auth_used_nonces`);
- the session comes back in the JSON answer, not in a cookie, so another site cannot plant one.

The button is drawn once and drawn again only after a refused attempt, before the nonce expires, or on a theme or width
change (`web/frontend/src/auth/useGoogleButton.ts`). The frame carries `color-scheme: light`.

The Content-Security-Policy of the gateway already lists the Google Identity Services origins.

## After sign-in: where the person goes

`/login?returnTo=<path>`. `safeReturnTo` reads the value as the browser would and accepts only a path of this site
(never `//host`, backslashes, control characters, or the sign-in screen). Without `returnTo`: the main conversation
screen. A phone code request survives a reload of the page (request id and number in `sessionStorage`).

## Conversation continuity

1. A visitor's conversation is stored on the server with no owner; the browser holds its channel identity
   (`sender_external_id`, random), which is the only proof that it is theirs.
2. When an action needs an account, the answer carries `requires_authentication`, the action is kept in the
   conversation context (`blocked_action`) and the thread offers to sign in and come back.
3. After sign-in the web app moves the conversations of this visit (and the thread signed in from) to the account on
   the device, then calls `POST /api/v1/conversations/claim` `{sender_external_id, conversation_id?}` for each.
4. conversation-service attaches it atomically (`customer_id IS NULL` only), moves the open question to the account and
   puts the interrupted request back: a confirmation to approve, or the missing detail asked. Signing in runs nothing.
   A request older than 30 minutes, or left behind by another request, is not brought back.
5. Repeating the call returns the same open confirmation and adds nothing. 404: unknown; 403: someone else's.

A conversation id alone attaches nothing. Older visitors' conversations on a shared device are not handed to whoever
signs in.

The web API refuses the `whatsapp` channel: there the channel identity is a phone number, reserved to the signed
webhook.

## Configuration

| Variable | Service | Notes |
|---|---|---|
| `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE`, `JWT_ACCESS_TTL`, `JWT_REFRESH_TTL` | all | sessions |
| `OTP_CODE_SECRET` | identity | required outside development, differs from `JWT_SECRET` |
| `OTP_MAX_PER_PHONE_HOUR`, `OTP_MAX_PER_IP_10MIN` | identity | limits |
| `GOOGLE_CLIENT_ID` | identity | empty: Google sign-in is off |
| `GOOGLE_SIGN_IN_MAX_PER_IP_10MIN` | identity | default 30 |
| `WHATSAPP_API_BASE_URL`, `WHATSAPP_PHONE_NUMBER_ID`, `WHATSAPP_ACCESS_TOKEN` | identity | the number that sends codes (Meta Cloud API, bearer token; `KAPSO_*` is not used for codes) |
| `WHATSAPP_OTP_TEMPLATE`, `WHATSAPP_OTP_TEMPLATE_LANG` | identity | authentication template name and its exact language code (default `en`) |
| `OTP_WHATSAPP_PROVIDER` | identity | empty: codes leave through `WHATSAPP_*`; `kapso`: from the Kapso number (`KAPSO_API_KEY`, `KAPSO_PHONE_NUMBER_ID`), whose account must hold the template |
| `WHATSAPP_APP_SECRET` | conversation | verifies the status webhooks of that Meta app |
| `TRUSTED_PROXY_HOPS` | all | `1` behind the host's nginx, or every person shares one address in the limits |

### Google Cloud Console

APIs & Services → Credentials → OAuth client ID, type **Web application**. Authorized JavaScript origins:
`https://trezutil.com` (and any other origin that serves the sign-in page, e.g. staging; for local tests
`http://localhost` and `http://localhost:<port>`). No redirect URI is needed. Publish the OAuth consent screen
("In production"): in "Testing" only listed test users can sign in.

### Meta (WhatsApp) for sign-in codes

1. A WhatsApp Business Account whose business is verified, with the sending number registered on the Cloud API.
2. A message template of category **Authentication** with a copy-code (or one-tap) button, approved, in the language
   given by `WHATSAPP_OTP_TEMPLATE_LANG`. The service sends the code as the body parameter and as the button
   parameter. A utility or marketing template does not accept this message.
3. A permanent system-user token with `whatsapp_business_messaging` (and `whatsapp_business_management` to check
   templates).
4. A payment method on the account (authentication messages are billed) and a messaging limit that allows them.
5. Webhooks: callback `https://trezutil.com/api/v1/webhooks/whatsapp`, verify token `WHATSAPP_VERIFY_TOKEN`, field
   `messages` subscribed, app subscribed to the WhatsApp Business Account. Statuses arrive on this field.

Without an approved authentication template, WhatsApp does not deliver a code to someone who has not written to the
number in the last 24 hours. Do not work around this with another template category.

### Read-only checks (run by the owner)

```bash
# The values in use, secrets not printed
grep -E '^(WHATSAPP_API_BASE_URL|WHATSAPP_PHONE_NUMBER_ID|WHATSAPP_OTP_TEMPLATE|WHATSAPP_OTP_TEMPLATE_LANG|GOOGLE_CLIENT_ID|TRUSTED_PROXY_HOPS)=' deployments/docker/app.env
# Why codes fail (Meta's error body is in the line)
docker logs --since 72h trezutil-identity-service-1 2>&1 | grep -E 'OTP delivery failed|otp_delivery'
# The sending number and the templates (TOKEN and WABA_ID from Meta Business settings; nothing is sent)
curl -s -H "Authorization: Bearer $TOKEN" "https://graph.facebook.com/v20.0/$PHONE_NUMBER_ID?fields=display_phone_number,verified_name,quality_rating,code_verification_status,platform_type"
curl -s -H "Authorization: Bearer $TOKEN" "https://graph.facebook.com/v20.0/$WABA_ID/message_templates?fields=name,language,status,category,components"
curl -s -H "Authorization: Bearer $TOKEN" "https://graph.facebook.com/v20.0/$WABA_ID/subscribed_apps"
curl -s https://trezutil.com/api/v1/auth/providers
```

```sql
-- Numbers stored in a form the new reading would no longer produce (look before deciding anything).
SELECT id, phone, created_at FROM users
WHERE phone LIKE '+2430%' OR phone LIKE '+243243%' OR phone LIKE '+00%' OR (phone LIKE '+243%' AND length(phone) <> 13);
-- Once deployed: what became of recent codes.
SELECT delivery_status, delivery_error, count(*) FROM auth_otp_challenges
WHERE created_at > now() - interval '7 days' GROUP BY 1, 2 ORDER BY 3 DESC;
```

## Tests

```bash
go test ./internal/... ./packages/...
TREZUTIL_TEST_PG_DB=trezutil_test_mine go test ./infrastructure/postgres/integration/   # drops and recreates that database
cd web/frontend && pnpm run typecheck && npx vitest run && pnpm run build
```

## API contract

The routes above are described in `api/openapi/openapi.yaml`, which a test compares with the registered routes.
