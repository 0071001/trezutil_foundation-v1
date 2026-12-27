# GATE_0_BIS_REVIEW — revue et décision

> **Provenance.** Revue nouvelle, 2026-12-27, Claude Code (Sonnet 5.5), commit de référence `fab02c386e38a10d4bf40d2b5dc6054b032a3b70` (« feat: visitor analytics (traffic) and an automatic Christmas / New Year theme », 2026-12-24). Elle s'appuie sur les sept autres rapports du dossier. **Elle ne reconstitue pas le Gate 0 initial** : ses cinq rapports sont introuvables sur la machine d'audit et n'ont donc été ni lus ni cités. Aucune donnée de production n'a été consultée. Aucun code applicatif, migration, test, configuration ni déploiement n'a été modifié.

## Recommandation

# HOLD — EVIDENCE_INCOMPLETE

Ce n'est pas un blocage de sécurité critique (voir §3) : aucune faille exploitable immédiatement, ni touchant le périmètre lecture seule du Gate 1, n'a été établie. Mais les conditions de sortie de l'ordre de travail (§10) ne sont pas toutes réunies, et plusieurs inconnues ne peuvent être levées que par le propriétaire. La décision de passer au Gate 1 appartient au propriétaire ; cette revue ne la prend pas à sa place.

## 1. Conditions de sortie de l'ordre de travail (§10) — état

| Condition | État | Détail |
|---|---|---|
| Les cinq rapports (initiaux) lus et cohérents | **NON REMPLIE** | Introuvables (disque D, profil, 12 worktrees, toutes les branches, historique). Remplacés, sur instruction du propriétaire, par une série nouvelle ; la cohérence avec le Gate 0 initial est **impossible à établir**. |
| Commit de référence explicite | REMPLIE | `fab02c3…` (CONFIRMED). Qu'il soit **bien** celui qui tourne en production : UNKNOWN. |
| Différences production / main / branche documentaire / local expliquées | REMPLIE | 120 commits d'avance de la production sur `main`, 0 inverse ; branche documentaire +33/−120 (l'ordre disait 24 : CONTRADICTED) ; workspace original sur `main` avec 215 changements préexistants non touchés ; branche locale `feature/supplier-redesign` hors lignée de production (REPOSITORY_BASELINE §2). |
| Migrations et tests inventoriés sans confusion présent/appliqué/exécuté | **PARTIELLE** | Présent : 54 fichiers, dernier 000063, trou 000041–000049 (CONFIRMED). Exécuté localement : 54 appliquées sur base jetable, 2145 tests Go passés, 1 échec, 1 ignoré ; web 209 passés (CONFIRMED). **Appliqué en production : UNKNOWN.** |
| Risques confirmation, crédits, argent, stock, tenant qualifiés | **PARTIELLE** | Confirmation : qualifiée (R-02). Crédits : code qualifié, **tarifs de production UNKNOWN** (R-05). Argent : structure qualifiée, conflit avec DOMAIN_MODEL §7 (R-13). Stock : qualifié (R-10). Tenant : **échantillons seulement**, isolation exhaustive UNVERIFIED (R-18). |
| Commandes et limites reproductibles | REMPLIE | COMMANDS_AND_EVIDENCE.md, LOCAL_TEST_RESULTS.md §1. Limites : PostgreSQL 18 (prod : 16), pas de Docker, pas d'OpenSearch, pas d'accès production. |
| Questions ouvertes conservées, sans décision inventée | REMPLIE | GAPS_AND_RISKS.md §3 (D-1 à D-10). |
| Lecture intégrale des documents de référence (IMPLEMENTATION_GATES) | **PARTIELLE** | Lus en entier : API_CONTRACT, ARCHITECTURE, SECURITY, README, GATE_0 prompt, work order, IMPLEMENTATION_GATES, OPEN_DECISIONS, TRACEABILITY_MATRIX, DOMAIN_MODEL (commerce), PRODUCT_INTELLIGENCE, ACCEPTANCE_TESTS, EVENTS, ADR 0004. **Non lus** : 00_MASTER_PRODUCT_VISION, CHANNEL_JOURNEYS, SMART_UNITS, VOICE_*, OFFLINE_AND_SYNC, TARGET_ARCHITECTURE, DELIVERY_PLAN, SUPPLIER_OS_COMMERCE_NETWORK, INTENT_TO_ACTION, CLAUDE_CODE_PLAYBOOK, CLAUDE_CODE_FULL_IMPLEMENTATION_ORDER, ADR 0001–0003/0005–0010, PRODUCT_SPEC, ENGINEERING, DOMAIN_MODEL v1. Lus sur l'essentiel : ENTITLEMENTS_CREDITS_PERMISSIONS, INTENT_AND_OPERATION_CONTRACTS. |

