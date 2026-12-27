# LOCAL_TEST_RESULTS — résultats des tests exécutés localement

> **Provenance.** Rapport nouveau, 2026-12-27, Claude Code (Sonnet 5.5), commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Ne reconstitue pas le Gate 0 initial (introuvable). Tests lancés dans le worktree d'audit, sans modification du code, des migrations, des tests ni de la configuration. Commandes dans COMMANDS_AND_EVIDENCE.md (E-TEST-*).

## 1. Conditions d'exécution et limites
| Élément | Valeur |
|---|---|
| Base de données | **Cluster PostgreSQL 18.6 jetable**, port 55432, créé pour l'audit et **arrêté puis abandonné** à la fin (`pg_ctl stop`, connexion refusée vérifiée). **Production : PostgreSQL 16 (`postgres:16-alpine`)** : écart de version, donc résultats d'intégration PARTIAL quant au comportement exact de la production. |
| Docker | Non utilisé (daemon arrêté). L'ordre de travail prévoyait une base Docker jetable : **écart assumé**. |
| Isolation | Variables `TREZUTIL_TEST_PG_HOST/PORT/USER/PASSWORD/DB` pointées sur le cluster jetable (base `audit_gate0bis_test…`). Le serveur PostgreSQL local de l'utilisateur (port 5432) n'a **pas** été utilisé. Aucune variable de production ni `.env` présent dans l'environnement. |
| Garde du harnais | `infrastructure/postgres/integration/test_setup.go` supprime et recrée la base nommée par `TREZUTIL_TEST_PG_DB` : il n'a tourné que contre le cluster jetable. |
| Parallélisme | `go test -p 1` (un paquet à la fois). |
| Chaîne d'outils Go | installation `/c/Go` défaillante (1.23.12) ; build et tests via `toolchain go1.26.11` (téléchargement automatique). |
| Web | Dépendances `node_modules` **réutilisées** (jonction vers un autre worktree dont `pnpm-lock.yaml` a le même hachage) ; jonction retirée ensuite. |
| Non exécuté | tests d'intégration OpenSearch (2 fichiers marqués `//go:build integration` : `internal/search/infrastructure/opensearch/integration_test.go`, `vertical_pack_integration_test.go`) ; aucun appel externe (WhatsApp, paiement, IA) ; aucun test de charge ; aucun test destructif. |

## 2. Résumé
| Contrôle | Commande | Résultat | Statut |
|---|---|---|---|
| Compilation Go | `go build ./...` | code 0 | CONFIRMED |
| Analyse statique Go | `go vet ./...` | aucune sortie | CONFIRMED |
| Suite Go complète | `go test -p 1 -count=1 -json ./...` (début 10:05:16Z, fin 10:20:37Z, ≈15 min) | **87 paquets** : 46 réussis, **1 en échec**, 40 sans fichier de test. Tests/sous-tests : **2145 réussis, 1 échec, 1 ignoré** | CONFIRMED |
| Tests d'intégration PostgreSQL | inclus ci-dessus | `infrastructure/postgres/integration` : **222 réussis, 0 échec** (migrations 000001→000063 appliquées sur base jetable) | CONFIRMED sur PG 18 ; PARTIAL pour PG 16 |
| TypeScript web | `npx tsc --noEmit` | code 0 | CONFIRMED |
| Tests web | `npx vitest run` | 34 fichiers, **209 tests réussis**, 0 échec | CONFIRMED |
| Build web + SEO | `npx vite build` | code 0 ; « 12 pages rendered » | CONFIRMED |
| Format Go (`gofmt`) | `gofmt -l` sur le contenu commité (LF) | **17 fichiers sur 788** non formatés | CONFIRMED (échec) |

Remarque sur les comptes : 1815 fonctions `func Test…` au niveau supérieur ; l'exécution compte aussi les sous-tests (`t.Run`), d'où 2146 résultats.

## 3. L'échec constaté
`api/openapi` — `TestTheContractAndTheRoutesDoNotDrift` (`api/openapi/contract_test.go:157`, durée 0,20 s) :
```
contract_test.go:184: Route without documentation: GET /admin/traffic (update openapi.yaml)
contract_test.go:184: Route without documentation: POST /traffic/collect (update openapi.yaml)
```
- **Cause** : `fab02c3` (« visitor analytics (traffic) … ») a ajouté deux routes (`internal/api/traffic_handlers.go`) sans les documenter dans `api/openapi/openapi.yaml`.
- **Portée** : le test est une garde du contrat ; l'échec n'indique pas un défaut fonctionnel des routes. Aucun correctif n'a été appliqué (interdit par le périmètre de l'audit).
- **Conséquence** : même avec la facturation de la CI réglée, la CI échouerait sur ce test (et sur `gofmt`).

## 4. Test ignoré
`internal/gateway` — `TestStaticSPAServesRealWeb` : `t.Skip("web/index.html not found")` (`internal/gateway/gateway_test.go:634–637`). Le test dépend d'un fichier `web/index.html` absent du dépôt ; **il ne vérifie donc rien dans cette configuration** (statut UNVERIFIED pour ce comportement).

