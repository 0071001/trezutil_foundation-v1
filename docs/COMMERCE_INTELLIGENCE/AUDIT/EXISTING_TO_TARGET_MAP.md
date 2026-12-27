# EXISTING_TO_TARGET_MAP — existant → cible (TR-001 à TR-030)

> **Provenance.** Rapport nouveau, 2026-12-27, Claude Code (Sonnet 5.5), commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Ne reconstitue pas le Gate 0 initial (introuvable). Aucune donnée de production.
> Statuts de la carte : **EXISTS_AND_TESTED** (code + test exécuté avec succès dans cet audit) · **EXISTS_NOT_VERIFIED** (code présent, comportement non démontré) · **PARTIAL** · **MISSING** · **CONFLICT** (existant incompatible avec la cible) · **UNKNOWN**.
> Les spécifications cibles n'ont été lues que partiellement (voir AUDIT.md §2) : les exigences sont prises telles que libellées dans `TRACEABILITY_MATRIX.md`. Une exigence dont le document source n'a pas été lu est marquée « spec non lue ».

| ID | Exigence (résumé) | Statut | Preuve (existant) | Écart / remarque |
|---|---|---|---|---|
| TR-001 | Intent-to-Commerce, pas simple catalogue/chatbot | PARTIAL | Runtime d'actions `internal/application/commerce/runtime.go`, flux de conversation `conversation/processor.go`, missions `missionexec/` | Mélange de flux déterministes (regex) et d'IA en lecture seule ; orientation produit non vérifiable par le code (spec 00_MASTER non lue). |
| TR-002 | Les crédits mesurent l'action, pas la conversation | PARTIAL | `commerce/runtime.go:167` (mesure par `ResolvePolicy`), `ai/reply_writer.go:148`, acteurs non authentifiés non mesurés | Tarifs en production : **UNKNOWN** (aucune graine). Conversation ordinaire non bloquée par crédits : non testé de bout en bout. |
| TR-003 | WhatsApp interface principale, moteur partagé | EXISTS_NOT_VERIFIED | `internal/api/whatsapp_handler.go`, `internal/application/conversation`, migrations 000050–000052 | Webhook signé (CONFIRMED par lecture). Comportement réel en production : UNKNOWN. |
| TR-004 | L'IA interprète ; le backend déterministe exécute | EXISTS_AND_TESTED (périmètre lecture) | `internal/domain/ai_intent.go:110` (`AIAcceptedActions` en lecture seule), `runtime.go` impose acteur/tenant | Test de ce périmètre : voir LOCAL_TEST_RESULTS (paquets `domain`, `application/ai`). Les mutations dépendent de flux regex ; leur robustesse linguistique n'est pas auditée. |
| TR-005 | Confirmation pour commande ferme/paiement/remboursement | PARTIAL / **CONFLICT** sur la liaison | Politique `commerce/confirmation.go:24` ; blocage `runtime.go:133` ; jeton vérifié seulement via REST `processor.go:1453` | **Pas de liaison hash/version du payload** (cible §7). Chemin chat « oui » sans jeton (`processor.go:588`). Voir GAPS_AND_RISKS R-02. |
| TR-006 | Supplier OS utile sans ventes Trezutil | PARTIAL | Console vendeur, approvisionnement (`000062_procurement`), commandes vendeur (`000061`), restaurants/food (`000057–58`) | Pas de POS, pas de caisse, pas de finance de caisse. |
| TR-007 | Ventes POS/WhatsApp/téléphone/social/manuel unifiées | MISSING | Aucun objet `Sale` ; canaux : enum `whatsapp, web, mobile, ussd, sms, voice, other` | Seules les commandes en ligne existent. |
| TR-008 | Order, Sale, Payment, StockMovement distincts | PARTIAL / **CONFLICT** | `orders`, `payments` (order_id NOT NULL, 000016:11) existent ; ni Sale ni StockMovement | Un paiement sans commande est impossible dans le schéma actuel. |
| TR-009 | Produits stockables/non stockables/services/variantes | MISSING | Seulement `listings` (+ verticales 000019/000020), `inventory_resources` | Pas d'entité produit/variante. |
| TR-010 | Résolution Category → Brand → Family → SKU | MISSING | `categories` existe ; ni marques, ni familles, ni SKU, ni alias, ni codes-barres | |
| TR-011 | Regina/Solis, format, ambiguïté | MISSING | Aucune table, aucun code de résolution de marque/format trouvé | Recherche de chaînes limitée : UNVERIFIED sur des alias implicites dans le moteur de recherche. |
| TR-012 | Smart Units (stock de base, unités de vente) | MISSING | Quantités entières seulement (`int`, BIGINT) | Les unités fractionnaires/variables ne sont pas représentables. |
| TR-013 | Calibration locale, incertitude signalée | MISSING | Aucun | |
| TR-014 | Conversions versionnées, snapshots historiques | MISSING | Aucun (analogue partiel : `exchange_rates` pour les devises) | |
| TR-015 | Ledger de stock immuable, mouvements inverses | PARTIAL / **CONFLICT** | `inventory_audit` (000010:85) stocke des deltas mais **sans trigger d'ajout seul** ; seuls `payment_ledger`, `usage_ledger`, `credit_grants`, `audit_events` sont immuables (000025, 000056) | `actor_id NOT NULL … ON DELETE SET NULL` incohérent (000010:89,113,132). |
| TR-016 | Voix FR/Lingala/Swahili, qualité mesurée | PARTIAL | `web/frontend/src/voice/VoiceMode.tsx` (dictée navigateur) | Pas de STT serveur ; langues et mesure de qualité : aucune preuve. |
| TR-017 | Push-to-talk V1 ; wake word limité | PARTIAL | Dictée déclenchée par l'utilisateur dans `VoiceMode.tsx` | Comportement exact non testé (UNVERIFIED). |
| TR-018 | Pas d'écoute cachée, consentement visible | EXISTS_NOT_VERIFIED | `getUserMedia` utilisé dans `VoiceMode.tsx` ; Permissions-Policy de la passerelle autorise le micro | Absence d'enregistrement caché : non démontrée par test. |
| TR-019 | Core + plugins/bundles, prix non décidés | PARTIAL | `plans`, `subscriptions`, `organization_packs`/`pack_policies` (000013, 000017) | Modèle « packs » ≠ « plugins/bundles » ; prix indéfinis (OPEN_DECISIONS). |
| TR-020 | Subscription ≠ entitlement ≠ permission | **CONFLICT** | Abonnements, rôles/permissions présents ; **entitlements absents** | Les trois concepts ne sont pas séparés dans le code. |
| TR-021 | Annuler une source ne retire pas une autre source | MISSING | Aucune notion de sources d'entitlement | |
| TR-022 | Données préservées après expiration | UNKNOWN | États `active/pending/canceled/past_due` (`monetization.go:13–16`) | Aucune logique d'expiration/grâce trouvée ; ne jamais supprimer automatiquement : non démontré. |
| TR-023 | Hors-ligne : état local en attente, synchro idempotente | MISSING | Pas de service worker ; manifeste seul | |
| TR-024 | Conflits hors-ligne jamais silencieux | MISSING | | `inventory_resources.version` (verrou optimiste) est un prérequis partiel côté serveur. |
| TR-025 | RDC : USD/CDF, Mobile Money, connectivité, unités locales | PARTIAL | `exchange_rates` (000036), paiements (000016, 000051), WhatsApp via Kapso | Mobile Money réel en production : UNKNOWN ; unités locales : MISSING. |
| TR-026 | Une organisation/un établissement V1, extensible | PARTIAL | Organisations (000003), packs, restaurants (000057) | Établissement/terminal : non modélisé comme tel. |
| TR-027 | Plugins gérés par Trezutil, dépendances, cycle de vie | MISSING | Aucune notion de plugin/dépendance | |
| TR-028 | Recherche/compare sans confirmation ; engagements avec | PARTIAL | `AIAcceptedActions` lecture seule ; politique de confirmation | Comparaison produit à produit : dépend de la couche produit absente. |
| TR-029 | Handoff humain sur demande/risque/litige | PARTIAL | Une demande de parler à une personne est reconnue (`humanRe`, `internal/application/conversation/service_replies.go:47, 64`) et reçoit une réponse avec les coordonnées de contact (`:308`, `contactLine`) | **Pas de transfert à un opérateur** : ni file, ni file d'attente, ni reprise de conversation ; le « handoff » de `API_CONTRACT.md` n'existe pas. |
| TR-030 | Réutiliser les domaines existants, pas de doublon | PARTIAL | Voir domaines réutilisables ci-dessous | Risque de doublon : nouvelle couche produit à côté de `listings`. |