## 2. Pourquoi « EVIDENCE_INCOMPLETE » et pas READY

Quatre raisons, par ordre d'importance pour la décision :
1. **Aucune validation indépendante du code de production.** La CI n'a jamais tourné pour `fab02c3` (facturation GitHub, E-CI-3). Mes tests locaux comblent en partie ce manque, mais sur PostgreSQL 18 et hors production (R-01).
2. **Inconnues sur la production** qui conditionnent des gates ultérieurs : migrations appliquées, tarifs et plans de crédits (R-05, R-06). Elles ne bloquent pas techniquement un Gate 1 lecture seule, mais l'ordre de travail demande de qualifier les crédits.
3. **Absence des rapports Gate 0 initiaux** : la chaîne de preuves prévue par le plan est rompue ; la série présente est indépendante, non recoupée.
4. **Lecture partielle des spécifications cibles** (tableau §1). Certains écarts pourraient m'échapper, notamment sur Smart Units, voix, hors-ligne et architecture cible.

## 3. Pourquoi pas « CRITICAL_SECURITY_BLOCKER »

Je n'ai pas qualifié de critique le défaut de liaison de confirmation (R-02) parce que :
- le payload confirmé vit **côté serveur** (`conversation_contexts`), pas dans un message client, et l'exécution vérifie l'acteur (`processor.go:1021`) ;
- le chemin de paiement exige un **jeton de checkout distinct** (`cx.Checkout.Token`) ;
- la seule modification plausible est celle du prix de l'annonce par son vendeur entre l'invite et « oui », qui produit une **commande en brouillon**, pas un débit ;
- le Gate 1 est en lecture seule et n'emprunte pas ce chemin.

C'est néanmoins un écart ÉLEVÉ avec la cible, **bloquant pour tout gate mutant** (Gate 1 bis). Si le propriétaire estime que l'exploitation par un vendeur malveillant sur un acheteur est plus probable que je ne l'ai jugé, la recommandation devrait être relevée à `HOLD — CRITICAL_SECURITY_BLOCKER` : c'est une décision à lui (D-1). Cette qualification repose sur la lecture du code, **pas sur une exécution**.

## 4. Contradictions relevées (document ↔ code ou ordre ↔ réalité)

| # | Contradiction | Preuve |
|---|---|---|
| C-1 | La branche documentaire a **33** commits d'avance, pas 24 | E-GIT-4 |
| C-2 | `ARCHITECTURE.md`, ADR 0004 et `EVENTS.md` imposent Kafka + outbox + Redis + S3 ; **aucun n'est implémenté** (Kafka 0 fichier, Redis sans importeur, S3 0, médias en `BYTEA`) | E-ARCH-2…5 |
| C-3 | `API_CONTRACT.md` v1.0 décrit des routes absentes (`/v1`, `payment-intents`, `verify-phone`, handoff…) | E-API-2 |
| C-4 | `SECURITY.md` §4.1 « ConfirmAction valide jeton + état » : vrai pour REST, **faux pour le chemin « oui » du chat** | E-SEC-1,2 |
| C-5 | « 54 migrations » vs « 000063 » : apparent seulement (trou 000041–000049) | E-MIG-1 |
| C-6 | « 34 tests web » vs « 33 comptés » : apparent seulement (33 `.test.ts(x)` + 1 `.test.mjs`) | REPOSITORY_BASELINE §6 |
| C-7 | `DOMAIN_MODEL.md` §7 (« jamais float binaire ») vs conversion `float64` du prix | E-SEC-4 |
| C-8 | `payments.order_id NOT NULL` vs cible « paiements sans commande » (ventes POS) | E-DATA-5 |
| C-9 | `inventory_audit.actor_id NOT NULL … ON DELETE SET NULL` : contradiction interne du schéma | E-DATA-4 |
| C-10 | Aucun document de statut ne dit que le Gate 0 initial est introuvable ; l'ordre de travail suppose son existence | recherche locale |
| C-11 | Le commit de production **échoue** à deux contrôles de la CI (contrat OpenAPI, gofmt) alors qu'il est déployé | E-TEST-2, E-CI-4 |

