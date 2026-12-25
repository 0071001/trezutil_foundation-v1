# Plan de livraison et critères d'acceptation

## Séquence proposée
### Gate 0 — audit
Livrable: AUDIT.md, cartographie des domaines, migrations, API, événements, tests, écarts et risques. Aucune nouvelle migration avant ce gate.

### Gate 1 — Product Intelligence Foundation
Résolution catalogue existant, variantes, attributs, alias, désambiguïsation, API interne, préparation d'une ligne de brouillon. Pas de vente ferme ni de décrément de stock dans cette première tranche.

### Gate 2 — Smart Units
Modèle de conversions versionnées et calibrations; ledger existant réutilisé; POS vend par unités multiples; snapshot historique; tests concurrence/idempotence.

### Gate 3 — Intent-to-Action
Intention structurée, plans typés, capability registry, policy, confirmation liée au payload, journal d'exécution et crédits si action facturable.

### Gate 4 — Voice asynchrone
Notes vocales, transcription, extraction, résolution produit, brouillon, clarification et confirmation. Commencer en français, puis évaluer Lingala/Swahili.

### Gate 5 — Supplier OS integration
Canaux consolidés, ventes physiques et digitales, paiements partiels, caisse, inventaire et droits plugins selon les domaines existants.

### Gate 6 — Commerce Network
Recherche multi-fournisseurs, comparaison, vérification, négociation, réservation/commande et coordination fulfillment.

## Critères transversaux
- Tenant isolation et permissions testées.
- Idempotence sur commandes, paiements, stock, crédits et événements.
- Concurrence testée sur dernier stock disponible.
- Audit trail et correlation_id présents.
- Montants sans float; conversion de devises tracée.
- API rétrocompatible ou versionnée.
- États asynchrones explicites.
- UX demande clarification plutôt que deviner.
- WhatsApp/Web/Mobile utilisent le même service métier.
- Aucun résultat externe présenté comme confirmé sans preuve d'exécution.

## Métriques produit
Product resolution: exact-match precision, ambiguity rate, correction rate, no-match rate.
Smart Units: conversion variance, stock reconciliation variance, oversell rate, correction rate.
Voice: extraction precision per language, false-action rate, clarification rate, latency.
Intent-to-Action: completion rate, partial failure rate, confirmation abandonment, duplicate action rate, cost per successful action.
Supplier OS: active merchants, weekly recorded sales, stock accuracy, repeat usage, channel mix.
Commerce Network: search-to-qualified-offer, negotiation completion, order conversion, fulfillment reliability.

## Livrables de chaque phase
- Design/ADR si décision structurante.
- Migration additive et stratégie rollback.
- API/events contracts.
- Implémentation Go/domain service suivant le dépôt.
- UI et adaptateurs canal concernés.
- Tests automatisés.
- Runbook et documentation actualisée.
- Rapport de validation et limites connues.

## Règle de livraison
Une phase n'est pas « terminée » sur la seule base du code compilé. Elle est terminée lorsque les critères d'acceptation, tests, observabilité, permissions, migration et documentation sont validés. Pas de déploiement production sans validation explicite.
