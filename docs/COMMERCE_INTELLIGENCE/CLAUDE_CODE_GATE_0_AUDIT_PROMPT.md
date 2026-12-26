# Claude Code — Mission Gate 0: Audit technique complet de Trezutil
Version 1.0 | À exécuter depuis la racine du dépôt local

## Mission
Réaliser un audit technique et fonctionnel **en lecture seule** du dépôt Trezutil afin de préparer la mise en œuvre du référentiel `docs/COMMERCE_INTELLIGENCE/`. Le but n'est pas de commencer le développement, mais d'établir exactement ce qui existe, ce qui fonctionne, ce qui est incomplet, ce qui manque et ce qui doit être réutilisé.

## Références obligatoires
Lire avant toute analyse:
- `README.md`
- `docs/PRODUCT_SPEC.md`
- `docs/ARCHITECTURE.md`
- tous les documents sous `docs/COMMERCE_INTELLIGENCE/`, notamment `00_MASTER_PRODUCT_VISION.md`, `TRACEABILITY_MATRIX.md`, `DOMAIN_MODEL.md`, `INTENT_AND_OPERATION_CONTRACTS.md`, `ENTITLEMENTS_CREDITS_PERMISSIONS.md`, `CHANNEL_JOURNEYS.md`, `OFFLINE_AND_SYNC.md`, `VOICE_ASSISTANT_AND_PRIVACY.md`, `ACCEPTANCE_TESTS.md`, `OPEN_DECISIONS.md` et `IMPLEMENTATION_GATES.md`.
- toutes les instructions de dépôt: `AGENTS.md`, `CLAUDE.md`, CONTRIBUTING, ADR, docs API/domain/security/deployment, lorsqu'elles existent.

## Limite absolue: audit seul
Pendant cette mission:
- Ne modifier aucun fichier existant.
- Ne créer aucune migration, route, table, service, composant, test ou configuration applicative.
- Ne lancer aucune commande contre un environnement de production.
- Ne pas lire, afficher, copier ou exposer des secrets (.env, clés, tokens, certificats, credentials). Vérifier seulement la présence/absence et la forme des fichiers d'exemple sans révéler de valeurs.
- Ne pas exécuter de déploiement, migration, seed, webhook réel, paiement réel ou action destructive.
- Ne pas installer de dépendance et ne pas mettre à jour les lockfiles.
- Ne pas fusionner, rebaser, pousser ni changer de branche.
- Ne pas supposer qu'un fichier présent signifie que la fonctionnalité est active ou déployée.
- Ne pas inventer l'état de la production. Distinguer explicitement code local, branches Git, CI, staging documenté et production connue.
- Si une commande peut modifier des données ou contacter un service réel, ne pas l'exécuter.

## Étape 1 — état initial et cartographie
1. Afficher branche courante, HEAD, statut Git, remotes et derniers commits.
2. Vérifier que le worktree est propre. Si des changements préexistants existent, ne pas les modifier et les décrire sans révéler de contenu sensible.
3. Identifier les instructions Claude/agents et les conventions du projet.
4. Cartographier le dépôt: langages, modules, entrypoints, services, clients, packages, OpenAPI/protobuf, migrations, tests, CI, conteneurs, observabilité, scripts.
5. Relever les versions déclarées (Go, Node, DB, runtime) et les commandes de test/lint/build sans les lancer si elles impliquent un service ou une modification.

## Étape 2 — architecture et qualité
Inspecter les frontières de modules et les dépendances réelles. Comparer avec `docs/ARCHITECTURE.md`:
- modular monolith vs services réellement déployables;
- PostgreSQL, Redis, OpenSearch, Kafka, stockage média: dépendances déclarées, implémentées, utilisées ou seulement documentées;
- séparation canal/conversation/IA/domaine/intégrations;
- provider adapters (IA, WhatsApp, paiement, livraison);
- outbox/events, idempotence, retry, webhook verification, correlation IDs;
- auth, tenant isolation, RBAC/permissions, audit, rate limits;
- logs, metrics, tracing, alerting et health/readiness.
Pour chaque élément, donner preuves concrètes: chemins, symboles, lignes, tests ou configuration.