## 5. Risques classés (synthèse ; détail dans GAPS_AND_RISKS.md)

| Rang | ID | Risque | Gravité |
|---|---|---|---|
| 1 | R-01 | Aucune validation CI du commit de production (facturation) | CRITIQUE (processus) |
| 2 | R-07 | Branche `feature/supplier-redesign` : migration 000063 en collision et production absente de sa lignée | CRITIQUE pour ce chantier (non déployé, gelé) |
| 3 | R-02 | Confirmation non liée au contenu (chat) | ÉLEVÉE — bloque les gates mutants |
| 4 | R-05 | Tarifs/plans de crédits de production inconnus | ÉLEVÉE (UNKNOWN) |
| 5 | R-06 | Migrations appliquées en production inconnues | ÉLEVÉE (UNKNOWN) |
| 6 | R-03 | Contrat OpenAPI en échec (2 routes) | ÉLEVÉE |
| 7 | R-08 | Documentation d'architecture contredite | ÉLEVÉE (planification) |
| 8 | R-09 | Pas de modèle produit (SKU, marque, alias, unités) | ÉLEVÉE (travail) |
| 9 | R-04, R-10…R-14, R-16…R-18, R-20 | gofmt, stock, entitlements, permissions, monnaie, médias en base, hors-ligne/handoff, vie privée du trafic, isolation tenant, contrat v1.0 | MOYENNE |
| 10 | R-15, R-19 | Code mort / non déployé ; PG 18 vs 16 | FAIBLE à MOYENNE |

## 6. Blocages et décisions requises
- **Blocages** : B-1 CI, B-2 export lecture seule de la configuration, B-3 contrat OpenAPI, B-4 réconciliation de la branche fournisseur (GAPS_AND_RISKS §2).
- **Décisions du propriétaire** : D-1 à D-10 (GAPS_AND_RISKS §3). Les plus déterminantes pour passer au Gate 1 : **D-1** (classification de R-02), **D-2** (CI), **D-3** (export lecture seule), **D-10** (périmètre du Gate 1 : résoudre sur l'existant ou autoriser un modèle additionnel).

## 7. Ce qui ferait passer la recommandation à READY_FOR_GATE_1_READ_ONLY
Sans que ce soit une décision prise ici, voici ce qui, à mon avis, lèverait l'incomplétude :
1. Le propriétaire **valide ou corrige** la classification de R-02 et accepte que le Gate 1 reste strictement en lecture seule (D-1).
2. Le propriétaire fournit l'**export lecture seule** de `schema_migrations`, `usage_policies`, `plans`, `organization_packs` **ou** déclare explicitement qu'il accepte d'avancer avec ces inconnues pour un Gate 1 qui n'y touche pas (D-3).
3. Une exécution CI valide **ou** l'acceptation écrite que la validation locale (LOCAL_TEST_RESULTS) en tient lieu pour le Gate 1.
4. La lecture des documents de référence restants (liste §1), que je peux faire sur demande, sans accès supplémentaire.
5. La décision **D-10** sur le périmètre du Gate 1.

## 8. Arrêt
Conformément à l'ordre de travail : **arrêt ici**. Aucun développement n'est commencé, aucune branche de fonctionnalité n'est créée, rien n'est déployé, `feature/supplier-redesign` n'est pas touchée. J'attends la revue de cet audit et l'approbation globale du propriétaire.