## 5. Fichiers Go non conformes à `gofmt` (contenu commité)
`cmd/identity-service/main.go`, `cmd/order-service/main.go`, `cmd/payment-service/main.go`, `infrastructure/postgres/auth_sessions.go`, `infrastructure/postgres/integration/payouts_test.go`, `infrastructure/postgres/integration/restaurants_test.go`, `infrastructure/postgres/restaurants.go`, `internal/api/whatsapp_handler.go`, `internal/application/automation/service_test.go`, `internal/application/botguard/botguard_test.go`, `internal/application/conversation/automation_chat_test.go`, `internal/application/conversation/processor.go`, `internal/application/payment/food_refunds_test.go`, `internal/application/payouts/service_test.go`, `internal/application/procurement/supplier.go`, `internal/domain/food_test.go`, `internal/domain/listing_image_test.go`.
(Méthode : `git show <commit>:<fichier> | gofmt -l` pour éviter les artefacts de fins de ligne CRLF du worktree Windows — `core.autocrlf=true`.)

## 6. Résultats par paquet de test (tests et sous-tests)
| Paquet | Réussis | Échecs | Ignorés |
|---|---|---|---|
| `api/openapi` | 0 | **1** | 0 |
| `infrastructure/postgres` | 1 | 0 | 0 |
| `infrastructure/postgres/integration` | 222 | 0 | 0 |
| `infrastructure/prometheus` | 1 | 0 | 0 |
| `internal/api` | 315 | 0 | 0 |
| `internal/application` | 67 | 0 | 0 |
| `internal/application/adminmanage` | 8 | 0 | 0 |
| `internal/application/ai` | 81 | 0 | 0 |
| `internal/application/automation` | 6 | 0 | 0 |
| `internal/application/botguard` | 5 | 0 | 0 |
| `internal/application/commerce` | 146 | 0 | 0 |
| `internal/application/conversation` | 159 | 0 | 0 |
| `internal/application/delivery` | 15 | 0 | 0 |
| `internal/application/exchangerate` | 2 | 0 | 0 |
| `internal/application/identity` | 19 | 0 | 0 |
| `internal/application/memory` | 4 | 0 | 0 |
| `internal/application/missionexec` | 75 | 0 | 0 |
| `internal/application/missionplanning` | 7 | 0 | 0 |
| `internal/application/negotiation` | 17 | 0 | 0 |
| `internal/application/payment` | 75 | 0 | 0 |
| `internal/application/payouts` | 2 | 0 | 0 |
| `internal/application/provider` | 32 | 0 | 0 |
| `internal/application/publishing` | 3 | 0 | 0 |
| `internal/application/reservations` | 13 | 0 | 0 |
| `internal/application/sellerorders` | 1 | 0 | 0 |
| `internal/application/traffic` | 9 | 0 | 0 |
| `internal/application/vertical` | 39 | 0 | 0 |
| `internal/application/whatsapp` | 34 | 0 | 0 |
| `internal/domain` | 494 | 0 | 0 |
| `internal/gateway` | 39 | 0 | 1 |
| `internal/infrastructure/ai/anthropic` | 22 | 0 | 0 |
| `internal/infrastructure/ai/failover` | 5 | 0 | 0 |
| `internal/infrastructure/ai/gemini` | 7 | 0 | 0 |
| `internal/infrastructure/audit` | 1 | 0 | 0 |
| `internal/infrastructure/google` | 3 | 0 | 0 |
| `internal/infrastructure/payment` | 7 | 0 | 0 |
| `internal/infrastructure/payment/chatclient` | 1 | 0 | 0 |
| `internal/infrastructure/payment/saspay` | 8 | 0 | 0 |
| `internal/infrastructure/payment/stripe` | 6 | 0 | 0 |
| `internal/infrastructure/whatsapp` | 21 | 0 | 0 |
| `internal/search` | 12 | 0 | 0 |
| `internal/search/application` | 29 | 0 | 0 |
| `internal/search/infrastructure/opensearch` | 67 | 0 | 0 |
| `internal/search/projection` | 41 | 0 | 0 |
| `packages/auth` | 15 | 0 | 0 |
| `packages/common` | 5 | 0 | 0 |
| `packages/observability` | 4 | 0 | 0 |

40 autres paquets (dont tous les `cmd/…`) n'ont **aucun fichier de test** (`[no test files]`) : les points d'entrée et le câblage des services ne sont couverts par aucun test unitaire. CONFIRMED.

## 7. Ce que les tests prouvent — et ne prouvent pas
- **Prouvé** : la logique de domaine, de commerce (runtime d'actions, idempotence, confirmation côté `commerce`), de paiement, de WhatsApp (signature, entrées), de recherche et de persistance (222 tests d'intégration sur schéma complet) se comporte comme ses tests l'attendent au commit de production, sur PostgreSQL 18.
- **Non prouvé** : (1) la confirmation « oui » du chat n'est **pas** testée contre un changement de prix entre invite et approbation (aucun test de ce scénario n'a été identifié ; recherche non exhaustive : UNVERIFIED) ; (2) le câblage des services (`cmd/*`) n'a aucun test ; (3) le comportement sur PostgreSQL 16 ; (4) OpenSearch réel ; (5) tout ce qui dépend de la production, des fournisseurs et des secrets ; (6) le rendu navigateur réel du site de production.
- Les tests passés ne remplacent pas la CI : celle-ci n'a **pas** tourné pour `fab02c3` (R-01).

## 8. Nettoyage
Cluster PostgreSQL jetable arrêté ; base `audit_gate0bis_test…` supprimée avec lui (dossier de données temporaire non conservé comme preuve) ; jonction `node_modules` retirée ; worktree d'audit propre hors `docs/COMMERCE_INTELLIGENCE/` (`git status --short` = `?? docs/COMMERCE_INTELLIGENCE/`).
