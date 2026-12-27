# COMMANDS_AND_EVIDENCE — commandes et preuves reproductibles

> **Provenance.** Rapport nouveau, 2026-12-27, Claude Code (Sonnet 5.5), commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Ne reconstitue pas le Gate 0 initial (introuvable). Les commandes sont données telles qu'exécutées (shell Git Bash sous Windows) depuis la racine du worktree d'audit `D:\dev\Projects\trezutil-commerce-intelligence` sauf mention contraire. Aucune commande n'écrit dans le dépôt applicatif ni en production.
> Sortie complète non recopiée quand elle est longue : la valeur utile est donnée avec la commande qui la reproduit.

## 0. Environnement d'exécution
- Windows 11, Git Bash ; Node v26.7.0 ; Go : l'installation `/c/Go` (1.23.12) est défaillante, le dépôt s'appuie sur `toolchain go1.26.11` (téléchargement automatique, `GOTOOLCHAIN=auto`). PostgreSQL 18.6 local (binaires `C:/Program Files/PostgreSQL/18/bin`) pour une instance **jetable** (cluster temporaire, port 55432, dossier dans le répertoire de travail temporaire de la session, supprimé en fin d'audit). Docker : daemon non démarré (non utilisé).
- Variables d'environnement sensibles : vérifiées absentes (aucune variable `DATABASE*`, `PG*`, `TREZUTIL*`, `ANTHROPIC*`… héritée). Aucun fichier `.env` lu.

## E-GIT — Git et branches
| ID | Commande | Résultat (2026-12-27) |
|---|---|---|
| E-GIT-1 | `git fetch origin --prune` | références distantes à jour (seule écriture : références distantes locales) |
| E-GIT-2 | `git cat-file -t fab02c386e38a10d4bf40d2b5dc6054b032a3b70` | `commit` |
| E-GIT-3 | `git rev-list --count origin/main..fab02c3` ; `git rev-list --count fab02c3..origin/main` | `120` ; `0` |
| E-GIT-4 | `git rev-list --count fab02c3..origin/docs/commerce-intelligence-blueprint` ; `…origin/docs/…..fab02c3` | `33` ; `120` (l'ordre de travail annonce 24 : **CONTRADICTED**) |
| E-GIT-5 | `git ls-tree --name-only 7c196eb migrations/ \| grep 000063` vs `git ls-tree --name-only fab02c3 migrations/ \| grep 000063` ; `git merge-base --is-ancestor fab02c3 7c196eb; echo $?` | branche locale `feature/supplier-redesign` : `000063_staff_mfa.sql` ; production : `000063_traffic.sql` ; `fab02c3` **n'est pas** ancêtre de `7c196eb` |
| E-GIT-6 | `git branch -r --contains fab02c3` | `origin/deploy/traffic-festive` |
| E-GIT-7 | `git worktree add -b work/commerce-intelligence ../trezutil-commerce-intelligence fab02c3` puis `git restore --source origin/docs/commerce-intelligence-blueprint -- docs/COMMERCE_INTELLIGENCE` | worktree d'audit créé ; 23 `.md` importés |
| E-GIT-8 | (workspace original, lecture seule) `git status --short \| wc -l` ; `git diff --stat -- web/frontend/index.html` | 215 entrées ; `index.html` : 6 ajouts / 1 suppression, **non modifié par l'audit** |

## E-MIG — Migrations
| ID | Commande | Résultat |
|---|---|---|
| E-MIG-1 | `ls migrations \| wc -l` ; `ls migrations \| head -40 \| tail -3` ; `ls migrations \| sed -n 41,54p` | 54 fichiers ; 000040 puis 000050 : trou 000041–000049 ; dernier `000063_traffic.sql` |
| E-MIG-2 | `grep -hoiE "CREATE TABLE IF NOT EXISTS [a-z_]+\|CREATE TABLE [a-z_]+" migrations/*.sql \| sort -u \| wc -l` (normalisé) | 117 tables |
| E-MIG-3 | lecture de `cmd/migrate/main.go` (en-tête et boucle d'application) | ordre lexical, une transaction par fichier, table `schema_migrations` |
| E-MIG-4 | **non réalisable** : contenu de `schema_migrations` en production | UNKNOWN |

## E-CI — Intégration continue (API publique GitHub, lecture seule, sans jeton)
| ID | Commande | Résultat |
|---|---|---|
| E-CI-1 | `curl -s "https://api.github.com/repos/0071001/trezutil_foundation-v1/actions/runs?per_page=100&page=1..3"` (3 pages) | 74 runs : 1 `success`, 35 `failure`, 38 `startup_failure` |
| E-CI-2 | `curl -s ".../actions/runs?head_sha=fab02c386e38a10d4bf40d2b5dc6054b032a3b70"` | 2 runs : CI `51614477820`, sécurité `51614474424`, conclusion `failure` |
| E-CI-3 | `curl -s ".../actions/runs/51614477820/jobs"` puis annotations de chaque check-run | 5 jobs, 0 étape exécutée, une dizaine de secondes ; annotation « The job was not started because your account is locked due to a billing issue. » |
| E-CI-4 | `git ls-tree -r --name-only fab02c3 \| grep '\.go$' \| while read f; do git show fab02c3:"$f" \| gofmt -l; done` (contenu LF des blobs) | 17 fichiers non formatés sur 788 (liste dans REPOSITORY_BASELINE/LOCAL_TEST_RESULTS) |
| E-CI-5 | lecture de `.github/workflows/ci.yml:42` | `test -z "$(gofmt -l cmd internal infrastructure packages)"` : l'étape échouerait |

## E-ARCH — Architecture réelle
| ID | Commande / lecture | Résultat |
|---|---|---|
| E-ARCH-1 | `ls cmd/` ; lecture de `deployments/docker/Dockerfile:42` ; `deployments/docker/docker-compose.app.yml` | 16 répertoires `cmd/` ; 9 binaires construits ; 6 services applicatifs + `postgres`, `opensearch`, `migrate` ; 7 `cmd/` non déployés ; `catalog-service` construit mais hors compose |
| E-ARCH-2 | `grep -rIl --include=*.go -i kafka . \| wc -l` ; idem `minio`/`s3` | 0 ; 0 |
| E-ARCH-3 | `grep -rIn --include=*.go "internal/infrastructure/redis" . \| grep -v "^./internal/infrastructure/redis"` | aucun importeur (paquet `redis/otp.go` mort) |
| E-ARCH-4 | lecture `migrations/000054_listing_images.sql:10` | `data BYTEA NOT NULL` (images en base) |
| E-ARCH-5 | lecture `docs/ARCHITECTURE.md` §2, §6, §11 | cite Kafka, Redis, S3, outbox obligatoire : CONTRADICTED par E-ARCH-2,3,4 |
| E-ARCH-6 | `grep -rn "whatsapp.NewService\|whatsappapp.NewService\|NewOrchestrator(" cmd internal --include=*.go` (hors tests) ; `grep -n "whatsappapp\." cmd/conversation-service/main.go` | aucun appel de `whatsapp.NewService` ni de `NewOrchestrator` ; **mais** `whatsappapp.NewBridge` et `NewWorker` sont câblés (`cmd/conversation-service/main.go:217, 232`) : la chaîne WhatsApp est active par ces constructeurs ; l'état de `Service`/`Orchestrator` : PARTIAL (non tracé) |
| E-ARCH-7 | lecture `internal/search/application/event_consumer.go` ; `grep -rn "EventConsumer" cmd --include=*.go` | consommateur d'événements défini ; **aucune occurrence dans `cmd/`** |

## E-API — Contrat
| ID | Commande | Résultat |
|---|---|---|
| E-API-1 | `grep -cE '^  /' api/openapi/openapi.yaml` ; `grep -cE '^    (get\|post\|put\|patch\|delete):' api/openapi/openapi.yaml` ; `wc -l api/openapi/undocumented-routes.txt api/openapi/unimplemented-operations.txt` | 119 chemins ; 143 opérations ; 130 et 19 lignes (dont 2 d'en-tête chacun) |
| E-API-2 | `grep -c "payment-intents\|verify-phone\|request_human_handoff\|/handoff\|webhooks/logistics" api/openapi/openapi.yaml` ; idem sur le code Go | 0 ; 0 : routes de `API_CONTRACT.md` inexistantes |
| E-API-3 | programme Go d'analyse AST (même logique que `registered()` de `api/openapi/contract_test.go`), exécuté **hors dépôt** dans un module temporaire | 246 enregistrements `METHOD /path` distincts avant normalisation + 8 préfixes |

## E-TEST — Tests (détail dans LOCAL_TEST_RESULTS.md)
| ID | Commande | Résultat |
|---|---|---|
| E-TEST-1 | `go build ./...` ; `go vet ./...` | sortie 0 ; aucune sortie |
| E-TEST-2 | `go test ./api/openapi/...` (dans l'exécution globale) | **échec** `TestTheContractAndTheRoutesDoNotDrift` : `Route without documentation: GET /admin/traffic`, `POST /traffic/collect` |
| E-TEST-3 | `cd web/frontend && npx tsc --noEmit` ; `npx vitest run` ; `npx vite build` | tsc code 0 ; 34 fichiers / 209 tests passés ; build OK, SEO « 12 pages rendered » |
| E-TEST-4 | `find . -name '*_test.go' \| wc -l` ; `grep -rn "^func Test" --include=*_test.go . \| wc -l` | 315 fichiers ; 1815 fonctions `Test` |

## E-SEC — Sécurité (lectures ciblées ; aucune exploitation)
| ID | Fichier:ligne | Ce qui est établi |
|---|---|---|
| E-SEC-1 | `internal/application/conversation/processor.go:578, 588` | `handlePendingConfirmation` ; « oui » via `isAffirmative`, **sans vérification de jeton** |
| E-SEC-2 | `processor.go:1021` (`executePendingAction`) ; `processor.go:1453` (`loadOwnedPendingConfirmation`) ; `processor.go:981` | exécution de l'action stockée, contrôle `Actor.ID` ; REST : jeton + état + expiration vérifiés ; jeton `confirm_`+`NewID()` |
| E-SEC-3 | `infrastructure/postgres/conversation_contexts.go:31` | `ON CONFLICT (conversation_id) DO UPDATE` : écriture sans verrou de version |
| E-SEC-4 | `internal/application/order_lines.go:67–72` | prix relu de l'annonce courante, `int64(math.Round(listing.PriceAmount*100))` ; pas de réservation de stock à cette étape |
| E-SEC-5 | `grep -rniE "ratelimit|rate_limit" internal/api -l` ; `grep -rln "cross.tenant\|other organization\|another organization\|tenant isolation" --include=*_test.go .` | limitation de débit présente (`message_limits.go`, `identity_handlers.go`, `phone_handlers.go`, `google_auth_handlers.go`) ; **12** fichiers de test mentionnent l'isolation entre organisations ; **couverture exhaustive non démontrée** |
| E-SEC-6 | `migrations/000018*.sql` (lignes 12–19), `000002_identity_schema.sql:28–52` | 7 rôles de plateforme ; tables `roles`/`permissions`/`role_permissions` ; pas de permissions par action métier |
| E-SEC-7 | lecture de `internal/api/traffic_handlers.go:19–26` ; `internal/application/traffic/classify.go:235` ; `collect.go:172` | routes `GET /admin/traffic`, `POST /traffic/collect` ; identifiant visiteur = hachage à clé du jour, de l'adresse et du navigateur ; fonction `Purge` ; **conformité/consentement non examinés** |
| E-SEC-8 | `internal/api/whatsapp_handler.go:101–118, 251` | signature de webhook vérifiée ; `verify_token` en `subtle.ConstantTimeCompare` |
| E-SEC-9 | `internal/application/identity/service.go:205` | OTP comparé par `hmac.Equal` sur un haché (`auth_otp_challenges`) |
| E-SEC-10 | `internal/application/missionexec/executor.go:231` | s'arrête sur `ActionResultRequiresConfirmation` |

## E-CRED — Crédits
| ID | Fichier:ligne | Établi |
|---|---|---|
| E-CRED-1 | `migrations/000015_usage_credits.sql`, `000017_monetization.sql`, `000013_vertical_packs.sql` | tables de crédits/plans/packs |
| E-CRED-2 | `grep -rn "INSERT INTO usage_policies\|INSERT INTO plans" migrations cmd internal infrastructure` | seule insertion : `infrastructure/postgres/admin_manage.go:209` (console admin) : **non semé** |
| E-CRED-3 | `internal/application/commerce/runtime.go:167` ; `ai/orchestrator.go:115` ; `ai/reply_writer.go:148` | facturation conditionnée à l'existence d'une politique active ; prix illisible → action non exécutée |
| E-CRED-4 | `internal/domain/monetization.go:13–16` | 4 états d'abonnement |

## E-DATA — Modèle de données
| ID | Lecture | Établi |
|---|---|---|
| E-DATA-1 | `grep -n "CREATE TABLE" migrations/*.sql \| grep -iE "product\|sku\|variant\|brand\|barcode\|unit_of_measure\|stock_movement\|sales"` | **aucun résultat** : pas de produit/SKU/marque/code-barres/unité/Sale/StockMovement |
| E-DATA-2 | `migrations/000004_catalog_schema.sql:54` ; `000005`, `000016` | `price_amount DECIMAL(12,2)` ; `total_amount BIGINT` ; `amount_minor BIGINT` |
| E-DATA-3 | `migrations/000010_inventory_capacity_fulfillment.sql:5, 85` | `inventory_resources` avec CHECK ; `inventory_audit` ; absence de trigger d'ajout seul (comparer `000056_ledgers_append_only.sql`) |
| E-DATA-4 | `000010…:89, 113, 132` | `actor_id UUID NOT NULL REFERENCES users(id) ON DELETE SET NULL` ×3 |
| E-DATA-5 | `migrations/000016_payments_schema.sql:11` | `order_id UUID NOT NULL REFERENCES orders(id)` |

## E-GAP — Absences
| ID | Recherche | Résultat |
|---|---|---|
| E-GAP-1 | `grep -rliE "serviceWorker|workbox" web/frontend/src web/frontend/public web/frontend/index.html` | aucun résultat : pas de service worker |
| E-GAP-2 | `grep -rniE "handoff|human.?agent|escalat" internal --include=*.go -l` (hors tests) puis lecture de `service_replies.go:47, 64, 308` | routage entre spécialistes IA ; et une réponse de contact quand l'utilisateur demande une personne (`topicHuman`) : **pas de transfert à un opérateur** |

## Éléments non exécutés (et pourquoi)
- Aucune requête à la production, au VPS, à WhatsApp, aux fournisseurs de paiement ou d'IA.
- Aucun test de charge, de pénétration ou destructif.
- Tests OpenSearch d'intégration : non lancés (pas d'OpenSearch local).
- Les commandes `grep` marquées « normalisé » comptent des lignes ; elles ne remplacent pas un parseur SQL.
