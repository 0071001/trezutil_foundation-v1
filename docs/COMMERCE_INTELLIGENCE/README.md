# Trezutil Commerce Intelligence — dossier de référence

Version: 1.1 | Statut: spécification cible, à confronter au code réel avant implémentation.

## Objet
Ce dossier décrit la cible fonctionnelle et technique pour faire évoluer Trezutil vers une infrastructure Intent-to-Commerce. Il couvre Product Intelligence & Resolution, Smart Units & Flexible Selling, Voice Interaction Engine, Intent-to-Action Engine et leur intégration avec Supplier OS et Commerce Network.

**Ce document n'autorise pas à réécrire l'existant.** Le dépôt, ses migrations, contrats API, services et tests constituent la réalité opérationnelle. Toute divergence doit être documentée avant décision.

## Ordre de lecture
1. [Instructions Claude Code](CLAUDE_CODE_PLAYBOOK.md)
2. [Architecture cible](TARGET_ARCHITECTURE.md)
3. [Product Intelligence](PRODUCT_INTELLIGENCE.md)
4. [Smart Units](SMART_UNITS.md)
5. [Voice Interaction](VOICE_INTERACTION.md)
6. [Intent-to-Action](INTENT_TO_ACTION.md)
7. [Supplier OS et Commerce Network](SUPPLIER_OS_COMMERCE_NETWORK.md)
8. [Plan de livraison et critères](DELIVERY_PLAN.md)

## Principes non négociables
- Trezutil n'est ni un catalogue public, ni une simple marketplace, ni un chatbot générique.
- L'utilisateur exprime une intention; Trezutil la transforme en opération traçable.
- « Credits power action, not conversation » : les crédits facturent les actions de valeur, pas la conversation ordinaire.
- WhatsApp reste une interface principale pour clients et fournisseurs; Web et Mobile utilisent le même moteur métier.
- L'IA interprète et propose; les services déterministes autorisés exécutent.
- Aucune mutation métier directe par le LLM, aucun contournement des permissions.
- Les commandes fermes, paiements, remboursements et engagements financiers exigent une confirmation explicite.
- Toute nouvelle capacité doit réutiliser les domaines existants au lieu de créer un doublon.

## Référentiel V2 — lecture obligatoire
1. [Vision produit et décisions non négociables](00_MASTER_PRODUCT_VISION.md)
2. [Matrice de traçabilité décision → spécification → test](TRACEABILITY_MATRIX.md)
3. [Modèle métier et invariants](DOMAIN_MODEL.md)
4. [Contrats Intent-to-Action et cycle de vie](INTENT_AND_OPERATION_CONTRACTS.md)
5. [Entitlements, permissions, plugins et crédits](ENTITLEMENTS_CREDITS_PERMISSIONS.md)
6. [Parcours WhatsApp, Web, Mobile et POS](CHANNEL_JOURNEYS.md)
7. [Offline et synchronisation](OFFLINE_AND_SYNC.md)
8. [Assistant vocal Trezy et confidentialité](VOICE_ASSISTANT_AND_PRIVACY.md)
9. [Scénarios d'acceptation](ACCEPTANCE_TESTS.md)
10. [Décisions encore ouvertes](OPEN_DECISIONS.md)
11. [Gates d'implémentation](IMPLEMENTATION_GATES.md)

**Règle de complétude:** une décision confirmée n'est considérée comme documentée que si elle est traçable vers une règle, un parcours/contrat et un test. Les points OPEN restent bloquants pour toute implémentation qui les nécessite. Les spécifications V1 ci-dessous gardent les détails propres à chaque sous-domaine.

## Exécution et audit Claude Code

1. [Prompt Gate 0 — audit initial en lecture seule](CLAUDE_CODE_GATE_0_AUDIT_PROMPT.md)
2. [Work order Gate 0 bis — consolidation des preuves et workspace isolé](CLAUDE_CODE_GATE_0_BIS_WORK_ORDER.md)
3. [Ordre de développement complet — activation après validation du Gate 0 bis](CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER.md)

Le Gate 0 bis est la prochaine étape obligatoire. Les rapports initiaux doivent être présents localement et relus intégralement dans le workspace isolé. Ne pas démarrer Gate 1 tant que la revue humaine n'a pas validé la sortie de Gate 0 bis. Après cette validation et l'autorisation explicite du propriétaire, l'ordre de développement complet autorise Claude Code à dérouler tous les gates sans approbation répétitive à chaque tranche, sous réserve des arrêts obligatoires pour les risques majeurs et de l'interdiction de modifier la production.

## Règle de branchement
La branche documentaire `docs/commerce-intelligence-blueprint` est indépendante du code de production. Elle ne doit pas être fusionnée directement dans `main` ou dans la branche de production. Le work order précise comment créer un worktree basé sur le commit de production vérifié et y importer uniquement ce dossier documentaire.
