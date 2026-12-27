# AUDIT — Gate 0 bis, audit technique indépendant

> **Provenance.** Rapport **nouveau**, produit le 2026-12-27 par Claude Code (Sonnet 5.5) sur le commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Il **ne reconstitue pas** les cinq rapports du « Gate 0 initial », introuvables sur la machine d'audit. Aucune affirmation ici n'est reprise d'eux. Aucun accès à la production. Aucun code applicatif, migration, test ni configuration n'a été modifié.
> Étiquettes : CONFIRMED · PARTIAL · UNVERIFIED · UNKNOWN · CONTRADICTED (définitions dans REPOSITORY_BASELINE.md).

## 1. Résumé
Trezutil au commit de production est une plateforme réelle et testée localement (build, vet, 34 fichiers / 209 tests web, suite Go : voir LOCAL_TEST_RESULTS), avec un runtime d'actions commerciales déterministe et idempotent, un registre de crédits et de paiements en écriture seule, des webhooks signés. Quatre constats pèsent sur la suite :
1. **La CI n'a jamais validé `fab02c3`** (panne de facturation GitHub) et, indépendamment, deux de ses contrôles échoueraient (gofmt, dérive du contrat OpenAPI). CONFIRMED.
2. **La confirmation d'une action engageante par chat n'est pas liée à son contenu** (ni hash, ni version). L'exécution relit l'action stockée côté serveur, au prix courant. CONFIRMED par lecture ; non exécuté. Impact réel limité par le fait que le payload est côté serveur, mais l'exigence cible (INTENT_AND_OPERATION_CONTRACTS §7) n'est pas remplie.
3. **Une partie de la documentation d'architecture décrit un système qui n'existe pas** (Kafka, Redis, S3/MinIO, outbox généralisé, contrat `/v1`). CONTRADICTED.
4. **Le comportement de facturation en production est inconnu** : les tarifs (`usage_policies`) et plans ne sont semés par aucune migration. UNKNOWN.

Recommandation finale : voir GATE_0_BIS_REVIEW.md.

## 2. Périmètre et profondeur de lecture (honnêteté sur ce qui a été lu)
| Source | Profondeur |
|---|---|
| Code Go (788 fichiers), migrations (54), `api/openapi`, workflows CI | Recherches ciblées + lecture des fichiers cités dans les preuves. **Pas de relecture exhaustive** des 788 fichiers. |
| `docs/API_CONTRACT.md`, `docs/ARCHITECTURE.md`, `docs/SECURITY.md` | Lus en entier. |
| `COMMERCE_INTELLIGENCE/` : README, GATE_0_AUDIT_PROMPT, GATE_0_BIS_WORK_ORDER, IMPLEMENTATION_GATES, OPEN_DECISIONS, TRACEABILITY_MATRIX | Lus en entier. |
| `ENTITLEMENTS_CREDITS_PERMISSIONS.md`, `INTENT_AND_OPERATION_CONTRACTS.md` | Lus sur l'essentiel (§1–11) ; fin de fichier non relue. |
| `DOMAIN_MODEL.md` (commerce), `PRODUCT_INTELLIGENCE.md`, `ACCEPTANCE_TESTS.md` (40 scénarios), `docs/EVENTS.md`, `docs/ADR/0004-event-driven-integration.md` | **Lus en entier** (relus après la rédaction initiale, pour le Gate 1). |
| `00_MASTER_PRODUCT_VISION`, `CHANNEL_JOURNEYS`, `SMART_UNITS`, `VOICE_ASSISTANT_AND_PRIVACY`, `VOICE_INTERACTION`, `OFFLINE_AND_SYNC`, `TARGET_ARCHITECTURE`, `DELIVERY_PLAN`, `SUPPLIER_OS_COMMERCE_NETWORK`, `INTENT_TO_ACTION`, `CLAUDE_CODE_PLAYBOOK`, `CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER` | **Non lus** : leur contenu n'est connu que par les références de la matrice. Les écarts qu'ils pourraient révéler sont UNVERIFIED. |
| ADR 0001–0003 et 0005–0010, `docs/PRODUCT_SPEC.md`, `docs/ENGINEERING.md`, `docs/DOMAIN_MODEL.md` (v1) | **Non lus** (seuls les grep Kafka/Redis/S3 les ont touchés). |
| Production | **Aucun accès.** |

