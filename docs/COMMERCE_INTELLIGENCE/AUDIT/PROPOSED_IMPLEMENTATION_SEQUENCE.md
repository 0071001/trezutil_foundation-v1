# PROPOSED_IMPLEMENTATION_SEQUENCE — séquence proposée (non engagée)

> **Provenance.** Rapport nouveau, 2026-12-27, Claude Code (Sonnet 5.5), commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Ne reconstitue pas le Gate 0 initial (introuvable).
> **Statut : proposition pour revue.** Rien ici n'est approuvé ni commencé. Aucun développement ne démarre avant la revue de l'audit et l'approbation globale du propriétaire. Toute estimation de durée est volontairement absente : aucune donnée de vélocité n'a été mesurée dans cet audit.
> Principes repris de `IMPLEMENTATION_GATES.md` : Gate 1 = lecture seule, sans mutation ; chaque gate suivant exige la validation humaine du précédent ; confirmation liée au contenu avant tout gate mutant.

## 0. Prérequis (avant tout gate) — décisions et déblocages, pas du développement produit
| # | Prérequis | Lien | Propriétaire |
|---|---|---|---|
| P-0.1 | Rendre la CI exécutable (facturation GitHub **ou** alternative) | R-01, B-1, D-2 | propriétaire |
| P-0.2 | Fournir (ou autoriser, périmètre défini) l'export lecture seule et expurgé de `schema_migrations`, `usage_policies`, `plans`, `organization_packs` | R-05, R-06, B-2, D-3 | propriétaire |
| P-0.3 | Valider ou corriger ce rapport (revue humaine, notamment la classification de R-02) | D-1 | propriétaire |
| P-0.4 | Décider du statut de la doc d'architecture et du contrat de référence | R-08, R-20, D-4, D-5 | propriétaire |
| P-0.5 | Réconcilier `feature/supplier-redesign` avec la ligne de production (chantier séparé, gelé) | R-07, B-4, D-7 | propriétaire |

## 1. Gate 1 — Product Intelligence en **lecture seule**
**Objet** : ajouter la capacité de résoudre et comparer des produits à partir d'une demande, **sans écrire** en base, sans créer d'objet métier, sans appeler de fournisseur payant.
**Autorisé** : lecture des tables existantes (`listings`, `categories`, `attribute_definitions`, `listing_attributes`), index de recherche existant, génération de réponses sans effet.
**Interdit** : migrations, écritures, création de commande/réservation/paiement, appels d'actions mutantes.
**Prérequis techniques constatés** : l'existant ne contient ni SKU ni marque ni alias (R-09, E-DATA-1) ; le Gate 1 devra donc s'appuyer sur les attributs d'annonces et la recherche OpenSearch actifs et **dire explicitement** ce qui n'est pas résolvable. Livrable de conception à produire *avant* tout code : jeu d'exemples d'acceptation (Regina/Solis, format, ambiguïté, TR-011) et critères de mesure.
**Critères d'entrée** : P-0.1 à P-0.4 traités ; revue humaine du présent audit.
**Critères de sortie** : tests d'acceptation 1–5 de `ACCEPTANCE_TESTS.md` exécutés sur un jeu d'essai ; aucune écriture constatée (test de non-mutation) ; contrat OpenAPI à jour avec test de dérive vert.
**Tests d'acceptation applicables** (`ACCEPTANCE_TESTS.md`, lus en entier) : 1–5 (résolution), 11 (recherche sans confirmation), 38 (isolation entre organisations), plus le test de non-mutation propre au Gate 1. **Décision D-10** requise sur le périmètre (résolution sur l'existant seulement, ou modèle additionnel).

