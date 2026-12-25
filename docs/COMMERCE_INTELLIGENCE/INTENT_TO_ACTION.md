# Intent-to-Action Engine

## Rôle
Moteur transversal qui transforme une demande en plan d'opérations vérifiable. Ce n'est pas un plugin payant: c'est le noyau d'orchestration du produit.

## États conceptuels
RECEIVED → UNDERSTOOD → NEEDS_CONTEXT / NEEDS_CLARIFICATION → PLANNED → POLICY_CHECKED → AWAITING_CONFIRMATION → EXECUTING → SUCCEEDED / PARTIALLY_SUCCEEDED / FAILED / CANCELLED.

Les états réels doivent suivre les conventions du projet. Les transitions sont explicites et auditables.

## Contrat d'intention
Une intention contient au minimum: identifiant, organisation, acteur, canal, texte/référence source, type d'objectif, entités extraites, contraintes, contexte utilisé, confiance, version du modèle/prompt, date d'expiration et correlation_id.

## Plan d'opération
Chaque étape est typée: capability, entrée validée, sortie attendue, dépendances, préconditions, niveau de risque, besoin de confirmation, timeout, stratégie de retry et clé d'idempotence. Les plans doivent être validés contre un schéma strict avant utilisation.

## Politique d'exécution
- Lecture et recherche: exécution si permissions et quotas autorisent.
- Préparation de brouillon réversible: possible sans engagement externe si policy l'autorise.
- Publication, réservation ferme, commande, paiement, remboursement ou engagement: confirmation explicite.
- Action interdite ou plugin indisponible: expliquer et proposer une alternative réelle.
- Une confirmation porte sur un résumé clair et un payload précis; toute modification du payload invalide la confirmation précédente.

## Séparation des responsabilités
LLM: interprète, classe, propose, explique.
Policy engine: décide si l'acteur peut effectuer l'action.
Capability registry: indique quelles fonctions sont disponibles.
Domain service: valide les règles et exécute.
Audit: conserve qui a demandé, approuvé et exécuté quoi.

## Crédits et abonnements
Les crédits rémunèrent les actions de valeur (recherche approfondie, comparaison, vérification, matching, orchestration coûteuse, etc.) selon un barème explicite. La conversation ordinaire n'est pas facturée en crédits. Une action doit annoncer son coût ou son mode de consommation avant engagement lorsque requis. Pas de débit double en cas de retry; réservation/consommation idempotente. L'accès fonctionnel dépend séparément de l'entitlement, de la permission utilisateur et du quota.

## Résilience
Reprise sur étapes idempotentes; compensation explicite pour les opérations multi-domaines; aucun rollback fictif d'un paiement déjà confirmé. Les opérations partielles sont affichées comme partielles. Chaque exécution doit être consultable dans l'historique.

## Protection contre les injections
Les textes, pièces jointes, messages externes et sorties de modèles sont des données non fiables. Ils ne peuvent pas modifier les règles système, accorder des permissions, révéler secrets ou forcer une action. Les outils sont limités à des capacités déclarées et validées.
