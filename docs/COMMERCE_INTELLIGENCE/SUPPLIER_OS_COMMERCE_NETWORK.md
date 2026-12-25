# Supplier OS et Commerce Network

## Supplier OS
Supplier OS doit gérer l'activité entière d'un commerçant, y compris les ventes physiques qui ne proviennent pas de Trezutil. Il doit rester utile même sans transaction générée par le réseau Trezutil.

### Canaux consolidés
POS physique, Trezutil, WhatsApp, téléphone, Facebook/TikTok/social et saisie manuelle convergent vers une source de vérité commune. Le canal d'origine est conservé sur chaque opération.

### Domaines métier
Ventes, commandes, paiements, inventaire, achats, fournisseurs, clients, dépenses, caisse, créances/dettes, équipe, analytics et automatisations. Avant d'ajouter un domaine, auditer les services existants.

### Concepts à ne pas confondre
- Order: intention/demande commerciale, peut rester en attente.
- Sale: transaction commerciale réalisée; une vente physique peut exister sans commande préalable.
- Payment: mouvement de règlement indépendant du cycle de vente; partiel, multiple, réparti ou remboursé.
- StockMovement: mouvement physique logique, pas une vente ni un paiement.
- CashSession: session d'ouverture/fermeture de caisse et rapprochement.

### Paiements et devises
Supporter USD/CDF avec devise native, montant en unité mineure, taux de change et date/source si conversion. Paiements cash, Mobile Money, carte, split, partiel et crédit client selon les intégrations existantes. Ne jamais considérer une vente comme payée si le règlement est en attente. Remboursement traçable comme mouvement inverse.

### Plugins et entitlements
Le Core gratuit doit être réellement utile: profil fournisseur, présence commerciale de base, demandes entrantes, opérations/conversations de base, gestion de base organisation/utilisateurs et notifications. Les capacités avancées peuvent être activées par plugins/packs.
Plugins possibles: POS & Sales, Inventory, Finance & Cash, Procurement, CRM, BI, Workforce, Business AI & Automation.
Abonnement = contrat commercial; entitlement = droit fonctionnel/quota de l'organisation; permission = action autorisée pour un utilisateur; accès effectif = entitlement actif + permission + quota disponible. Plusieurs sources d'entitlement peuvent coexister; annuler une source ne révoque pas un droit encore accordé par une autre. Préserver données, historique et export après expiration.
Le pricing reste à tester localement; ne pas coder des prix arbitraires dans le cœur métier.

## Commerce Network
Réseau d'acheteurs, vendeurs, prestataires, organisateurs et logistique. Il orchestre recherche, comparaison, vérification, négociation, réservation/commande et fulfillment. Le produit ne doit pas retomber dans une grille de catalogue publique par défaut: l'intention exprimée déclenche les résultats pertinents.

## Noyau partagé
Identity, organizations, catalog, inventory, orders, payments, credits, conversations, audit et notifications sont partagés. Les canaux ne possèdent pas leur propre logique métier divergente.

## DRC et contexte opérationnel
Prévoir connectivité faible, fonctionnement offline limité, Mobile Money, USD/CDF, pratiques de vente en gros/détail, unités locales et multilinguisme. Les exigences fiscales/comptables (DGI, SYSCOHADA) doivent faire l'objet d'une analyse dédiée; ne jamais revendiquer une certification sans preuve.
