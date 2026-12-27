# Instructions d'exécution — Claude Code

## Mission
Implémenter progressivement les capacités Commerce Intelligence dans le dépôt existant, sans régression, sans duplication de domaines et sans modifier la production. Le présent dossier est une spécification; le code existant et les tests sont la source de vérité sur l'état actuel.

## Référentiel V2 obligatoire
Avant toute analyse, lire `00_MASTER_PRODUCT_VISION.md`, `TRACEABILITY_MATRIX.md`, `DOMAIN_MODEL.md`, `INTENT_AND_OPERATION_CONTRACTS.md`, `ENTITLEMENTS_CREDITS_PERMISSIONS.md`, `CHANNEL_JOURNEYS.md`, `OFFLINE_AND_SYNC.md`, `VOICE_ASSISTANT_AND_PRIVACY.md`, `ACCEPTANCE_TESTS.md`, `OPEN_DECISIONS.md` et `IMPLEMENTATION_GATES.md`.

**Prochaine mission autorisée : Gate 0 bis uniquement.** Suivre [CLAUDE_CODE_GATE_0_BIS_WORK_ORDER.md](CLAUDE_CODE_GATE_0_BIS_WORK_ORDER.md). Le Gate 0 initial ne vaut pas autorisation d'implémenter. Ne pas démarrer Gate 1 avant revue et validation humaines.

Après validation du rapport Gate 0 bis et autorisation explicite du propriétaire, suivre [CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER.md](CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER.md) : le mandat porte sur le programme Commerce Intelligence complet, livré par tranches et sans approbation répétitive à chaque gate. Les arrêts obligatoires et l'interdiction de toucher à la production restent absolus.

## Priorité absolue
Le code de production vérifié, les migrations, contrats API, services et tests sont la réalité opérationnelle. Les documents cibles ne sont pas une autorisation de réécrire l'existant. Toute divergence doit être prouvée et arbitrée.

## Règles d'architecture
- Respecter le style du dépôt (langage, couches, conventions, erreurs, validation, logging, transactions).
- Réutiliser les agrégats et services existants. Pas de second catalogue, inventaire, payment ledger, identity ou credits wallet.
- Les LLM sont derrière une interface fournisseur; sorties structurées, validées et versionnées.
- Le LLM n'accède jamais directement à la base ni aux secrets et n'appelle pas une mutation non autorisée.
- Les services métier déterministes vérifient toujours tenant/org, acteur, rôle, permission, état, quota et idempotence.
- Les opérations financières et engagements demandent confirmation liée au payload exact, avec expiration et prévention du rejeu.
- Montants en unités monétaires mineures entières; quantités décimales en NUMERIC avec précision définie. Ne pas utiliser float pour l'argent.
- Stock par ledger immuable; corrections par mouvements inverses, pas par suppression ni écrasement silencieux.
- Événements transactionnels via outbox si le projet l'utilise; handlers idempotents.
- Toute donnée métier est tenant-scoped et auditée.
- Aucun secret, token, donnée personnelle ou audio brut dans les logs ordinaires.

## Cycle de travail après validation du Gate 0 bis
1. Lire les spécifications et inspecter le code ciblé.
2. Écrire un mini plan et la liste des fichiers qui seront modifiés.
3. Implémenter une tranche verticale limitée.
4. Ajouter tests unitaires, intégration, API et migration si nécessaire.
5. Exécuter formatters, linters, tests ciblés puis suite pertinente.
6. Examiner diff, compatibilité, permissions, concurrence, idempotence et observabilité.
7. Mettre à jour docs/API/events et matrice.
8. Présenter résultats, commandes exécutées, résultats réels, limites et migration/rollback.

## Interdictions
- Pas de refactor global opportuniste.
- Pas de changement de contrat public sans compatibilité/versioning.
- Pas de nouvelle dépendance majeure sans justification.
- Pas de faux succès lorsqu'un service externe est indisponible.
- Pas de données ou exemples de test dans la base réelle.
- Pas de déploiement automatique, merge ou push sans autorisation explicite.
- Pas de décision inventée sur les points OPEN.
- Aucun secret ni donnée réelle ne doit être lu, copié ou exposé dans les rapports.

## Première tranche après validation
Product Intelligence & Resolution en lecture/résolution et préparation d'une opération, sans création de vente ferme ni mutation de stock. Définir les API et modèle additionnel uniquement après avoir confirmé ce qui existe.
