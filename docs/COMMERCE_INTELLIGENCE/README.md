# Trezutil Commerce Intelligence — dossier de référence

Version: 1.0 | Statut: spécification cible, à confronter au code réel avant implémentation.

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

## Démarrage recommandé
Commencer par un audit réel et Product Intelligence & Resolution. Ne pas développer simultanément tous les domaines. La résolution fiable d'un produit est un prérequis pratique pour la vente vocale, la vente POS et les opérations de stock.