## 3. Architecture réelle (voir REPOSITORY_BASELINE §4 pour les preuves)
- **Monorepo Go, 6 services applicatifs + passerelle** déployés par Docker Compose sur un VPS : identity, search, conversation, order, payment, api-gateway ; PostgreSQL 16 et OpenSearch 2.17.1 ; un job `migrate` s'exécute avant eux. SPA React/Vite servie par la passerelle, pages publiques pré-rendues.
- **Sept binaires/répertoires `cmd/` ne sont pas déployés** (`admin-service`, `fileserver`, `logistics-service`, `marketing-service`, `notification-service`, `seller-service`, `trust-service`) et `catalog-service` est compilé mais absent du compose. Ce code existe, il n'est pas démontré actif.
- **Aucun bus d'événements actif.** Kafka : 0 référence Go ; Redis : paquet sans importeur ; S3/MinIO : 0 référence. Les médias sont des `BYTEA` Postgres. CONTRADICTED vs ARCHITECTURE.md/ADR.
- **Corrélation** : `X-Request-ID` est généré/propagé (`packages/common/server.go:105`, passerelle). Un « correlation ID » de bout en bout vers les fournisseurs : PARTIAL (non tracé).

## 4. Chaîne conversation → action (cœur du produit cible « Intent-to-Action »)
### 4.1 Ce qui est CONFIRMED (lecture + preuves)
- **L'IA n'exécute jamais de mutation.** `AIAcceptedActions` (`internal/domain/ai_intent.go:110`) liste des actions en lecture seule ; les mutations viennent de flux déterministes (`processor.go`). Test d'acceptation de ce périmètre : présent dans `internal/domain` (résultat dans LOCAL_TEST_RESULTS).
- **Identité et tenant sont imposés côté serveur** : `commerce/runtime.go:80` (`action.Actor = authenticatedActor`), le tenant est surchargé de même.
- **Politique de confirmation centrale** : `DefaultConfirmationPolicy.RequiresConfirmation` (`commerce/confirmation.go:24`) ; le runtime refuse d'exécuter une action requérant confirmation tant que `action.IsConfirmed()` est faux (`runtime.go:133`). `ConfirmationState` n'est mis à « approuvé » que par le serveur (`processor.go` ~589, 1037) ; aucune entrée API ne l'écrit.
- **Idempotence** : journal `commerce_action_journal` (migration 000039), clé d'effet `effectKey` = SHA-256(tenant|acteur|type|clé nommée) (`runtime.go:372`). Les actions de chat reçoivent une clé `action_<conv>_<id aléatoire>` (`processor.go:570, 781`) : **la clé est donc aléatoire à chaque création**, elle protège contre le rejeu du *même* objet d'action, pas contre deux demandes identiques successives (PARTIAL : comportement voulu ou non, UNVERIFIED).

### 4.2 Confirmation non liée au contenu — constat principal de sécurité
- Chemin chat « oui » : `handlePendingConfirmation` (`processor.go:578`) → `isAffirmative` (588). **Le jeton n'est pas vérifié sur ce chemin.** L'expiration l'est (10 minutes, `processor.go:174, 471–473`). `executePendingAction` (1021) exécute l'action stockée dans `conversation_contexts.context` (JSONB) après avoir vérifié seulement que `action.Actor.ID == actor.ID`.
- Chemin REST `POST …/conversations/{id}/confirm` : `loadOwnedPendingConfirmation` (`processor.go:1453`) vérifie propriétaire, **égalité du jeton**, état et expiration. Le jeton est `confirm_` + `NewID()` (`processor.go:981`), non devinable, à usage unique par effacement d'état.
- **Aucun hash/version du payload n'est lié à l'approbation** (cible §7 de INTENT_AND_OPERATION_CONTRACTS). `conversation_contexts` est écrit par UPSERT sans verrou de version (`infrastructure/postgres/conversation_contexts.go:31`, dernière écriture gagnante).
- **Prix** : à l'exécution d'une création de commande, le prix est relu de l'annonce courante (`internal/application/order_lines.go:72`, conversion `float64` → centimes avec `math.Round`). Un changement de prix du vendeur entre l'invite de confirmation et « oui » serait donc appliqué sans nouvelle confirmation. **PARTIAL** : conclusion de lecture de code, pas exécutée. Le paiement exige ensuite un jeton de checkout distinct (`cx.Checkout.Token`), ce qui atténue le risque financier direct.
- **Classification (à valider par le propriétaire)** :
  - *Exploitabilité* : faible à moyenne. Il faut que l'acteur authentifié (ou le vendeur de l'annonce) change le contexte entre deux messages ; un tiers non authentifié ne peut pas cibler le contexte d'un autre acteur (contrôle `Actor.ID`).
  - *Impact* : moyen (commande en brouillon au mauvais prix ; le paiement reste confirmé séparément).
  - *Écart de conformité* : **CONFIRMED** vs exigence cible. SECURITY.md §4.1 (« ConfirmAction valide jeton + état ») est vrai pour REST seulement : **partiellement contredit** pour le chat.
