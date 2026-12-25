# Trezutil — Master Product Vision & Non-negotiable Decisions
Version 2.0 | Statut: référentiel cible consolidé | 2026-12-25

## 1. Rôle de ce document
Ce document est la source de vérité produit pour les spécifications Commerce Intelligence. Il complète, sans effacer, `docs/PRODUCT_SPEC.md`, `docs/ARCHITECTURE.md` et les documents V1 de `docs/COMMERCE_INTELLIGENCE/`. En cas de contradiction, ne pas choisir silencieusement: inscrire la divergence dans `OPEN_DECISIONS.md` et demander arbitrage.

## 2. Catégorie et promesse
**Catégorie:** Intent-to-Commerce Infrastructure / Commerce OS.  
**Promesse:** transformer une intention exprimée simplement en une opération commerciale comprise, vérifiée, autorisée, exécutée et traçable.

Trezutil n'est pas:
- un catalogue public comme expérience par défaut;
- une simple marketplace ou un site de petites annonces;
- un chatbot générique;
- un tableau de bord SaaS qui oblige l'utilisateur à apprendre des modules;
- une solution limitée à l'immobilier.

Formulation de positionnement de travail: **« Trezutil — l'infrastructure qui transforme les intentions en opérations commerciales. »**

## 3. Principes produit non négociables
1. **Intent first:** l'utilisateur décrit ce qu'il veut acheter, vendre, trouver, organiser ou faire réaliser; le système comprend le résultat attendu.
2. **Simple à l'entrée, puissant à l'exécution:** l'utilisateur n'a pas à connaître les modules, formulaires ou workflows internes. Des actions directes restent possibles lorsqu'elles sont plus rapides (ex. scan code-barres au POS).
3. **Credits power action, not conversation:** la conversation ordinaire n'est pas l'unité de monétisation. Les crédits concernent des actions à valeur et coût mesurables (recherche enrichie, comparaison, vérification, orchestration, mission ou action premium). Les règles de prix et quotas restent à arbitrer.
4. **WhatsApp est une interface principale**, côté acheteur comme fournisseur; Web et Mobile sont des interfaces complémentaires reposant sur les mêmes services métier.
5. **Un seul moteur métier partagé** entre WhatsApp, Web, Mobile et POS. Les canaux ne possèdent pas leurs propres règles commerciales.
6. **L'IA interprète, les services déterministes décident et exécutent.** Le LLM ne reçoit jamais un accès direct d'écriture à la base.
7. **Pas de fausse exécution:** si une capacité, intégration, donnée ou autorisation manque, le système l'indique et propose une alternative réelle.
8. **Confirmation proportionnée au risque:** recherche et comparaison peuvent commencer sans engagement; commande ferme, paiement, remboursement, réservation engageante et autre engagement financier exigent confirmation explicite.
9. **Traçabilité:** toute opération significative conserve acteur, organisation, origine, état, horodatage, résultat et référence de corrélation.
10. **Réutilisation avant création:** identity, organizations, catalog/listings, inventory, orders, payments, credits, conversations, missions, audit et integrations existants doivent être audités avant tout nouveau domaine.
11. **RDC d'abord:** USD/CDF, Mobile Money, langues et pratiques locales, connectivité intermittente, unités de vente locales et commerce informel doivent être traités comme des exigences de conception, pas des ajouts tardifs.
12. **Ouverture progressive:** Kinshasa est le premier marché opérationnel; l'architecture ne doit pas enfermer le produit dans une seule ville ou un seul vertical.

## 4. Deux faces complémentaires du produit
### 4.1 Supplier OS
Système d'exploitation de l'activité du fournisseur, utile même si aucune vente ne provient du réseau Trezutil. Il unifie les ventes du magasin physique, Trezutil, WhatsApp, téléphone, réseaux sociaux et saisies manuelles dans une source de vérité organisationnelle.

### 4.2 Commerce Network
Réseau de découverte et d'exécution entre acheteurs, vendeurs, prestataires, organisateurs et acteurs logistiques: comprendre, rechercher, comparer, vérifier, négocier, réserver/commander, payer lorsque nécessaire et suivre l'exécution.

Ces deux faces partagent identité, organisations, catalogue, conversations, confiance, opérations, paiements, notifications et audit. Elles ne doivent pas devenir deux produits techniques indépendants.

## 5. Expérience et identité
- Direction visuelle retenue: **Natural & Intelligent**.
- Interface de départ conversationnelle, proche des interfaces de chat modernes.
- Question d'entrée: « Qu'est-ce que tu souhaites acheter, vendre ou faire réaliser ? »
- Pas de grille catalogue publique par défaut; suggestions commerciales discrètes; les produits/services apparaissent en réponse à un besoin ou dans un contexte fournisseur explicite.
- Résultats: synthèse conversationnelle et comparateur lisible.
- Navigation de référence: conversations, vue d'ensemble, opérations, négociations, achats et commandes, fournisseurs, automatisations, vérifications et confiance, alertes, historique, profils et paramètres.
- Les opérations complexes peuvent être visualisées comme un flux avec étapes, événements et possibilités d'intervention, pause, reprise ou arrêt, selon leurs capacités réelles.
- Palette de référence: navy/bleu/ice/mint, corail avec parcimonie; pas de dégradés ni de cartes/pastilles génériques décoratives.

## 6. Frontières IA / moteur métier
Le pipeline conceptuel est:
1. réception d'une entrée (texte, voix, image, lien ou action UI);
2. compréhension de l'intention et extraction de faits candidats;
3. résolution des entités (produit, variante, unité, lieu, acteur, quantité);
4. vérification du contexte, de la confiance et des données manquantes;
5. construction d'un plan d'opération structuré;
6. vérification serveur des permissions, entitlements, quotas, règles métier et risques;
7. clarification ou confirmation utilisateur si nécessaire;
8. exécution par les services métier autorisés;
9. émission d'événements et mise à jour des projections;
10. compte rendu vérifiable et historique.

Le LLM peut proposer une interprétation ou un plan; seul le backend valide les identifiants, états, prix, disponibilités, montants, autorisations et transitions. Une confirmation doit être liée à la version exacte du payload proposé et expirer; toute modification du payload invalide la confirmation précédente.

## 7. Règles de périmètre
- Les fonctionnalités déjà existantes ne sont pas réimplémentées parce qu'elles sont décrites ici.
- Les noms d'API, schémas, tables et événements de ce dossier sont des contrats cibles/propositions tant que l'audit du dépôt ne les a pas confirmés.
- Le code, migrations, tests et contrats présents dans la branche cible constituent la réalité technique.
- Les choix marqués **OPEN** ne doivent pas être codés par défaut.
- La présente documentation n'autorise pas l'accès ni la modification de la production.

## 8. Documents de référence
Lire dans cet ordre:
1. `README.md` — index du dossier;
2. présent document — vision, décisions et vocabulaire;
3. `TRACEABILITY_MATRIX.md` — lien décision/spec/test;
4. `DOMAIN_MODEL.md` — concepts et invariants;
5. `INTENT_AND_OPERATION_CONTRACTS.md` — exécution;
6. `ENTITLEMENTS_CREDITS_PERMISSIONS.md` — accès et monétisation;
7. `CHANNEL_JOURNEYS.md` et `OFFLINE_AND_SYNC.md`;
8. spécifications Product Intelligence, Smart Units, Voice, Supplier OS;
9. `ACCEPTANCE_TESTS.md` et `OPEN_DECISIONS.md`;
10. `IMPLEMENTATION_GATES.md` et playbook Claude Code.
