# Trezutil — Domain Model & Business Invariants
Version 2.0 | Statut: modèle conceptuel cible à mapper sur l'existant

## 1. Règle de lecture
Les noms ci-dessous sont des concepts métier, pas une instruction de créer automatiquement des tables ou packages. Claude Code doit cartographier les structures existantes et documenter le mapping avant toute migration.

## 2. Acteurs et périmètre multi-tenant
- **User/Identity:** personne authentifiée.
- **Organization:** entreprise, commerce ou équipe propriétaire des données.
- **Membership:** relation entre utilisateur et organisation, avec rôle et permissions.
- **Establishment:** lieu d'activité; V1 Supplier OS: une organisation et un établissement, architecture extensible au multi-établissement.
- **Terminal:** appareil ou point de vente autorisé.
- **CashSession:** session de caisse ouverte par un membre sur un terminal.
- **Supplier/Provider:** acteur offrant des biens ou services; peut être une organisation ou un individu selon les capacités existantes.
- **Buyer/Customer:** personne ou organisation acheteuse.
- **Conversation:** échange contextualisé entre un ou plusieurs acteurs.
- **Operation/Mission:** unité d'orchestration traçable composée d'étapes et d'événements.

Toute donnée appartenant à une organisation doit être scellée par son identifiant tenant/org côté serveur. Ne jamais faire confiance à un org_id fourni par le client sans vérifier l'appartenance et l'autorisation.

## 3. Catalogue et résolution
Hiérarchie conceptuelle:
`Category → Brand → ProductDefinition/Family → SellableVariant/SKU`.
- Une marque n'est pas un SKU.
- Une famille peut avoir plusieurs formats/variantes.
- Chaque variante vendable doit être résolue sans ambiguïté avant de lier prix, code-barres, disponibilité ou stock.
- Attributs flexibles: volume, poids, taille, couleur, parfum, modèle, matière, saveur, nombre d'unités par paquet, etc.
- Alias et lexique local sont contextualisés par organisation, langue et produit; leur apprentissage doit être validé ou disposer d'un mécanisme de correction.
- Un code-barres n'est unique qu'à l'intérieur des règles de qualité et de source retenues; ne pas supposer que tous les commerces ont des codes-barres fiables.

## 4. Stock et unités
- **Stockable:** quantité suivie dans le ledger.
- **Non-stockable:** produit ou offre sans suivi quantitatif d'inventaire.
- **Service:** prestation; ne pas lui appliquer les invariants de stock physique.
- **Variant:** référence vendable précise.
- **BaseUnit:** unité canonique de suivi du stock pour un article.
- **SellUnit:** unité présentée au client (kg, demi-kg, verre, bouteille, bol, mètre, pièce, tas, etc.).
- **ConversionRule:** relation versionnée entre unité vendue et quantité de base.
- **StockMovement:** mouvement immuable d'entrée, sortie, réservation, libération, correction ou retour.
- **PhysicalOnHand:** quantité physiquement constatée/estimée.
- **Reserved:** quantité affectée à des opérations non terminées.
- **Available:** quantité disponible selon politique, généralement stock physique moins réservations et autres engagements.
Un solde est une projection des mouvements; il ne doit pas être la seule trace. Pas d'écrasement silencieux d'un stock ni de suppression d'un mouvement confirmé.

## 5. Commerce: objets distincts
### 5.1 Order
Intention ou demande commerciale, éventuellement en attente de confirmation, paiement ou disponibilité. Une commande peut être annulée selon son état et ses règles.

### 5.2 Sale
Transaction de vente réellement enregistrée. Une vente POS peut exister sans commande préalable. Une commande Trezutil peut être convertie en vente. Ne pas assimiler automatiquement toute conversation ou demande à une vente.

### 5.3 Payment
Mouvement de règlement séparé de la vente et de la commande. Une vente peut être réglée en plusieurs paiements; un paiement peut être réparti selon les règles d'allocation. Paiement initié, en attente, confirmé, échoué, expiré et remboursé sont des états distincts.

### 5.4 Purchase
Approvisionnement d'un commerce auprès d'un fournisseur. La réception physique et l'enregistrement de facture peuvent être des étapes séparées.

### 5.5 Expense / Receivable / Payable
Dépense, créance client et dette fournisseur sont des objets distincts; ne pas les déduire de simples messages conversationnels.

### 5.6 Refund / Reversal
Un remboursement ou une correction financière doit référencer l'opération d'origine et conserver l'historique. Pas de suppression d'une transaction confirmée.

## 6. Vente et paiement — invariants
1. Chaque vente a un identifiant unique dans son périmètre organisationnel et un acteur responsable.
2. Conserver des snapshots historiques du nom, SKU, unité, conversion, prix, devise, taxes/frais applicables et quantité tels qu'utilisés au moment de la vente.
3. Les canaux possibles incluent POS, TREZUTIL, WHATSAPP, PHONE, SOCIAL et MANUAL; utiliser les valeurs réellement supportées par le dépôt et prévoir une extension contrôlée.
4. Une vente peut avoir plusieurs paiements et un paiement peut avoir plusieurs allocations si le domaine existant le permet; confirmer les contraintes réelles à l'audit.
5. Un état « pending » ne signifie jamais « paid ».
6. Une confirmation de paiement provient d'une source fiable (provider, rapprochement autorisé ou encaissement POS selon le mode), jamais d'une simple phrase de l'IA.
7. Les annulations/corrections sont des opérations compensatoires auditées.
8. La clé d'idempotence est persistée avec la demande et réutilisée à chaque retry.

## 7. Argent, quantités et devises
- Montants stockés en unités monétaires mineures entières ou représentation décimale exacte selon convention du dépôt; jamais float binaire.
- Quantités fractionnaires stockées avec une précision définie et validée; proposition initiale: PostgreSQL NUMERIC, à confirmer avec les conventions existantes.
- USD et CDF sont des devises de première classe.
- Toute conversion de devise conserve montant source, devise source, montant cible, devise cible, taux, source du taux, date/heure et acteur ou processus.
- Ne pas recalculer silencieusement une vente historique lorsque le taux change.
- OPEN: règles d'arrondi monétaire, minor units et taux autorisés à fixer avec Finance/produit et contraintes des providers.
- Les taxes, mentions de facture et obligations fiscales RDC ne sont pas réputées conformes par cette spécification; analyse dédiée nécessaire.

## 8. Confiance et vérification
Les signaux (identité, entreprise, fraîcheur d'offre, historique, plaintes, litiges, comportements suspects) restent explicables. Un score n'est jamais une preuve absolue de légitimité. Les règles de blocage, seuils et recours humain doivent être définis séparément.

## 9. Données historiques et audit
Toute mutation significative garde: tenant/org, acteur, rôle, canal, operation/correlation ID, horodatage, état précédent/nouveau, raison/source et référence d'objet. Les journaux techniques ne doivent pas contenir secrets, tokens, audio brut ni contenu personnel non nécessaire.

## 10. États à séparer
- état conversationnel;
- état d'intention;
- état d'opération/missions;
- état de commande;
- état de vente;
- état de paiement;
- état de stock;
- état d'abonnement/entitlement;
- état de synchronisation offline.
Une transition dans un domaine ne doit pas être déduite implicitement d'un autre.
