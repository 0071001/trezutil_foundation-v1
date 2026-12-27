# GAPS_AND_RISKS — écarts, risques et blocages

> **Provenance.** Rapport nouveau, 2026-12-27, Claude Code (Sonnet 5.5), commit `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`. Ne reconstitue pas le Gate 0 initial (introuvable). Aucune donnée de production.
> Gravité : **CRITIQUE** (bloque une étape) · **ÉLEVÉE** · **MOYENNE** · **FAIBLE**. Les preuves sont dans AUDIT.md, REPOSITORY_BASELINE.md et COMMANDS_AND_EVIDENCE.md ; ici le lien est donné par identifiant.

## 1. Risques classés

| ID | Risque | Gravité | Statut de la preuve | Preuve | Bloque |
|---|---|---|---|---|---|
| R-01 | **Aucune validation CI pour le commit de production.** Les runs CI/sécurité de `fab02c3` ont échoué pour cause de facturation GitHub (0 étape exécutée). Dernier succès CI : `main` 4552504, 2026-09-16. Le code en production n'a donc pas été validé automatiquement depuis plus de 3 mois (120 commits). | **CRITIQUE** (processus) | CONFIRMED | E-CI-1…3 | toute livraison suivante ; à lever avant Gate 2 |
| R-02 | **Confirmation non liée au contenu (chat).** « oui » exécute l'action stockée, sans jeton ni hash ; prix relu à l'exécution. Écart avec la cible (§7 INTENT_AND_OPERATION_CONTRACTS). | **ÉLEVÉE** | CONFIRMED (code) ; impact PARTIAL (non exécuté) | E-SEC-1…4 | tout gate **mutant** (Gate 1 bis) ; **pas** le Gate 1 lecture seule |
| R-03 | **Test de contrat OpenAPI en échec** : `GET /admin/traffic` et `POST /traffic/collect` non documentées. Régression apportée par `fab02c3`. | **ÉLEVÉE** | CONFIRMED | E-TEST-2 | CI verte ; Gate 1 si le contrat est un prérequis |
| R-04 | **gofmt échoue sur 17 fichiers** (contenu commité). La CI échouerait même avec la facturation réglée. | MOYENNE | CONFIRMED | E-CI-4 | CI verte |
| R-05 | **Tarification de production inconnue** : `usage_policies`, `plans`, `organization_packs` non semés ; seul un export lecture seule les établirait. | **ÉLEVÉE** | UNKNOWN | E-CRED-1…3 | toute décision de facturation/crédits ; Gate 3+ |
| R-06 | **Migrations appliquées en production inconnues.** Plus haut numéro 000063, mais 54 fichiers, trou 000041–000049 ; `schema_migrations` non lue. | **ÉLEVÉE** | UNKNOWN | E-MIG-1 | numérotation de toute nouvelle migration |
| R-07 | **Collision de numérotation de migrations** : la branche locale `feature/supplier-redesign` contient `000063_staff_mfa.sql` alors que la production a `000063_traffic.sql`, et la branche ne contient pas `fab02c3`. Un déploiement tel quel retirerait l'analytique de trafic et le thème de fin d'année. | **CRITIQUE** pour ce chantier | CONFIRMED | E-GIT-5 | déploiement de cette branche (chantier séparé, gelé sur demande) |
| R-08 | **Documentation d'architecture contredite par le code** (Kafka — y compris ADR 0004 et `EVENTS.md` v1.0 —, Redis, S3/MinIO, outbox généralisé, `/v1`). Risque de conception sur un socle qui n'existe pas (ex. supposer un bus d'événements). | **ÉLEVÉE** (pour la planification) | CONFIRMED | E-ARCH-1…5 | conception des gates 2+ |
| R-09 | **Pas de modèle produit** : ni SKU, variantes, marques, alias, codes-barres, unités de vente. Les exigences Product Intelligence et Smart Units n'ont aucun support de données. | **ÉLEVÉE** (travail, pas un défaut) | CONFIRMED | E-DATA-1 | Gate 2 (conception du modèle) |
| R-10 | **Stock : audit non immuable et schéma contradictoire** (`actor_id NOT NULL … ON DELETE SET NULL`, 3 occurrences) ; quantités entières seulement. | MOYENNE | CONFIRMED | E-DATA-3, E-DATA-4 | tout gate touchant le stock |
| R-11 | **Entitlements absents** ; le cycle de vie d'abonnement a 4 états contre 8 cibles ; pas de grâce. | MOYENNE | CONFIRMED | E-CRED-4 | monétisation par plugins |
| R-12 | **Matrice de permissions par action inexistante** (rôles de plateforme seulement). | MOYENNE | CONFIRMED | E-SEC-6 | fonctions POS/caisse/stock |
| R-13 | **Monnaie hétérogène** (DECIMAL majeur vs BIGINT mineur ; conversion `float64`) : **en conflit avec `DOMAIN_MODEL.md` §7** (« jamais float binaire »). | MOYENNE | CONFIRMED (structure) ; défaillance UNVERIFIED | E-DATA-2 | toute logique de prix/remise |
| R-14 | **Médias dans PostgreSQL (`BYTEA`)** : croissance de base et sauvegardes ; photos jusqu'à 6 Mo. | MOYENNE | CONFIRMED | E-ARCH-4 | passage à l'échelle ; sauvegardes |
| R-15 | **Code mort ou non déployé** : paquet Redis OTP sans importeur ; 7 `cmd/` non déployés ; consommateur d'événements de recherche sans câblage dans `cmd/` ; `whatsapp.NewService` (`internal/application/whatsapp/service.go:24`) sans appel trouvé dans `cmd/conversation-service` (la passerelle et le worker WhatsApp, eux, sont câblés). Confusion sur ce qui est actif. | FAIBLE à MOYENNE | CONFIRMED (recherches) ; effet réel PARTIAL | E-ARCH-1,3,6,7 | clarté, revue |
| R-16 | **Hors-ligne absent ; handoff humain réduit à une réponse de contact** (pas de transfert à un opérateur). | MOYENNE (produit) | CONFIRMED | E-GAP-1,2 | Gates ultérieurs |
| R-17 | **Analytique de trafic : conformité vie privée/consentement non examinée.** Le code annonce un identifiant journalier haché et une purge ; ni le consentement, ni la durée de conservation, ni le texte légal n'ont été vérifiés. | MOYENNE | UNVERIFIED | E-SEC-7 | conformité ; décision propriétaire |
| R-18 | **Isolation multi-tenant exhaustive non démontrée**, limitation de débit non cartographiée, journalisation de secrets non auditée statiquement. | MOYENNE | UNVERIFIED | E-SEC-5 | Gate 1 bis |
| R-19 | **PostgreSQL de test 18.6 vs 16 de production** : écart de version de la plateforme d'audit. | FAIBLE | CONFIRMED (limite) | LOCAL_TEST_RESULTS §1 | interprétation des tests |
| R-20 | **`API_CONTRACT.md` v1.0 divergent** du contrat réel : un lecteur pourrait implémenter contre des routes inexistantes. | MOYENNE | CONFIRMED | E-API-2 | rédaction d'ordres de travail |

## 2. Blocages

| Blocage | Pour quoi | Levée par | Propriétaire de la décision |
|---|---|---|---|
| B-1 CI inopérante (facturation) | Valider tout futur changement | Régler la facturation GitHub **ou** décider d'une CI alternative | Propriétaire |
| B-2 Export expurgé de `usage_policies`/`plans`/`organization_packs` et de `schema_migrations` (lecture seule) | Lever R-05, R-06 | Le propriétaire fournit l'export, ou autorise explicitement un accès lecture seule défini et borné | Propriétaire |
| B-3 Test de contrat OpenAPI en échec | CI verte | Documenter les deux routes (changement de code → hors de cet audit, nécessite approbation) | Propriétaire |
| B-4 Réconciliation de `feature/supplier-redesign` | Tout déploiement d'une branche contenant `000063_staff_mfa.sql` | Rebase sur la ligne de production + renumérotation (travail préservé sur la branche locale `wip/supplier-redesign-rebased-on-traffic`, non vérifié) | Propriétaire (gel demandé) |

## 3. Décisions encore nécessaires (du propriétaire)

| # | Décision | Pourquoi maintenant |
|---|---|---|
| D-1 | Valider ou ajuster la **classification de R-02** (confirmation non liée) et décider si un Gate 1 bis (liaison de confirmation) précède les gates mutants | La séquence en dépend |
| D-2 | **Régler la facturation CI** ou choisir une autre CI | Aucune validation automatique sinon |
| D-3 | **Fournir ou autoriser** l'export lecture seule de la configuration de crédits et de `schema_migrations` | R-05, R-06 sont des UNKNOWN décisifs pour les crédits |
| D-4 | **Statut de la documentation d'architecture** : la corriger pour refléter l'existant, ou décider d'implémenter Kafka/Redis/S3 | R-08 |
| D-5 | **Quel contrat fait foi** : OpenAPI actuel (recommandé, il a un test de dérive) ou `API_CONTRACT.md` v1.0 | R-20 |
| D-6 | Que faire des **7 services `cmd/` non déployés** (supprimer, déployer, ou documenter comme futurs) | R-15 |
| D-7 | **Exemption de revue du chantier fournisseur** (`feature/supplier-redesign`) : moment du rebase/renumérotation | R-07 |
| D-8 | **Décisions produit ouvertes** listées dans `OPEN_DECISIONS.md` (prix des bundles, devise de facturation, durée de grâce, rétention légale, packaging de la voix, etc.) : aucune n'est tranchée par le code | Gates 2+ |
| D-10 | **Périmètre du Gate 1** : le modèle produit (SKU, marque, alias) n'existe pas ; le Gate 1 doit-il (a) résoudre uniquement sur `listings`/attributs existants, sans migration, ou (b) autoriser un modèle additionnel (migration additive, aucune écriture métier) ? `IMPLEMENTATION_GATES` n'autorise le modèle additionnel que si l'audit prouve qu'il manque : **l'audit le prouve** (E-DATA-1), la décision reste au propriétaire | Cadrage du Gate 1 |
| D-9 | **Langues** (lingala/swahili) : évaluation de qualité à décider avant toute promesse | TR-016 |

## 4. Lacunes fonctionnelles par rapport à la cible (synthèse)
Non démontrées par le code : produit/variante/SKU, marques/alias, unités et conversions, vente (Sale) et mouvement de stock (StockMovement), caisse/POS, finance de caisse, entitlements et sources d'accès, quotas, hors-ligne/synchro, handoff humain, STT serveur et langues locales. Le détail par exigence est dans EXISTING_TO_TARGET_MAP.md.

## 5. Ce que ces risques ne disent pas
Ils ne mesurent pas la sécurité d'exploitation (accès VPS, secrets, pare-feu), la conformité légale, ni la charge. Aucun test destructif ni de charge n'a été exécuté.
