# Claude Code — Ordre d'exécution du programme Commerce Intelligence

Version 1.0 — document à activer après revue et approbation humaine du Gate 0 bis.

## 1. Autorisation et objectif

Cet ordre définit comment réaliser l'ensemble du programme Commerce Intelligence, de bout en bout, sur le code existant de Trezutil.

**Il ne s'active pas automatiquement.** Il devient exécutable uniquement lorsque :
1. les rapports Gate 0 bis sont publiés et examinés ;
2. ChatGPT présente la revue, les risques et les décisions qui restent à prendre ;
3. le propriétaire du projet donne explicitement son accord pour démarrer le développement complet.

Une fois cette autorisation donnée, Claude Code est mandaté pour dérouler toutes les tranches du programme sans demander une nouvelle autorisation à chaque gate, tant qu'il reste dans le périmètre approuvé et respecte les règles ci-dessous.

## 2. Résultat produit attendu

Construire dans Trezutil une infrastructure Intent-to-Commerce cohérente, intégrée au produit et réutilisant ses capacités existantes :
- Product Intelligence & Resolution : produits, marques, variantes, SKU, attributs, alias, désambiguïsation et résolution contextuelle ;
- Smart Units & Flexible Selling : unités de base et de vente, conditionnements, conversions versionnées, calibration et quantités fractionnaires ;
- Supplier OS Retail : ventes physiques et digitales, caisse/POS, ventes multi-canaux, clients, approvisionnement, inventaire, dépenses, créances et rapports, dans le périmètre priorisé ;
- Voice Interaction Engine : compréhension vocale multilingue et préparation d'opérations, avec confirmation adaptée au risque ;
- Intent-to-Action Engine : orchestration déterministe, vérification des droits, confirmation, exécution, suivi et journalisation ;
- Offline & Sync : brouillons et opérations hors ligne avec idempotence, synchronisation et résolution des conflits ;
- Plugins, Entitlements & Credits : droits organisationnels, permissions, quotas, dépendances de plugins et monétisation conforme au principe « Credits power action, not conversation » ;
- Commerce Network : parcours inter-acteurs de recherche, comparaison, vérification, négociation, réservation, commande et exécution, selon les capacités réellement disponibles.

Le périmètre détaillé et les critères d'acceptation sont ceux de la vision V2, de la matrice de traçabilité, du modèle de domaine et des scénarios d'acceptation. Les décisions marquées OPEN ne deviennent pas des exigences implicites.

## 3. Exécution continue par tranches

Après autorisation globale, dérouler les gates dans l'ordre dépendances :
1. Gate 1 — Product Intelligence & Resolution.
2. Gate 1 bis — confirmation et sécurité des opérations engageantes, avant toute activation de mutations concernées.
3. Gate 2 — Smart Units.
4. Gate 3 — Supplier OS Retail.
5. Gate 4 — Voice.
6. Gate 5 — Offline & Sync.
7. Gate 6 — Plugins, Entitlements & Credits.
8. Gate 7 — Commerce Network.

Claude Code peut réordonner des tâches à l'intérieur d'un gate si l'architecture réelle l'exige, mais doit expliquer les dépendances et mettre à jour la matrice de traçabilité. Il ne peut pas supprimer un gate, contourner une dépendance de sécurité ou déclarer un critère satisfait sans preuve.

## 4. Autonomie de l'agent pendant le programme

Claude Code doit :
- inspecter et planifier chaque tranche ;
- choisir les détails d'implémentation compatibles avec les contrats et conventions existants ;
- créer les modèles, services, API, migrations additives et interfaces nécessaires ;
- ajouter et exécuter les tests unitaires, intégration, API, sécurité, concurrence et régression ;
- corriger les échecs introduits par ses changements ;
- mettre à jour les documents, schémas, contrats API, matrice et scénarios ;
- poursuivre automatiquement la tranche suivante lorsque les critères de sortie sont satisfaits ;
- fournir un rapport d'avancement consolidé à chaque gate et un rapport final.

Il ne doit pas interrompre le propriétaire pour demander une approbation répétitive sur chaque choix technique réversible et local.

## 5. Situations où l'agent doit obligatoirement s'arrêter