## Décomptes (30 exigences, recomptés ligne à ligne)
Les statuts à double libellé (`PARTIAL / CONFLICT`) sont comptés sous PARTIAL et signalés par ailleurs.

| Statut | Nombre | IDs |
|---|---|---|
| EXISTS_AND_TESTED | 1 | TR-004 (périmètre lecture seule) |
| EXISTS_NOT_VERIFIED | 2 | TR-003, TR-018 |
| PARTIAL | 14 | TR-001, 002, 005, 006, 008, 015, 016, 017, 019, 025, 026, 028, 029, 030 (dont TR-005, 008, 015 avec un point de CONFLICT) |
| CONFLICT | 1 | TR-020 |
| MISSING | 11 | TR-007, 009, 010, 011, 012, 013, 014, 021, 023, 024, 027 |
| UNKNOWN | 1 | TR-022 |
| **Total** | **30** | |

## Domaines existants à réutiliser (TR-030) — à confirmer avant toute conception
| Besoin cible | Existant | État |
|---|---|---|
| Identité, rôles, organisations, memberships | `internal/application/identity`, migrations 000002, 000003, 000026 | EXISTS_NOT_VERIFIED (isolation exhaustive non démontrée) |
| Catalogue/annonces | `listings`, `categories`, `attribute_definitions`, `listing_attributes` (000004, 000019) | Réutilisable comme base ; pas un modèle produit |
| Stock/capacité | `inventory_resources`, réservations (000009, 000010) | Entiers seulement ; audit non immuable |
| Commandes, paiements | `orders`, `payments`, `payment_ledger` (000005, 000016, 000038, 000056) | Solide côté intégrité financière (CONFIRMED par triggers) |
| Actions/idempotence | `commerce/runtime.go`, `commerce_action_journal` (000039) | Réutilisable |
| Crédits | `usage_*`, `credit_*`, `plans`, `subscriptions` (000015, 000017) | Réutilisable ; tarifs UNKNOWN |
| Négociation, approvisionnement, livraison | 000037, 000062, 000053 | Existant, hors périmètre produit/SKU |
| Recherche | `internal/search` + OpenSearch | Actif ; moteur de résolution produit absent |
| Audit | `audit_events` (000025, ajout seul) | Réutilisable |
