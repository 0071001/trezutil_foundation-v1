# Registering on WhatsApp

The channel proves the number, and an account already exists for it from the first message. Registering adds what is missing.

| Person writes | Asked | Result |
|---|---|---|
| `inscription` | Buy or sell? | one of the two paths below |
| Buy | first and last name (sending it accepts `/legal/conditions`) | account named |
| `devenir fournisseur` | business name, commune, activity, then yes to `/legal/fournisseurs` | business, owner, seller profile and shop; **not verified** |
| `créer ma boutique` | yes | shop of an older business that has none |

Nothing is written for a supplier before the yes. `annuler` stops; a question or a photo in the middle goes its usual way. Documents and verification stay on the website (`/supplier`), signed in with the same number.

The website's registration now opens the shop too, in the same transaction (`infrastructure/postgres/supplier_onboarding.go`).

Code: `internal/application/signup`, `internal/application/conversation/signup_chat.go`. No migration, no new setting.
