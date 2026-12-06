# Trezutil — AI, WhatsApp and webhook security (batch 6)

Read in code, with tests for each change. The model was not attacked live: the Anthropic account has no credit, so the live assistant runs on rules and fallbacks, and prompt-level behaviour of a real model is **not** proven here.

## What protects the assistant (verified by reading)
| Risk | Control | Where |
|---|---|---|
| Unauthorized tool use / excessive agency | The model can only *propose* one of 11 **read-only** intents (search, listing, compare, suggest, availability, order, reservation, fulfilment, delivery, stock, payment status). Creating or cancelling an order, a reservation or a payment is not in the model's vocabulary; those go through explicit user confirmation flows. | `domain.AIAcceptedActions`, `AIActionRequiresConfirmation`, `orchestrator.parseIntent` |
| Model forging identity or consent | Parameters naming a user, organisation, role or "confirmed" are refused, in any spelling and at any depth (this batch). Identity always comes from the verified session. | `AIIntent.HasUntrustedFields` |
| Authorization left to the model | Every action re-checks ownership server-side (orders, reservations, payments: see `identity_security_test.go`, E2E groups SEC, H5). | use cases |
| Prompt injection from the user or from seller content | The reply writer and the classifier prompts declare the customer text, memory and FACTS as data and tell the model to ignore instructions inside them; the model's output is a JSON intent checked against the allowlist, or text shown to the person, never a command. | `reply_writer.go`, `prompt.go` |
| Data exfiltration | The model has no tool that reads other people's data or sends data out; replies go only to the person in the conversation. Conversations are looked up by the authenticated user. | conversation history tests |
| Resource exhaustion | Web: 4000 characters, per-account and per-address message limits. WhatsApp: per-sender limit (existing), and now 4000 characters (this batch). Edge limits apply to every API call. | `message_limits.go`, `adapter.go` |

## WhatsApp webhook
- Signature: HMAC-SHA256 of the body with the Meta or Kapso secret, constant-time compare; an unset secret never verifies; missing signature refused (401).
- Duplicates: unique `(account, provider_message_id)` in `whatsapp_inbox`; handled messages kept 30 days.
- **Replay beyond 30 days: closed** (SEC-017, 14-day age limit).
- Body size: capped at 1 MiB by the gateway before it reaches the handler.
- Webhook paths are never rate limited at the edge (a refusal would make the provider drop or retry messages).
- **Media download: SSRF guard in production** (SEC-018).

## Payment webhooks (batch 4)
Signature with timestamp tolerance, claim-once events, amount and currency compared (SEC-015).

## Not done / residual
1. No live adversarial test against a real model (no provider credit): run a prompt-injection suite once the account is funded (`live-ai-validation` harness exists).
2. The signature scheme has no timestamp: freshness rests on the message's own timestamp (14 days) and its id.
3. Seller-written listing text is shown to buyers and fed to the reply writer as facts; it is declared as data, but a determined injection can still sway wording (not actions). A length cap and markup stripping on listing text is proposed.
4. `ResolveTenant` trusts the WABA id of a *signed* payload; with a single WhatsApp number today, nothing to confuse.
5. Kapso's media URL shape is unverified; the first real photo test may need the guard or the fetch adjusted.