L'autonomie ne s'applique pas aux décisions qui peuvent modifier le risque, le coût, les engagements ou la direction du produit. Suspendre le travail concerné et demander une décision humaine si :
- une décision OPEN bloque un choix produit, juridique, commercial, tarifaire ou de conservation des données ;
- une migration destructive, suppression, perte ou transformation irréversible de données serait nécessaire ;
- un changement incompatible d'API publique ou de contrat client est nécessaire ;
- un accès à des données personnelles, secrets, credentials ou données réelles est requis ;
- une modification d'infrastructure, de fournisseur payant, de budget ou de dépendance majeure est nécessaire ;
- une écriture, migration, test de charge risqué ou action quelconque en production est envisagée ;
- un risque critique de sécurité, d'isolation multi-tenant, de paiement, de stock ou de confirmation n'est pas maîtrisé ;
- une exigence ne peut pas être satisfaite sans changer matériellement la vision approuvée.

En cas de blocage, documenter les options, impacts, recommandation et éléments à arbitrer. Continuer les tâches indépendantes et sûres lorsque cela est possible.

## 6. Règles non négociables

- Aucun LLM ne modifie directement la base ou ne contourne les services métier.
- Les contrôles tenant, identité, rôle, permission, entitlement, quota, état métier et idempotence sont côté serveur.
- Confirmation liée au payload exact pour les opérations engageantes.
- Pas de double débit de stock, double paiement ou double exécution sur retry.
- Montants en unités mineures entières ; quantités décimales avec précision définie.
- Ledgers financiers et de stock traçables ; correction par écritures inverses.
- Conversations ordinaires non facturées en crédits. Les crédits s'appliquent aux actions de valeur autorisées par une politique explicite.
- Aucune capacité simulée : si un service ou plugin n'est pas disponible, signaler clairement la limite.
- Respect de WhatsApp comme canal primaire au même titre que Web/Mobile selon les parcours validés.
- Accessibilité, performances, observabilité, confidentialité et UX simple font partie de la définition de terminé.

## 7. Environnements, Git et production

- Développer dans un workspace isolé, sur une branche dédiée basée sur le commit de référence validé dans le rapport Gate 0 bis.
- Préserver les changements préexistants du propriétaire, notamment tout fichier modifié hors périmètre.
- Tests locaux et CI uniquement ; PostgreSQL de test jetable et fixtures synthétiques.
- Aucun secret de production dans le workspace ou les logs.
- Aucun déploiement, migration de production, écriture de production, paiement réel, message réel ou activation fournisseur sans autorisation explicite distincte.
- Ne pas fusionner dans `main` ni dans la branche de production.
- Les commits de développement peuvent être créés sur la branche de travail après vérification des diffs. Le push ou la PR doivent respecter les instructions explicites données après la revue Gate 0 bis ; ne jamais pousser du code directement vers une branche protégée.

## 8. Definition of Done globale

Le programme est terminé lorsque :
- chaque exigence de la matrice est reliée à une implémentation ou à une décision documentée de non-inclusion ;
- tous les scénarios d'acceptation pertinents ont un résultat réel ;
- tests ciblés et suite de régression sont passés, ou les limites restantes sont explicitement acceptées ;
- migrations sont testées sur une base jetable et documentées ;
- contrats API, événements et documentation sont à jour ;
- sécurité, permissions, isolation tenant, idempotence, concurrence, audit et erreurs sont couverts ;
- aucun défaut critique ou élevé non accepté n'est dissimulé ;
- le diff final, les commits, les commandes, les résultats et les limites sont rapportés ;
- aucune mise en production n'a été faite sans autorisation distincte.

## 9. Rapport final obligatoire

Fournir :
- fonctionnalités livrées par gate ;
- exigences et scénarios couverts/non couverts ;
- architecture et décisions ;
- migrations et procédures de rollback ;
- commandes et résultats de tests exacts ;
- risques résiduels et décisions OPEN ;
- commits/branches et liens GitHub ;
- étapes nécessaires à une future validation et mise en production.

**Instruction finale :** après approbation humaine du Gate 0 bis et activation explicite de cet ordre, développer le programme Commerce Intelligence complet, progressivement et de manière autonome dans le périmètre approuvé. Ne pas réduire le mandat à un prototype ou à une seule fonctionnalité, mais ne jamais confondre autonomie de développement et autorisation de modifier la production.
