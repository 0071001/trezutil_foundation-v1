# Offline, Weak Connectivity & Synchronization
Version 2.0 | Exigences de cohérence

## 1. Objectif
Rendre les parcours POS et certaines opérations de consultation/saisie utilisables malgré une connectivité intermittente, sans créer de fausses confirmations, de double ventes ou de stock incohérent.

## 2. Classification des actions
Chaque action doit être classée:
- **Offline-safe read:** données locales en cache, avec date de dernière synchronisation affichée.
- **Offline-queueable draft:** brouillon local, pas encore enregistré côté serveur.
- **Offline-queueable mutation:** action pouvant être mise en file et rejouée avec clé idempotente, sous règles explicites.
- **Online-required:** action nécessitant une validation serveur ou un provider en temps réel (ex. paiement en ligne, vérification externe, disponibilité distante).
La classification est définie par action, pas seulement par écran.

## 3. Ventes POS hors ligne
Une vente offline peut être enregistrée localement comme **PENDING_SYNC** et recevoir un identifiant local stable. Elle n'est pas présentée comme vente confirmée par le serveur tant que la synchronisation n'a pas abouti.
Le reçu doit clairement indiquer son statut provisoire si un reçu local est permis par la politique commerciale et fiscale applicable.

## 4. Idempotence et file locale
Chaque opération queueable reçoit une clé aléatoire stable créée une seule fois et conservée dans le stockage local. Les retries réutilisent la même clé et le même payload canonique. Même clé avec payload modifié = conflit à résoudre, pas nouvelle vente.
La file conserve: identifiant local, clé idempotence, version de schéma, type d'opération, payload minimal, horodatage local, utilisateur/terminal, état sync, nombre de tentatives et erreur normalisée. Ne pas stocker inutilement audio ou données sensibles.

## 5. Réconciliation
Au retour réseau:
1. authentifier à nouveau la session si nécessaire;
2. envoyer opérations dans l'ordre de dépendance;
3. vérifier droits, entitlement, état du terminal et données;
4. traiter idempotence côté serveur;
5. retourner résultat serveur et IDs canoniques;
6. marquer sync confirmé ou conflit;
7. demander intervention humaine lorsque résolution automatique risquerait de perdre une vente ou d'altérer un montant.
Ne pas rejouer un paiement externe offline sans contrat explicite du provider.

## 6. Conflits de stock
Exemple critique: deux terminaux offline vendent chacun la dernière unité. La synchronisation ne peut pas faire disparaître l'une des ventes. Le système doit:
- enregistrer les deux opérations et leurs preuves locales;
- appliquer la politique définie (stock négatif autorisé avec alerte, conflit à résoudre, ou prévention par allocation de stock offline);
- tracer le dépassement et notifier le responsable;
- ne jamais corriger silencieusement quantité ou prix.
OPEN: politique V1 d'allocation/réservation offline et droit d'autoriser stock négatif.

## 7. Prix et données périmées
Le payload conserve snapshots de prix, devise, conversion, taxes/frais si applicable et version catalogue vus au moment de la saisie. Au sync, le serveur décide si l'opération peut être acceptée au prix snapshot ou doit être mise en conflit selon politique. Pas de changement de prix silencieux.

## 8. Sécurité locale
Chiffrer les données locales selon capacités de la plateforme; limiter la durée et la quantité de données mises en cache; protéger les clés; effacer les données de session lors de déconnexion selon politique; ne jamais inclure secrets dans les logs.
OPEN: technologies de stockage et stratégie cryptographique selon plateforme et stack réels.

## 9. Observabilité
Mesurer taux de synchronisation, âge de file, échecs, conflits, doublons évités, écarts de stock et ventes en attente. Les métriques sont agrégées et ne divulguent pas de contenu client.
