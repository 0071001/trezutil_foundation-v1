# REPOSITORY_BASELINE — état de référence du dépôt

> **Provenance.** Série de rapports **reconstituée** le 2026-12-27 par Claude Code (modèle Sonnet 5.5) dans une session dédiée, à partir de zéro sur le commit de production `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Les cinq rapports du « Gate 0 initial » sont **introuvables** sur la machine d'audit (recherche : disque D, profil utilisateur, 12 worktrees, toutes les branches Git, historique de session). Cette série **ne les reprend pas, ne les cite pas et ne prétend pas les avoir lus**. Elle ne contient aucune donnée de production : tout ce qui concerne la production est étiqueté UNKNOWN ou PARTIAL.
>
> Étiquettes : **CONFIRMED** preuve directe et reproductible · **PARTIAL** preuve incomplète · **UNVERIFIED** non reproduit · **UNKNOWN** accès ou donnée indisponible · **CONTRADICTED** preuve contraire identifiée.

Date de vérification : 2026-12-27. Dépôt : `0071001/trezutil_foundation-v1` (public).

## 1. Commit de référence et workspace d'audit

| Élément | Valeur | Statut |
|---|---|---|
| Commit de production communiqué | `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`, « feat: visitor analytics (traffic) and an automatic Christmas / New Year theme », 2026-12-24 16:25 +01:00 | CONFIRMED que le commit existe (`git cat-file -t` = commit) |
| Que ce commit soit réellement celui qui tourne en production | communiqué par le propriétaire ; aucun accès à la production dans cet audit | UNKNOWN |
| Branche distante qui le contient | `origin/deploy/traffic-festive` (seule) | CONFIRMED (`git branch -r --contains`) |
| Workspace d'audit | worktree `D:\dev\Projects\trezutil-commerce-intelligence`, branche locale `work/commerce-intelligence`, HEAD = SHA ci-dessus | CONFIRMED (`git rev-parse HEAD`) |
| Contenu importé | uniquement `docs/COMMERCE_INTELLIGENCE/` (23 fichiers) depuis `origin/docs/commerce-intelligence-blueprint` via `git restore --source` | CONFIRMED |
| Code applicatif modifié par l'audit | aucun ; `git status --short` du worktree = `?? docs/COMMERCE_INTELLIGENCE/` seulement | CONFIRMED |

## 2. Réalité Git (comptages relancés le 2026-12-27)

| Affirmation de l'ordre de travail | Mesure | Statut |
|---|---|---|
| `main` est derrière le commit de production de 120 commits, 0 d'avance | `git rev-list --count origin/main..fab02c3` = **120** ; `fab02c3..origin/main` = **0** ; `origin/main` = `b9907cebff1e4c8c5133053b8657aea18d6a0b35` | CONFIRMED |
| La branche documentaire a 24 commits d'avance | `fab02c3..origin/docs/commerce-intelligence-blueprint` = **33** | **CONTRADICTED** (la branche a avancé ; elle contient désormais aussi `CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER.md`) |
| …et 120 commits de retard sur la production | `origin/docs/…..fab02c3` = **120** | CONFIRMED |
| Ancêtre commun `b9907ce…` | `git merge-base` = `b9907cebff1e4c8c5133053b8657aea18d6a0b35` | CONFIRMED |

### Workspace original (préservé, non modifié)
- Chemin : `D:\dev\Projects\trezutil_foundation v1`, branche `main`, HEAD `b9907cebff1e4c8c5133053b8657aea18d6a0b35`, remote `origin` = `https://github.com/0071001/trezutil_foundation-v1.git`.
- `git status --short` : 215 entrées (117 modifiées, 13 supprimées, 85 non suivies). Dont `web/frontend/index.html` (modifié, 6 ajouts / 1 suppression).
- Aucune commande de cet audit n'y écrit (lecture seule : `git status`, `git rev-parse`, `git worktree list`). Pas de `reset`, `clean`, `stash`, `checkout`. **CONFIRMED.**
- Worktrees à la date : 12 entrées dans `git worktree list` (le workspace original, les 10 worktrees `trezutil-audit`, `-auth`, `-deploy-wa`, `-food`, `-kapso-fix`, `-mobile-web`, `-native`, `-security`, `-seo`, `-signup`, et le worktree d'audit créé ici).

### Observation de dérive (hors périmètre de l'audit, signalée pour décision)
Une branche locale non poussée, `feature/supplier-redesign` (7c196eb), **ne contient pas** `fab02c3` et porte une migration `000063_staff_mfa.sql` dont le numéro **est déjà pris** par `000063_traffic.sql` sur la ligne de production. Constat CONFIRMED par `git ls-tree` des deux commits. Aucune action n'a été menée dans cet audit (instruction explicite du propriétaire). **Conséquence pour ce dossier :** aucun numéro de migration ne doit être attribué avant réconciliation (voir PROPOSED_IMPLEMENTATION_SEQUENCE).

## 3. Migrations — inventaire réel

Source : `ls migrations/` au commit `fab02c3` ; exécuteur : `cmd/migrate/main.go` (ordre lexical, une transaction par fichier, table `schema_migrations`).

- **54 fichiers** (CONFIRMED, `ls migrations | wc -l`).
- Numérotation : `000001`–`000040` (40 fichiers) puis `000050`–`000063` (14 fichiers). **Les numéros 000041 à 000049 n'existent pas** (trou de 9). 40 + 14 = 54.
- Dernier numéro : `000063_traffic.sql`.
- **Explication de la divergence « 54 migrations » / « migration 000063 »** : CONFIRMED — ce ne sont pas des chiffres contradictoires ; le plus haut numéro (63) dépasse le nombre de fichiers (54) à cause du trou 000041–000049. Le nombre de migrations **appliquées en production ne se déduit pas** du plus haut numéro.
- Liste exacte (ordre) : 000001_extensions, 000002_identity_schema, 000003_organization_schema, 000004_catalog_schema, 000005_orders_schema, 000006_conversations_schema, 000007_channel_accounts_and_idempotency, 000008_messages_persistence, 000009_reservations_schema, 000010_inventory_capacity_fulfillment, 000011_providers_schema, 000012_ai_schema, 000013_vertical_packs, 000014_conversation_state, 000015_usage_credits, 000016_payments_schema, 000017_monetization, 000018_identity_auth_and_order_idempotency, 000019_listing_verticals, 000020_hotel_pack, 000021_provider_execution_audit, 000022_dispatch, 000023_staff_credentials, 000024_site_content, 000025_audit_events, 000026_team_invitations, 000027_missions, 000028_mission_plans, 000029_mission_step_executions, 000030_mission_orchestration, 000031_conversation_history_controls, 000032_commercial_memory, 000033_personal_spaces, 000034_supplier_onboarding, 000035_google_sign_in, 000036_exchange_rates, 000037_negotiations, 000038_financial_integrity, 000039_action_journal, 000040_auth_continuity, 000050_whatsapp_inbox, 000051_whatsapp_payment_watches, 000052_whatsapp_negotiation_notices, 000053_delivery_engine, 000054_listing_images, 000055_auth_sessions, 000056_ledgers_append_only, 000057_restaurants, 000058_food_orders, 000059_automations, 000060_payouts, 000061_seller_orders, 000062_procurement, 000063_traffic.
- Tables créées (comptage par `CREATE TABLE`, noms uniques) : **117**.

### Présent / appliqué localement / déclaré en production
| Niveau | État | Statut |
|---|---|---|
| Présente dans le code | 54 fichiers ci-dessus | CONFIRMED |
| Appliquée en environnement local jetable | les 54 sont appliquées par le harnais de test (`infrastructure/postgres/integration/test_setup.go`, `applyMigrations`, section « Up » seulement) sur une base jetable à chaque test d'intégration ; détail dans LOCAL_TEST_RESULTS | CONFIRMED (voir ce rapport pour le résultat des tests) |
| Appliquée en production | le service `migrate` s'exécute avant les services applicatifs (`deployments/docker/docker-compose.app.yml`, `depends_on: migrate: condition: service_completed_successfully`, service défini ligne 74) mais **le contenu de `schema_migrations` en production n'a pas été lu** | **UNKNOWN** |

## 4. Architecture réellement observée (code → déploiement)

### Services déployables
- Dockerfile (`deployments/docker/Dockerfile:42`) compile **9 binaires** : `api-gateway`, `identity-service`, `search-service`, `conversation-service`, `order-service`, `payment-service`, `catalog-service`, `migrate`, `trezutil-admin`.
- `docker-compose.app.yml` démarre : `postgres`, `opensearch`, `migrate` (one-shot) + **6 services applicatifs** : `identity-service`, `search-service`, `conversation-service`, `order-service`, `payment-service`, `api-gateway`. `catalog-service` est compilé mais **n'est pas dans le compose applicatif** (CONFIRMED). `docker-compose.vps.yml` ajoute des surcharges pour les mêmes services.
- `cmd/` contient **16** répertoires ; **7 ne sont ni compilés par le Dockerfile ni dans le compose** : `admin-service`, `fileserver`, `logistics-service`, `marketing-service`, `notification-service`, `seller-service`, `trust-service`. Le nombre de services déployés ne se déduit donc pas de `cmd/` (CONFIRMED). Qu'ils soient déployés autrement : UNKNOWN (aucune preuve).

### Infrastructures : documentée / dépendance / code utilisé / actif
| Composant | Documenté | Dépendance Go | Code utilisé | Déployé (compose.app) | Verdict |
|---|---|---|---|---|---|
| PostgreSQL 16 | oui (`ARCHITECTURE.md` §2) | `lib/pq` | oui, partout | oui (`postgres:16-alpine`) | **actif — CONFIRMED** |
| OpenSearch 2.17.1 | oui | `opensearch-go/v2` | `internal/search/infrastructure/opensearch/*` (36 fichiers Go mentionnent « opensearch ») | oui | **actif — CONFIRMED** |
| Kafka | oui (ARCHITECTURE §2, §6, ADR 0004, EVENTS.md) | **aucune** | **0 fichier Go** ne référence Kafka | non (présent seulement dans `docker-compose.yml` de développement) | **documentation historique, non implémenté — CONFIRMED** |
| Redis | oui (cache, idempotence, état chaud) | `go-redis/v9` (indirect) | paquet `internal/infrastructure/redis/otp.go` existe, **importé par aucun fichier** | non (seulement `docker-compose.yml` dev) | **code mort, non actif — CONFIRMED** (le stockage OTP réel est en base : table `auth_otp_challenges`) |
| MinIO / S3 | oui (« S3-compatible object storage ») | aucune | **0** | non | **non implémenté — CONFIRMED** |
| Événements de domaine / outbox | oui (mandatory, §11) | — | `packages/events`, `packages/messaging` ne sont utilisés que par `internal/search/application/*` (consommateur d'événements **non câblé** dans `cmd/`) ; un « outbox » existe uniquement pour les notices de négociation (`internal/application/negotiation/messages.go:122`) | — | **bus d'événements non actif — CONFIRMED** (PARTIAL pour le périmètre « outbox ») |

### Stockage média réel
Les photos d'annonces sont stockées **en base** : `migrations/000054_listing_images.sql:10` (`data BYTEA NOT NULL`), servies par `GET /api/v1/listing-images/{id}`, envoi par `internal/api/listing_image_handlers.go` (6 Mo max). CONFIRMED. Écart avec `ARCHITECTURE.md` §6 (« S3-compatible object storage ») : CONTRADICTED. Raison historique de l'écart : UNKNOWN (non documentée).

## 5. Routes et contrat API — provenance des nombres

| Nombre | Provenance | Statut |
|---|---|---|
| 119 chemins / 143 opérations dans `api/openapi/openapi.yaml` | `grep -cE '^  /'` et `grep -cE '^    (get\|post\|put\|patch\|delete):'` | CONFIRMED |
| 246 appels `Handle/HandleFunc("METHOD /path", …)` distincts (+ 8 préfixes) | programme d'analyse AST équivalent à `registered()` de `api/openapi/contract_test.go`, exécuté en lecture seule hors dépôt (répartition : internal/api 119, identity-service 58, order-service 30, conversation-service 14, search-service 12, payment-service 8, catalog-service 5) | CONFIRMED pour le chiffre brut ; le test normalise (retire `/api/v1`, `/v1`, noms de paramètres) donc le nombre normalisé peut être inférieur : **PARTIAL** |
| 128 routes acceptées sans documentation, 17 opérations documentées sans route | `api/openapi/undocumented-routes.txt` (130 lignes dont 2 d'en-tête), `unimplemented-operations.txt` (19 lignes dont 2) | CONFIRMED |
| **Dérive détectée** | `TestTheContractAndTheRoutesDoNotDrift` **échoue** : `GET /admin/traffic` et `POST /traffic/collect` ne sont pas documentées (ajoutées par `fab02c3`) | **CONFIRMED** (voir LOCAL_TEST_RESULTS) |

`docs/API_CONTRACT.md` (« Version 1.0 — Contract baseline », 183 lignes, **lu en entier**) décrit un contrat cible, pas l'existant : base `/v1`, `POST /v1/conversations/{id}/handoff`, `POST /v1/payment-intents`, `POST /v1/sellers/{id}/verification`, `POST /v1/auth/verify-phone`, `GET /v1/me/memberships`, `…/distributions`, `…/unpublish`, webhooks logistiques, outil IA `request_human_handoff` : **aucun n'existe dans l'OpenAPI ni dans le code** (recherche de chaînes : 0 occurrence). Le contrat de référence réel est `api/openapi/openapi.yaml` + le test de dérive. CONTRADICTED (document ↔ code).

## 6. Tests — comptage et provenance
- Fichiers de test Go : **315** (`find -name '*_test.go'`) ; fonctions `func Test…` : **1815** (`grep`). Fichiers avec balise de build `integration` : 2.
- Fichiers de test web : **33** `*.test.ts(x)` + **1** `*.test.mjs` = **34**, exactement les motifs de `web/frontend/vite.config.ts:34` (`src/**/*.test.{ts,tsx}`, `seo/**/*.test.mjs`). **Résolution de la divergence « 34 annoncés / 33 comptés » : CONFIRMED** (33 comptait seulement les `.ts(x)`). Exécution : 34 fichiers, 209 tests (LOCAL_TEST_RESULTS).
- Résultats d'exécution : voir `LOCAL_TEST_RESULTS.md`.

## 7. Versions déclarées
Go `1.26.6` (directive `go`), toolchain `go1.26.11` (`go.mod`) ; image `golang:1.26.11-alpine` ; PostgreSQL 16 (production/CI) ; Node v26.7.0 sur la machine d'audit ; OpenSearch 2.17.1.

## 8. CI — état reconstitué (API publique GitHub Actions, lecture seule)
- 74 runs enregistrés au total : **1 succès** (CI, 2026-09-16, `main`, `4552504`), **35 échecs**, **38 `startup_failure`**.
- Commit `fab02c3` : 2 runs (CI `51614477820`, `security.yml` `51614474424`), tous deux **failure**.
- Cause du run CI `51614477820` : les 5 jobs (`go`, `web`, `security`, `image`, `api-contract`) se terminent en une dizaine de secondes avec **0 étape exécutée**, et l'annotation du check-run indique « The job was not started because your account is locked due to a billing issue. » → **panne de facturation GitHub Actions, aucun test lancé**. CONFIRMED pour ce run.
- Run `security.yml` `51614474424` : conclusion `failure` ; le détail de ses jobs n'a pas été relevé, la cause est donc UNVERIFIED (compatible avec la même panne de facturation, non démontré).
- Conclusion : **la CI n'apporte aucune preuve de test pour `fab02c3`**. Les tests ont été relancés localement (LOCAL_TEST_RESULTS). De plus, deux contrôles de la CI **échoueraient même avec la facturation réglée** : `gofmt` (17 fichiers non formatés dans le contenu commité) et le test de dérive du contrat. CONFIRMED.

## 9. Limites de l'audit
1. Aucun accès à la production (pas de SSH, pas de base, pas de journaux). Ce qui y tourne, les migrations appliquées et le contenu de `usage_policies`/`plans`/`organization_packs` sont **UNKNOWN**.
2. Docker n'est pas démarré sur la machine d'audit : les tests ont tourné sur un **serveur PostgreSQL 18.6 jetable local** (cluster temporaire, port 55432) et non un conteneur PostgreSQL 16 : écart de version documenté.
3. Les tests marqués `integration` d'OpenSearch (`internal/search`) n'ont pas été lancés (pas d'OpenSearch local).
4. Aucun test de charge, aucun appel à un fournisseur externe (WhatsApp, paiement, IA).
5. Les 22 documents `docs/COMMERCE_INTELLIGENCE/` : profondeur de lecture détaillée dans AUDIT.md §2.