- Conformément à IMPLEMENTATION_GATES, un correctif de liaison de confirmation est un « Gate 1 bis » préalable à tout gate mutant. Le Gate 1 (lecture seule) n'est pas touché par ce constat.

### 4.3 Exécuteur de missions
`missionexec/executor.go` appelle `runtime.Execute` sans pré-approuver ; si l'action exige confirmation, il s'arrête (`ActionResultRequiresConfirmation`, ligne 231). CONFIRMED : pas de contournement de confirmation par les missions.

## 5. Crédits, plans, droits
- Tables : `credit_accounts`, `usage_policies`, `usage_ledger`, `usage_reservations` (000015) ; `plans`, `subscriptions`, `billing_periods`, `credit_grants`, `credit_purchases` (000017) ; `organization_packs` (000013). CONFIRMED.
- **Aucune migration ni code ne sème `usage_policies` ou `plans`** ; ils sont créés via la console admin (`infrastructure/postgres/admin_manage.go:209` et ~69 ; types autorisés `adminmanage/service.go:154`). Donc : **ce que production facture, y compris `AI_INTERPRETATION` et `AI_REPLY_WRITING`, est UNKNOWN.** Action requise : export expurgé en lecture seule fourni par le propriétaire.
- Logique CONFIRMED par lecture : si une politique active existe, l'action est facturée ; sinon gratuite ; si le prix est illisible, l'action n'est pas exécutée ; les acteurs non authentifiés ne sont jamais mesurés (`runtime.go:167`, `ai/orchestrator.go:115`, `ai/reply_writer.go:148`).
- Journaux `payment_ledger`, `usage_ledger`, `credit_grants`, `audit_events` : en **ajout seul** par triggers (migrations 000025, 000056). `inventory_audit` **ne l'est pas** (CONFIRMED : aucun trigger).
- **Entitlements** (droit effectif par fonctionnalité) : **absents** en tant que modèle. Seuls plans/abonnements/crédits existent. États d'abonnement présents : `active, pending, canceled, past_due` (`internal/domain/monetization.go:13–16`) contre le cycle cible à 8 états (`PENDING_PAYMENT … EXPIRED`) : PARTIAL. Aucune mécanique de période de grâce trouvée : UNVERIFIED.
- Rôles de plateforme semés (000018 : `customer, seller, staff, admin, operator, moderator, delivery_partner`) ; tables `roles`/`permissions`/`role_permissions` existent (000002). Matrice par action de l'ordre §11 (ouvrir caisse, ajuster stock, appliquer remise…) : **absente**.

