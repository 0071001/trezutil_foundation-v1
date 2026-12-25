# Instructions d'exécution — Claude Code

## Mission
Implémenter progressivement les capacités Commerce Intelligence dans le dépôt existant, sans régression, sans duplication de domaines et sans modifier la production. Le présent dossier est une spécification; le code existant et les tests sont la source de vérité sur l'état actuel.


## Référentiel V2 obligatoire
Avant tout audit, lire `00_MASTER_PRODUCT_VISION.md`, `TRACEABILITY_MATRIX.md`, `DOMAIN_MODEL.md`, `INTENT_AND_OPERATION_CONTRACTS.md`, `ENTITLEMENTS_CREDITS_PERMISSIONS.md`, `CHANNEL_JOURNEYS.md`, `OFFLINE_AND_SYNC.md`, `VOICE_ASSISTANT_AND_PRIVACY.md`, `ACCEPTANCE_TESTS.md`, `OPEN_DECISIONS.md` et `IMPLEMENTATION_GATES.md`.

**Priorité absolue:** Gate 0 est un audit seul. Ne commencer aucune implémentation avant livraison de l'audit, de la cartographie existant→cible et des risques, puis validation humaine explicite. La matrice de traçabilité et les scénarios d'acceptation sont obligatoires pour chaque tranche. Les décisions OPEN ne doivent jamais être inventées ou tranchées silencieusement par l'agent.

## Phase 0 — sécurité et cadrage obligatoires
1. Lire README racine, AGENTS.md, CONTRIBUTING, docs existantes, PRODUCT_SPEC, ARCHITECTURE, API_CONTRACT, DOMAIN_MODEL, EVENTS, SECURITY, ENGINEERING et ADR pertinents.
2. Confirmer branche active, état Git, derniers commits, arborescence, conventions, CI, environnements et commandes de tests.
3. Cartographier les modules existants: identity/org, catalog/listings, inventory, orders, payments, credits, conversations, AI, missions, audit, notifications, integrations.
4. Rechercher les modèles, migrations, routes, handlers, services, repositories, événements et tests déjà présents pour chaque capacité.
5. Produire `docs/COMMERCE_INTELLIGENCE/AUDIT.md` avec: existant réutilisable, lacunes prouvées, doublons à éviter, risques, fichiers touchés envisagés, migrations actuelles et commandes de validation.
6. Ne pas supposer le prochain numéro de migration. Lister les migrations sur la branche et vérifier la dernière appliquée dans le mécanisme du projet.
7. Ne jamais exécuter une migration sur la production, ne jamais modifier secrets, données réelles, déploiement ou infrastructure sans demande explicite.

## Règles d'architecture
- Respecter le style du dépôt (langage, couches, conventions, erreurs, validation, logging, transactions).
- Réutiliser les agrégats et services existants. Pas de second catalogue, inventaire, payment ledger, identity ou credits wallet.
- Les LLM sont derrière une interface fournisseur; sorties structurées, validées et versionnées.
- Le LLM n'accède jamais directement à la base ni aux secrets et n'appelle pas une mutation non autorisée.
- Les services métier déterministes vérifient toujours tenant/org, acteur, rôle, permission, état, quota et idempotence.
- Les opérations financières et engagements demandent confirmation; la confirmation doit être liée à un payload/hash ou à une version d'intention, avec expiration et prévention du rejeu.
- Montants en unités monétaires mineures entières; quantités décimales en NUMERIC avec précision définie. Ne pas utiliser float pour l'argent.
- Stock par ledger immuable; corrections par mouvements inverses, pas par suppression ni écrasement silencieux.
- Événements transactionnels via outbox si le projet l'utilise; handlers idempotents.
- Toute donnée métier est tenant-scoped et auditée.
- Aucun secret, token, donnée personnelle ou audio brut dans les logs ordinaires.

## Cycle de travail par tâche
1. Lire les spécifications et inspecter le code ciblé.
2. Écrire un mini plan et la liste des fichiers qui seront modifiés.
3. Implémenter une tranche verticale limitée.
4. Ajouter tests unitaires, intégration, API et migration si nécessaire.
5. Exécuter formatters, linters, tests ciblés puis suite pertinente.
6. Examiner diff, compatibilité, permissions, concurrence, idempotence et observabilité.
7. Mettre à jour docs/API/events et AUDIT.md.
8. Présenter résultats, commandes exécutées, résultats réels, limites et migration/rollback.

## Interdictions
- Pas de refactor global opportuniste.
- Pas de changement de contrat public sans compatibilité/versioning.
- Pas de nouvelle dépendance majeure sans justification.
- Pas de faux succès lorsqu'un service externe est indisponible.
- Pas de données ou exemples de test dans la base réelle.
- Pas de déploiement automatique ni merge dans main.
- Ne pas coder une fonctionnalité simplement parce qu'elle est dans la roadmap si les dépendances existantes ne sont pas comprises.

## Première tranche autorisée
Après audit validé: Product Intelligence & Resolution en lecture/résolution et préparation d'une opération, sans création de vente ferme ni mutation de stock. Définir les API et modèle additionnel uniquement après avoir confirmé ce qui existe.

## Definition of Done
- Tests pertinents passent; résultat exact reporté.
- Aucun test existant supprimé pour masquer un échec.
- Migration additive, réversible si le cadre du projet le permet, et testée.
- Permissions, isolation tenant, idempotence, audit et erreurs couverts.
- API documentée et rétrocompatible.
- Diff limité et expliqué.
- Pas de déploiement production.