## Étape 3 — inventaire des domaines métier
Inspecter code, migrations, contrats et tests existants pour:
1. Identity, users, organizations, memberships, roles, permissions.
2. Supplier/seller profiles, establishments, terminals, cash sessions.
3. Catalog/listings, categories, brands, variants/SKU, barcodes, aliases.
4. Inventory, stock ledger/movements, reservations, availability.
5. Orders, reservations/bookings, sales si distinctes.
6. Payments, refunds, allocations, cash, Mobile Money, currencies.
7. Credits, ledger, packages, subscriptions, entitlements, quotas.
8. Conversations, WhatsApp inbound/outbound, webhook dedupe, human handoff.
9. AI provider gateway, tools, intent parsing, plans, operation/missions engine.
10. Voice/STT/TTS/realtime and mobile/web voice capabilities.
11. Supplier reporting/analytics, procurement, expenses, receivables/payables.
12. Search/discovery, comparison, trust/verification, negotiation, fulfilment/logistics.
13. Offline/local persistence/sync/conflict resolution.
14. Admin, moderation, notifications, automation/n8n.
Pour chaque domaine, noter: tables/migrations, packages, endpoints, events, UI/channel, tests, dépendances et état de maturité.

## Étape 4 — audit des migrations et contrats
- Lister toutes les migrations dans l'ordre exact; repérer trous, doublons, migrations en attente, migrations retirées/gelées et conventions.
- Ne pas exécuter de migration.
- Identifier les tables et contraintes réelles, clés tenant, index, FK, enums, stratégie rollback.
- Identifier les routes REST dans OpenAPI et les routes réellement enregistrées.
- Comparer contrats OpenAPI/protobuf avec handlers et tests.
- Identifier les événements, versioning, outbox et consommateurs.
- Ne pas proposer de numéro de migration avant inventaire complet.

## Étape 5 — tests et état de validation
- Inventorier tests unitaires, intégration, E2E, fixtures, mocks, emulators.
- Examiner CI workflows et commandes réellement exécutées dans les dernières runs disponibles.
- Si les tests locaux sont sûrs et sans effets externes, proposer les commandes; ne les exécuter qu'après confirmation que les dépendances sont isolées et qu'aucun environnement réel n'est ciblé.
- Séparer clairement: test présent, test exécuté, test réussi, couverture inconnue.

## Étape 6 — comparaison au référentiel cible
Utiliser `TRACEABILITY_MATRIX.md` et `ACCEPTANCE_TESTS.md`.
Pour chaque exigence, classer:
- **EXISTS_AND_TESTED**: présent et preuve de test réussi.
- **EXISTS_NOT_VERIFIED**: code présent, mais comportement non prouvé.
- **PARTIAL**: couverture incomplète.
- **MISSING**: absent après recherche documentée.
- **CONFLICT**: l'existant contredit une décision produit.
- **UNKNOWN**: preuve insuffisante.
Ne jamais classer EXISTS_AND_TESTED sur la seule présence d'un fichier.
Identifier explicitement les duplications possibles et le code à réutiliser.

## Livrables obligatoires
Créer uniquement ces fichiers de rapport dans `docs/COMMERCE_INTELLIGENCE/AUDIT/`:
1. `AUDIT.md`
   - résumé exécutif;
   - périmètre et limites;
   - architecture réellement constatée;
   - état des domaines;
   - risques critiques/élevés/moyens/faibles;
   - conclusions et recommandations.
2. `EXISTING_TO_TARGET_MAP.md`
   - matrice décision/exigence → code/table/API/event/UI/test existant;
   - chemins précis et lignes/symboles;
   - état selon la taxonomie ci-dessus;
   - réutilisation recommandée, sans changement.
3. `GAPS_AND_RISKS.md`
   - gaps fonctionnels/techniques/sécurité/opérations;
   - conflits avec les décisions;
   - dépendances et décisions OPEN bloquantes;
   - risques d'implémentation et questions à arbitrer.
4. `COMMANDS_AND_EVIDENCE.md`
   - commandes de lecture exécutées;
   - tests/CI consultés et résultats disponibles;
   - commandes non exécutées et raison;
   - références aux commits/branches et date de l'audit.
5. `PROPOSED_IMPLEMENTATION_SEQUENCE.md`
   - tranches proposées selon les Gates;
   - prérequis, fichiers probables à toucher (après validation seulement);
   - tests et critères de sortie;
   - aucune modification de code.

Les seuls fichiers autorisés à être créés/modifiés sont ces cinq rapports dans le sous-dossier AUDIT. Si les instructions du dépôt interdisent même ces rapports, s'arrêter et signaler le conflit.

## Qualité des preuves
- Chaque affirmation technique doit pointer vers chemin + symbole/ligne, contrat ou résultat CI.
- Distinguer preuve directe, déclaration documentaire et hypothèse.
- Les informations sensibles ne doivent jamais être copiées dans les rapports.
- Inclure les limites de l'audit et les zones non accessibles.
- Pas de chiffres de couverture, nombre de routes ou migrations sans comptage vérifiable.

## Arrêt obligatoire
À la fin, ne pas coder. Ne pas créer de PR, ne pas merger, ne pas déployer. Présenter les cinq rapports, le résumé des risques et les questions ouvertes. Attendre une validation explicite du propriétaire produit avant Gate 1.
