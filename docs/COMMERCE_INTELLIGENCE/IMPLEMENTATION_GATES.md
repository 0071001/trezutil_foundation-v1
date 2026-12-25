# Implementation Gates — Claude Code Execution Protocol
Version 2.0 | Séquencement et critères d'autorisation

## Gate 0 — Audit seul (autorisé en premier)
Aucun code applicatif ne doit être modifié à cette étape.
1. Vérifier branche, statut Git, derniers commits, structure, README, AGENTS, conventions, CI et environnements.
2. Lire toutes les spécifications produit/architecture/API/domain/events/security/ADR.
3. Cartographier migrations et schémas réellement présents et appliqués; ne pas deviner le prochain numéro.
4. Pour chaque domaine de la matrice: pointer les fichiers, tables, routes, handlers, services, repositories, events et tests existants.
5. Vérifier les capacités existantes de missions/operations, credits, catalog, stock, payments, orders, WhatsApp, auth, org/membership et audit.
6. Identifier la branche déployée et distinguer état de production et état du code de travail; ne jamais se connecter à la production ni y exécuter de mutation.
7. Livrer `AUDIT.md`, `EXISTING_TO_TARGET_MAP.md`, `GAPS_AND_RISKS.md`, commandes réellement exécutées et résultats.
8. Pour chaque écart, classer: existant réutilisable / incomplet / absent / obsolète / inconnu.
**Sortie attendue:** proposition d'ordre des tranches et liste des décisions bloquantes. Arrêt obligatoire pour revue humaine.

## Gate 1 — Product Intelligence en lecture seule
Seulement après validation humaine du Gate 0.
- Résolution de produit/variante/alias et clarification.
- Pas de création de vente ferme, paiement, réservation ou mutation de stock.
- Tests de résolution, ambiguïté, isolation tenant et absence de données inventées.
- API et modèle additionnels uniquement si l'audit prouve qu'ils manquent.

## Gate 2 — Smart Units
Après validation des invariants de catalogue et stock.
- Configurer unités de base/vente, conversion versionnée et calibration.
- POS draft et calcul déterministe.
- Déduction stock seulement via mécanisme autorisé existant, avec ledger et tests concurrence/idempotence.

## Gate 3 — Supplier OS retail tranche verticale
- POS vente physique, caisse, paiements, ventes multi-canaux, rapport simple.
- Distinguer Sale/Order/Payment; intégrer au lieu de dupliquer.
- Démarrer par une organisation/un établissement, membres/terminaux selon capacités réelles.

## Gate 4 — Voice transactionnelle contrôlée
- Transcription/structuration, correction et confirmation.
- Mesures de qualité par langue.
- Aucune action financière sensible par voix seule.
- Provider et rétention après arbitrage des décisions ouvertes.

## Gate 5 — Offline
- Commencer par brouillons/lectures; ensuite vente POS queueable avec idempotence.
- Réconciliation et conflits testés avant activation commerciale.
- Aucun paiement online supposé disponible hors réseau.

## Gate 6 — Plugins, bundles et monétisation
- Implémenter après audit du modèle existant et décisions tarifaires.
- Entitlements calculés côté serveur; préserver données après expiration.
- Credits séparés des permissions et abonnements.

## Gate 7 — Commerce Network enrichi
- Étendre recherche, comparaison, vérification, négociation, réservation, commande et fulfillment en s'appuyant sur le moteur existant.
- Priorités verticales et critères de confiance à arbitrer.

## Règles communes à tous les gates
- Tranches verticales petites; plan de fichiers avant modification.
- Pas de refactor global opportuniste.
- Migrations additives et testées, sans exécution production.
- Permissions tenant-scoped, idempotence, audit, erreurs, observabilité.
- Tests ciblés puis suite pertinente; rapport exact des échecs.
- Diff revu; pas de merge ni déploiement sans demande explicite.
- Tout changement de spécification est accompagné d'une mise à jour de matrice/tests.