## 6. Modèle de données commercial
- **Absents** : produits/variantes/SKU, marques, alias, codes-barres, unités de vente/conversions, Sale, StockMovement. Présents : `listings`, `categories`, `attribute_definitions`, `listing_attributes`, `inventory_resources`. CONFIRMED (recherche des `CREATE TABLE`). Ceci rend les exigences TR-009…TR-015 **MISSING**.
- **Conflit avec `DOMAIN_MODEL.md` §7** (« jamais float binaire ») : le prix de l'annonce est lu en `float64` puis converti (`order_lines.go:72`). CONFIRMED (lecture) ; erreur d'arrondi concrète : UNVERIFIED.
- **Représentation monétaire hétérogène** : `listings.price_amount DECIMAL(12,2)` en unité majeure (000004:54), `orders.total_amount BIGINT` et `payments.amount_minor BIGINT` en unité mineure ; `exchange_rates` en NUMERIC(12,2) ; `domain.Money{AmountMinor int64}`. La conversion passe par `float64` (`order_lines.go:72`). Risque d'arrondi sur devises à plus de 2 décimales : UNVERIFIED (USD/CDF, 2 décimales).
- `payments.order_id UUID NOT NULL` (000016:11) : un paiement sans commande est **impossible** dans ce schéma. CONFIRMED. Contredit l'hypothèse « paiements sans Order » pour cette table (un paiement POS sans commande exigerait une évolution).
- Stock : `inventory_resources` avec `CHECK (reserved + consumed <= total)` et version optimiste ; `inventory_audit` stocke des deltas mais n'est pas immuable ; `actor_id UUID NOT NULL … ON DELETE SET NULL` (000010:89, 113, 132) est **contradictoire** (une suppression d'utilisateur échouerait ou violerait NOT NULL). CONFIRMED comme défaut de schéma ; sans effet constaté en production (UNKNOWN).
- Les quantités sont entières (`int`, BIGINT) : pas de quantités fractionnaires (kg, litres) → les unités flexibles cibles ne sont pas représentables sans évolution.

## 7. Sécurité d'entrée (échantillons, non exhaustif)
- **Webhook WhatsApp** : vérification de signature (`internal/api/whatsapp_handler.go:101–118`, métrique `whatsapp_signature_invalid`), comparaison à temps constant du `verify_token` (251). CONFIRMED par lecture. Fonctionnement en production : UNKNOWN (secrets non lus).
- **Codes OTP** : stockés hachés (`auth_otp_challenges`, comparaison `hmac.Equal`, `identity/service.go:205`). CONFIRMED.
- **Limitation de débit** : présente (`internal/api/message_limits.go`, `identity_handlers.go`, `phone_handlers.go`, `google_auth_handlers.go`). Couverture complète des routes : UNVERIFIED.
- **Isolation multi-tenant** : tests d'intégration nommant l'isolation existent (`memberships_test.go`, `sellers_test.go`, `restaurants_test.go`…). Isolation exhaustive de toutes les requêtes : **UNVERIFIED**.
- **Journalisation** : consigne « jamais d'OTP, mot de passe ou token dans les journaux » : vérification statique complète non réalisée ; UNVERIFIED.
- Autres éléments (en-têtes, CSP, 2FA staff, chemin admin caché) vivent sur des branches non déployées ; hors périmètre de `fab02c3`.

## 8. Contrats API et dérive
Voir REPOSITORY_BASELINE §5. Points clés : OpenAPI = référence réelle ; `API_CONTRACT.md` = intention v1.0 divergente ; **test de dérive en échec** sur 2 routes ajoutées par le commit de production (`GET /admin/traffic`, `POST /traffic/collect`) : CONFIRMED. Ces routes d'analytique (trafic) concernent des visiteurs : le code indique un identifiant journalier haché avec une clé (`internal/application/traffic/classify.go:235`, `Visitor`) et une purge (`collect.go:172`). Le respect effectif du consentement et de la vie privée, et le texte légal associé, n'ont **pas** été examinés : UNVERIFIED.

## 9. Voix, hors-ligne, handoff humain
- **Voix** : dictée navigateur uniquement (`web/frontend/src/voice/VoiceMode.tsx`, Web Speech API, route `/voice`), pas de reconnaissance serveur ; `ChannelVoice` existe comme valeur d'énumération. TR-016/017/018 : PARTIAL (Lingala/Swahili et mesure de qualité : aucune preuve).
- **Hors-ligne/synchronisation** : absent (pas de service worker ; manifeste seul ; « offline » n'apparaît que comme statut de livreur). TR-023/024 : MISSING.
- **Handoff humain** : une demande de parler à une personne est reconnue et reçoit une réponse avec des coordonnées (`internal/application/conversation/service_replies.go:47, 64, 308`) ; **aucun transfert à un opérateur** (ni file ni reprise). Le « handoff » de `API_CONTRACT.md` n'existe pas. TR-029 : PARTIAL.

## 10. Ce que cet audit ne peut pas dire
Contenu de la base de production, migrations réellement appliquées, secrets/variables d'environnement, pare-feu/VPS, performances sous charge, sauvegardes, conformité légale, qualité du français/lingala/swahili, comportement réel des fournisseurs de paiement et de WhatsApp.
