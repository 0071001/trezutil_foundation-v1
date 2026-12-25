# Decision-to-Spec-to-Test Traceability Matrix
Version 2.0 | Critère de complétude documentaire

## 1. Objectif
Chaque décision produit confirmée doit avoir un emplacement documentaire, une règle vérifiable et au moins un scénario d'acceptation. Cette matrice sert à mesurer la couverture, pas à prétendre que le code est déjà conforme.

| ID | Décision / exigence confirmée | Spécification | Tests |
|---|---|---|---|
| TR-001 | Trezutil = Intent-to-Commerce Infrastructure, pas catalogue/chatbot/marketplace générique | 00_MASTER_PRODUCT_VISION, CHANNEL_JOURNEYS | 11, 17 |
| TR-002 | Credits power action, not conversation | ENTITLEMENTS_CREDITS_PERMISSIONS | 25–26 |
| TR-003 | WhatsApp interface principale acheteur et fournisseur; moteur partagé | CHANNEL_JOURNEYS, 00_MASTER_PRODUCT_VISION | 20 |
| TR-004 | IA interprète; backend déterministe exécute | INTENT_AND_OPERATION_CONTRACTS, VOICE_ASSISTANT_AND_PRIVACY | 12–17, 37 |
| TR-005 | Confirmation pour commande ferme/paiement/remboursement/engagement | INTENT_AND_OPERATION_CONTRACTS | 12–14, 37 |
| TR-006 | Supplier OS utile même sans ventes générées par Trezutil | CHANNEL_JOURNEYS, DOMAIN_MODEL | 18, 20 |
| TR-007 | Ventes POS/WhatsApp/téléphone/social/manuel unifiées | DOMAIN_MODEL, CHANNEL_JOURNEYS | 18–23 |
| TR-008 | Order, Sale, Payment, StockMovement distincts | DOMAIN_MODEL | 18–23, 40 |
| TR-009 | Produits stockables/non-stockables/services/variantes | DOMAIN_MODEL, PRODUCT_INTELLIGENCE | 1–5 |
| TR-010 | Résolution Category → Brand → Family → SKU | PRODUCT_INTELLIGENCE, DOMAIN_MODEL | 1–5 |
| TR-011 | Regina/Solis, format et ambiguïté explicitement résolus | PRODUCT_INTELLIGENCE | 1–5 |
| TR-012 | Smart Units: base stock et unités de vente converties | SMART_UNITS, DOMAIN_MODEL | 6–10 |
| TR-013 | Calibration locale et incertitude signalée | SMART_UNITS | 7–8 |
| TR-014 | Conversion versionnée et snapshots historiques | SMART_UNITS, DOMAIN_MODEL | 8–9 |
| TR-015 | Ledger de stock immuable, mouvements inverses | DOMAIN_MODEL, SMART_UNITS | 9–10, 39–40 |
| TR-016 | Voice FR/Lingala/Swahili et code-switching, qualité mesurée | VOICE_ASSISTANT_AND_PRIVACY | 34–37 |
| TR-017 | Push-to-talk V1; wake word limité par OS | VOICE_ASSISTANT_AND_PRIVACY | 36–37 |
| TR-018 | Pas d'écoute/enregistrement caché; consentement visible | VOICE_ASSISTANT_AND_PRIVACY | 36 |
| TR-019 | Core + plugins/bundles; prix non décidés | ENTITLEMENTS_CREDITS_PERMISSIONS, OPEN_DECISIONS | 25–29 |
| TR-020 | Subscription ≠ entitlement ≠ permission | ENTITLEMENTS_CREDITS_PERMISSIONS | 27–29 |
| TR-021 | Annulation d'une source ne retire pas une autre source d'accès | ENTITLEMENTS_CREDITS_PERMISSIONS | 27 |
| TR-022 | Préservation des données après expiration | ENTITLEMENTS_CREDITS_PERMISSIONS | 28 |
| TR-023 | Offline: état local pending, sync idempotent | OFFLINE_AND_SYNC | 30–33 |
| TR-024 | Conflits offline stock/prix jamais silencieux | OFFLINE_AND_SYNC | 32–33 |
| TR-025 | DRC: USD/CDF, Mobile Money, connectivité, unités locales | DOMAIN_MODEL, OFFLINE_AND_SYNC, VOICE_ASSISTANT_AND_PRIVACY | 21–24, 30–35 |
| TR-026 | Une organisation/un établissement V1, extensible | DOMAIN_MODEL, CHANNEL_JOURNEYS | 18, 24 |
| TR-027 | Plugins gérés par Trezutil; dépendances et lifecycle | ENTITLEMENTS_CREDITS_PERMISSIONS | 27–29 |
| TR-028 | Recherche/compare sans confirmation; engagements avec confirmation | INTENT_AND_OPERATION_CONTRACTS, CHANNEL_JOURNEYS | 11–14 |
| TR-029 | Human handoff sur demande, risque, litige ou capacité absente | INTENT_AND_OPERATION_CONTRACTS, CHANNEL_JOURNEYS | 17 |
| TR-030 | Réutiliser les domaines existants; pas de doublon | DOMAIN_MODEL, IMPLEMENTATION_GATES | 16, 38–40 |

## 2. Couverture des documents V1 existants
Les documents V1 restent les spécifications détaillées de sous-domaines:
- `PRODUCT_INTELLIGENCE.md`
- `SMART_UNITS.md`
- `VOICE_INTERACTION.md`
- `INTENT_TO_ACTION.md`
- `SUPPLIER_OS_COMMERCE_NETWORK.md`
- `TARGET_ARCHITECTURE.md`
- `DELIVERY_PLAN.md`

Cette matrice doit être enrichie si une décision confirmée apparaît dans les conversations produit ou lors de l'audit technique.

## 3. Critère d'acceptation documentaire
Un sujet est « documenté » seulement si:
1. décision ou statut (confirmé/ouvert) explicite;
2. règles métier et cas limites décrits;
3. acteurs, permissions et données concernés identifiés;
4. contrats/API/événements ou mention explicite « à mapper après audit »;
5. parcours UX documenté;
6. tests d'acceptation associés;
7. dépendances et risques indiqués;
8. code existant à réutiliser identifié après audit.
