# Implementation Gates — Claude Code Execution Protocol
Version 2.1 | Séquencement, preuves et critères d'autorisation

## Gate 0 — Audit initial (réalisé, à consolider)
- Audit en lecture seule du dépôt et cartographie existant → cible.
- Rapports initiaux : `AUDIT.md`, `EXISTING_TO_TARGET_MAP.md`, `GAPS_AND_RISKS.md`, `COMMANDS_AND_EVIDENCE.md`, `PROPOSED_IMPLEMENTATION_SEQUENCE.md`.
- Les rapports sont annoncés comme fichiers locaux non suivis ; leur présence sur GitHub n'est pas présumée.
- Le Gate 0 initial ne constitue pas une validation humaine et ne prouve pas que les tests ont passé.

## Gate 0 bis — Consolidation obligatoire des preuves
**Prochaine étape. Aucun code applicatif ne peut être modifié.**

Suivre intégralement [CLAUDE_CODE_GATE_0_BIS_WORK_ORDER.md](CLAUDE_CODE_GATE_0_BIS_WORK_ORDER.md). En particulier :
- préserver le workspace original et ses changements préexistants ;
- construire un worktree isolé à partir du commit de production exact `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`, après vérification locale ;
- importer uniquement `docs/COMMERCE_INTELLIGENCE/` depuis la branche documentaire ;
- copier et lire intégralement les cinq rapports initiaux ;
- lire intégralement les documents de référence, dont `API_CONTRACT.md` ;
- réconcilier la divergence entre le nombre de migrations déclaré et les migrations réellement présentes/appliquées ;
- vérifier les tests dans un PostgreSQL Docker jetable uniquement si l'isolation est prouvée ;
- qualifier les crédits, le stockage, les services, le CI et la liaison payload-confirmation ;
- produire `GATE_0_BIS_REVIEW.md`, `LOCAL_TEST_RESULTS.md` et `REPOSITORY_BASELINE.md`.

Sortie obligatoire : `READY_FOR_GATE_1_READ_ONLY`, `HOLD — EVIDENCE_INCOMPLETE` ou `HOLD — CRITICAL_SECURITY_BLOCKER`. Arrêt et validation humaine.

## Gate 1 — Product Intelligence en lecture/résolution uniquement
Seulement après validation humaine explicite du Gate 0 bis.
- Résolution de produit, marque, variante/SKU, alias et clarification.
- Recherche et comparaison sans engagement.
- Préparation de brouillon seulement.
- Aucune vente ferme, réservation engageante, paiement, écriture de stock ou mutation financière.
- Tests de résolution, ambiguïté, tenant isolation et absence de données inventées.
- API et modèle additionnels uniquement si l'audit prouve qu'ils manquent.

## Gate 1 bis — Sécurisation de la confirmation avant toute mutation
À réaliser avant toute tranche qui exécute une action engageante affectée par le mécanisme de confirmation.
- Liaison inviolable entre la confirmation et le payload exact (hash/version canonique côté serveur).
- Vérification de l'acteur, tenant, permissions, état métier, expiration, consommation unique et idempotence au moment de l'exécution.
- Tests de modification de payload, replay, expiration, changement de rôle/tenant et retry.
- Aucun déploiement ou activation production sans validation explicite.

## Gate 2 — Smart Units
Après validation des invariants de catalogue, précision et stock.
- Unités de base/vente, conversions versionnées et calibration.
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
