# Claude Code — Gate 0 bis : consolidation des preuves et préparation du workspace

Version 1.0 — à exécuter depuis le dépôt local, après le Gate 0 initial.

## 1. Objectif et statut

Le Gate 0 initial a produit cinq rapports locaux. Ils doivent être relus intégralement, vérifiés, corrigés si nécessaire et consolidés avec des preuves reproductibles. Cette étape ne développe aucune fonctionnalité.

**Sortie attendue :** un dossier d'audit fiable, daté et rattaché à un commit exact, puis une décision documentée sur la possibilité d'ouvrir le Gate 1. L'agent s'arrête ensuite et demande validation humaine.

## 2. Réalité Git vérifiée — ne pas confondre les branches

Les références suivantes ont été vérifiées sur GitHub le 27 décembre 2026 :

- Dépôt : `0071001/trezutil_foundation-v1`.
- Commit de référence de production communiqué et résolu : `fab02c386e38a10d4bf40d2b5dc6054b032a3b70`.
- `main` est à 120 commits derrière ce commit de production (la comparaison GitHub indique 120 commits du côté production et 0 commit d'avance pour main).
- `docs/commerce-intelligence-blueprint` est une branche documentaire divergente : 24 commits d'avance et 120 commits derrière le commit de production, avec comme ancêtre commun `b9907cebff1e4c8c5133053b8657aea18d6a0b35`.
- Les cinq rapports d'audit n'étaient pas présents sur cette branche GitHub au moment de la vérification. Ils sont annoncés comme fichiers locaux non suivis. Ne prétends pas les avoir lus tant qu'ils ne sont pas copiés dans le workspace d'audit.

**Conséquence :** ne travaille pas sur `main` pour l'audit du code courant et ne fusionne pas la branche documentaire dans la branche de production. Utilise le commit de production exact comme base du workspace de travail, puis récupère uniquement le dossier documentaire depuis la branche documentaire.

## 3. Préserver le workspace original

Avant toute opération :

1. Afficher `git status --short --branch`, `git branch --show-current`, `git rev-parse HEAD`, `git remote -v` et `git worktree list`.
2. Identifier et préserver tous les changements préexistants. Un changement signalé sur `index.html` avant l'audit ne doit être ni écrasé, ni restauré, ni inclus dans un commit.
3. Ne pas nettoyer le workspace : pas de `git reset`, `git clean`, stash automatique, checkout destructif ou suppression.
4. Ne pas changer la branche du workspace original.

## 4. Créer un workspace isolé depuis la production

Après vérification que le chemin et le nom de branche n'existent pas déjà, créer un worktree séparé depuis le SHA exact :

```powershell
git fetch origin --prune
git worktree add -b work/commerce-intelligence ../trezutil-commerce-intelligence fab02c386e38a10d4bf40d2b5dc6054b032a3b70
```

Si le nom de branche ou le chemin existe déjà, ne pas le supprimer ni le réutiliser : inspecter son état et proposer un nom/chemin alternatif.

Dans le nouveau worktree, importer uniquement les documents de référence :

```powershell
git restore --source origin/docs/commerce-intelligence-blueprint -- docs/COMMERCE_INTELLIGENCE
```

Cette commande doit être exécutée depuis le nouveau worktree. Elle ne doit pas importer d'autres dossiers de la branche documentaire.

Copier ensuite les cinq rapports locaux non suivis depuis l'ancien workspace vers :
`docs/COMMERCE_INTELLIGENCE/AUDIT/`

Fichiers attendus :
- `AUDIT.md`
- `EXISTING_TO_TARGET_MAP.md`
- `GAPS_AND_RISKS.md`
- `COMMANDS_AND_EVIDENCE.md`
- `PROPOSED_IMPLEMENTATION_SEQUENCE.md`

Avant la copie, vérifier que chacun existe dans le workspace d'origine. Ne pas créer de faux rapports vides si un fichier manque. Si le chemin source est différent, le retrouver par recherche locale sans ouvrir de fichiers secrets. Après copie, vérifier le nombre de fichiers et lire les cinq intégralement.

## 5. Références à lire intégralement

Lire dans le workspace isolé :
- README racine, instructions AGENTS/CLAUDE et conventions ;
- `docs/PRODUCT_SPEC.md`, `docs/ARCHITECTURE.md`, `docs/API_CONTRACT.md`, `docs/SECURITY.md`, `docs/ENGINEERING.md`, ADR et documentation de domaine/événements/déploiement existante ;
- tous les fichiers de `docs/COMMERCE_INTELLIGENCE/`, V1 et V2 ;
- les cinq rapports Gate 0 ;
- les migrations, contrats API, services, handlers, repositories, événements et tests réellement concernés.

Le Gate 0 initial indique que certains documents n'ont été lus que partiellement et que `API_CONTRACT.md` n'a pas été lu. Cette lacune doit être fermée ici. Ne déclare aucun domaine vérifié sur la seule présence d'un fichier.

## 6. Vérifications obligatoires et points de contradiction

### 6.1 Commit et migrations
- Confirmer que HEAD du nouveau worktree est exactement le SHA de référence ci-dessus.
- Inventorier toutes les migrations présentes sur ce commit, avec leurs noms et ordre exacts.
- Distinguer strictement : migration présente dans le code, migration appliquée en environnement local, migration déclarée appliquée en production.
- Le résumé initial parle de 54 migrations, alors que le commit de référence de production contient un changement associé à la migration `000063`. C'est une divergence à expliquer par inventaire réel ; ne déduis pas le nombre de migrations appliquées en production du numéro le plus élevé.
- Vérifier la provenance de tout nombre de routes, tests, fichiers et services.

### 6.2 État de validation
- Reconstituer le statut CI à partir des runs et commits exacts ; séparer panne de facturation GitHub Actions, échec de workflow, tests non lancés et tests échoués.
- Résoudre la divergence « 34 fichiers Vitest annoncés / 33 comptés » avec une commande reproductible.
- Pour chaque test : présent / exécuté / réussi / ignoré / bloqué, avec commande et résultat. Ne jamais convertir « test présent » en « testé ».

### 6.3 Architecture réelle
- Pour Kafka, Redis, OpenSearch, MinIO/S3 et les services : vérifier références, dépendances, démarrage, appels effectifs et déploiement. Distinguer documentation historique, dépendance installée, code utilisé et service actif.
- Vérifier le stockage média réel et la raison des éventuels écarts avec les documents d'architecture.
- Décrire le système déployable réel sans déduire le nombre de services à partir des seuls répertoires `cmd/`.

### 6.4 Crédits
- Le principe produit est : **« Credits power action, not conversation. »**
- Le résumé initial signale que l'interprétation IA et la rédaction de réponse peuvent être facturées selon les politiques actives.
- Examiner le code et les règles versionnées, puis déterminer ce qui est configurable, ce qui est effectivement appliqué et ce qui reste inconnu. Ne pas changer la tarification et ne pas désactiver de politique pendant ce gate.
- Toute conclusion sur la production doit être qualifiée selon la preuve réellement accessible.

### 6.5 Confirmation et sécurité
- Vérifier le cycle complet : création du pending action, stockage du payload, token, propriétaire, tenant, expiration, consommation unique, exécution et journal.
- Établir si la confirmation est liée cryptographiquement ou par version/hash au payload exact confirmé.
- Tester conceptuellement ou dans un environnement isolé les scénarios : payload modifié après confirmation, montant/produit modifié, token rejoué, token expiré, acteur/rôle retiré, changement de tenant, retry idempotent.
- Si le défaut de liaison payload-confirmation est confirmé, classer le risque selon exploitabilité et impact, puis garder le Gate 1 limité à la lecture/résolution sans mutation. La correction de sécurité devra être un Gate distinct, avec tests, avant toute nouvelle activation de mutation concernée.

### 6.6 Modèle métier
Vérifier avec preuves les constats initiaux sur :
- références produit, marques, variantes/SKU, alias ;
- types et précision des quantités ;
- distinction Order / Sale / Payment / StockMovement ;
- paiements sans Order ;
- ledger de stock et protections contre modification ;
- montants en unités mineures et incohérences DECIMAL ;
- entitlements, permissions, voice, human handoff, offline/sync, correlation ID.

Ne pas créer de tables, migrations ou endpoints dans ce gate.

## 7. Tests locaux — environnement jetable uniquement

L'utilisateur a autorisé l'approche de tests locaux avec PostgreSQL jetable Docker.

1. Examiner le harness et la configuration de tests avant d'exécuter quoi que ce soit.
2. Prouver que les tests ciblent une base jetable locale, avec un nom de base explicite et sans URL/secret de production.
3. Utiliser des variables d'environnement isolées et des fixtures synthétiques.
4. Exécuter d'abord les tests unitaires sans effets externes.
5. Exécuter les tests d'intégration seulement si le PostgreSQL Docker jetable est confirmé et si les providers externes sont mockés ou désactivés.
6. Ne jamais réutiliser un `.env` de production, lancer un seed/migration en production, appeler un webhook réel, envoyer un message réel ou effectuer un paiement réel.
7. Si l'isolation n'est pas prouvée, ne pas exécuter le test ; consigner exactement pourquoi et proposer la commande sûre.

## 8. Configuration de production — limite spéciale

Une lecture strictement read-only a été autorisée pour vérifier, si nécessaire, les seules configurations de :
- `usage_policies`
- `plans`
- `organization_packs`

Ne lire aucune donnée personnelle, conversation, commande, paiement, secret ou credential. Ne jamais afficher de chaîne de connexion. Ne lancer aucune écriture. Si l'accès read-only et son périmètre ne peuvent pas être prouvés, ne pas se connecter : marquer la question UNKNOWN et demander un export de configuration expurgé. Ne pas prétendre que cette lecture a été faite si elle ne l'a pas été.

## 9. Livrables Gate 0 bis

Conserver les cinq rapports d'origine et les corriger avec historique/sections datées si nécessaire. Ajouter :
- `GATE_0_BIS_REVIEW.md` — décision de validation, preuves, contradictions résolues/non résolues, risques classés ;
- `LOCAL_TEST_RESULTS.md` — commandes exactes, environnement, résultat, tests non exécutés et raisons ;
- `REPOSITORY_BASELINE.md` — SHA de référence, état Git, branches, migrations, routes, tests, architecture observée et limites de l'audit.

Chaque affirmation doit être étiquetée :
- CONFIRMED — preuve directe et reproductible ;
- PARTIAL — preuve incomplète ;
- UNVERIFIED — non reproduit ;
- UNKNOWN — accès ou donnée indisponible ;
- CONTRADICTED — preuve contraire identifiée.

Chaque constat technique doit comporter chemin, symbole/table/route/migration et ligne ou commande de preuve. Citer le commit de référence et la date de vérification.

## 10. Conditions de sortie et arrêt obligatoire

Gate 0 bis est terminé uniquement si :
- les cinq rapports sont lus et cohérents entre eux ;
- le commit de référence est explicite ;
- les différences entre code production, main, branche documentaire et état local sont expliquées ;
- les migrations et tests sont inventoriés sans confusion entre présent/appliqué/exécuté ;
- les risques de confirmation, crédits, argent, stock et tenant sont qualifiés ;
- les commandes et limites sont reproductibles ;
- les questions ouvertes sont conservées, sans décisions inventées.

Produire une recommandation parmi :
- **READY_FOR_GATE_1_READ_ONLY**
- **HOLD — EVIDENCE_INCOMPLETE**
- **HOLD — CRITICAL_SECURITY_BLOCKER**

Même en cas de READY, Gate 1 est strictement Product Intelligence en lecture/résolution et préparation de brouillon : aucune vente ferme, paiement, réservation engageante, écriture de stock ou autre mutation financière. Arrêter ensuite et attendre une validation humaine explicite.

## 11. Publication contrôlée des résultats sur GitHub

Les cinq rapports initiaux et les trois livrables Gate 0 bis doivent ensuite être consultables sur GitHub pour revue humaine. La publication est autorisée **uniquement pour ces fichiers Markdown d'audit**, jamais pour le code applicatif.

1. Créer un second worktree documentaire depuis `origin/docs/commerce-intelligence-blueprint`, sans toucher au workspace original.
2. Copier depuis le worktree d'audit uniquement les huit fichiers finaux dans `docs/COMMERCE_INTELLIGENCE/AUDIT/` : les cinq rapports initiaux, `GATE_0_BIS_REVIEW.md`, `LOCAL_TEST_RESULTS.md`, `REPOSITORY_BASELINE.md`.
3. Vérifier le contenu du staging avec `git diff --cached --name-only`. La liste doit contenir uniquement ces huit fichiers Markdown. Aucun `index.html`, code, migration, test applicatif, configuration ou secret ne doit être staged.
4. Créer un commit documentaire explicite et pousser uniquement `docs/COMMERCE_INTELLIGENCE/AUDIT/` vers `origin/docs/commerce-intelligence-blueprint`.
5. Rapporter le SHA du commit et les URL GitHub des huit fichiers. Ne pas ouvrir de PR vers `main` ou la branche de production.

Si le worktree documentaire ne peut pas être créé proprement ou si le staging contient un autre fichier, arrêter sans commit/push et demander une instruction humaine.

## 12. Interdictions persistantes

Aucune modification du code applicatif, des migrations, des tests applicatifs ou de la configuration ; aucun déploiement ; aucune écriture en production ; aucun merge ; aucune PR ; aucune modification de branche de production ; aucun secret lu ou exposé. La seule écriture distante autorisée est le commit/push documentaire strictement limité aux huit rapports Markdown indiqués ci-dessus.