## 2. Gate 1 bis — Liaison de confirmation au contenu (sécurité, **précède tout gate mutant**)
**Objet** : lier l'approbation à un hash/version du payload canonique (acteur, organisation, opération, quantités, montant/devise, objet, expiration, canal), y compris sur le chemin « oui » du chat ; refuser et re-confirmer si le contenu ou le prix a changé.
**Pourquoi un gate séparé** : R-02 (ÉLEVÉE). Ce correctif modifie le comportement des conversations en production.
**Entrée** : validation de la classification de R-02 par le propriétaire (D-1).
**Sortie** : tests d'acceptation de confirmation (12–14, 37) ; test de non-rejeu ; test de changement de prix entre invite et approbation ; aucune régression des tests `processor`/`commerce`.
**Note** : ce gate peut être démarré en parallèle du Gate 1 sans conflit de fichiers *si* le propriétaire l'approuve ; il n'est pas un prérequis du Gate 1 lecture seule.

## 3. Gate 2 — Modèle de données produit et unités (première migration de la série cible)
**Objet** : conception puis introduction de produit/variante/SKU, marques/alias/codes-barres, unités de vente et conversions versionnées (TR-009…TR-014), en **réutilisant** `listings`/`categories`/`inventory_resources` (TR-030) plutôt qu'en doublonnant.
**Entrée** : Gate 1 validé ; décision de modèle monétaire (unité majeure vs mineure, R-13) ; **numérotation de migration attribuée après P-0.2 et P-0.5** (ne pas réutiliser 000063 ; ne pas supposer que 000064 est libre sans vérifier la production).
**Points de vigilance** : quantités fractionnaires (R-09), immuabilité du journal de stock (R-10), schéma `ON DELETE SET NULL` contradictoire à corriger séparément.
**Sortie** : migrations appliquées sur base jetable, tests d'intégration verts, rétrocompatibilité avec les annonces existantes, plan de retour arrière documenté.

## 4. Gate 3 — Ventes, mouvements de stock, finance de caisse (Order / Sale / Payment / StockMovement distincts, TR-007/008/015)
**Entrée** : Gate 2 validé ; permissions par action définies (R-12) ; décisions OPEN_DECISIONS liées au POS/caisse.
**Points de vigilance** : `payments.order_id NOT NULL` (E-DATA-5) ; journal de stock en ajout seul ; idempotence.

## 5. Gate 4 — Entitlements, plugins, crédits de bout en bout (TR-002, 019–022, 027)
**Entrée** : **export de configuration de crédits obtenu** (P-0.2) ; décisions de packaging et de prix (OPEN_DECISIONS) ; modèle d'états d'abonnement à 8 états et politique de grâce.
**Points de vigilance** : ne jamais supprimer de données à l'expiration ; débit atomique et idempotent ; remboursement de crédits sur échec.

## 6. Gate 5 — Hors-ligne et synchronisation (TR-023/024), voix et langues locales (TR-016…018), handoff humain (TR-029)
**Entrée** : décisions produit sur les langues (D-9), le handoff (qui répond, horaires), le stockage local ; évaluation de qualité de transcription avant promesse.
**Points de vigilance** : conflits jamais silencieux ; consentement visible pour le micro.

## 7. Travaux transversaux à planifier (sans gate dédié)
| Sujet | Lié à |
|---|---|
| Mettre à jour `openapi.yaml` pour `/admin/traffic` et `/traffic/collect`, formater les 17 fichiers non conformes, restaurer une CI verte | R-03, R-04 |
| Aligner `ARCHITECTURE.md`/ADR/`API_CONTRACT.md` sur la réalité (ou assumer la cible) | R-08, R-20 |
| Décider du sort des services `cmd/` non déployés et du code Redis mort | R-15 |
| Revue vie privée de l'analytique de trafic | R-17 |
| Audit d'isolation multi-tenant exhaustif et de journalisation de secrets | R-18 |
| Stratégie médias (BYTEA → stockage objet ?) | R-14 |

## 8. Ce que cette séquence ne fait pas
Elle ne choisit pas de dates, d'équipes ni de budgets. Elle ne présume pas que les décisions ouvertes (`OPEN_DECISIONS.md`) iront dans un sens. Elle ne prescrit aucun changement dans `fab02c3` ni en production.
