# Access, Plugins, Subscriptions & Credits
Version 2.0 | Spécification fonctionnelle et sécurité

## 1. Quatre concepts à ne pas confondre
- **Subscription:** contrat commercial (offre, durée, prix, renouvellement, état).
- **Entitlement:** droit effectif accordé à une organisation: fonctionnalité, capacité, volume ou quota.
- **Permission:** autorisation d'un utilisateur précis à effectuer une action précise dans un périmètre donné.
- **Effective access:** résultat du contrôle serveur combinant entitlement actif, permission de l'acteur, état du domaine et quota disponible.

Avoir un abonnement ne donne pas automatiquement tous les droits à chaque employé. Être administrateur d'une organisation ne contourne pas les règles système ou réglementaires.

## 2. Core et capacités
- Core doit permettre une utilisation réelle de base: profil fournisseur, présence commerciale de base, offres/catalogue de base, réception de demandes, conversations et opérations de base, interfaces WhatsApp/Web, membres/permissions de base, notifications essentielles.
- Les capacités avancées peuvent être vendues en plugins ou bundles.
- Intent-to-Action reste une capacité transversale du Core; certaines actions orchestrées peuvent consommer des crédits ou dépendre d'un entitlement.
- Ne pas bloquer une conversation ordinaire par manque de crédits.

## 3. Plugins Supplier OS — périmètre cible
1. POS & Sales Management
2. Inventory Management
3. Finance & Cash Management
4. Procurement & Supplier Management
5. CRM & Customer Intelligence
6. Business Intelligence
7. Workforce Management
8. Business AI & Automation

Smart Units & Flexible Selling est une capacité de POS & Sales avec dépendance Inventory, pas un plugin autonome. Product Intelligence et Intent-to-Action sont transversaux. Voice peut être une capacité/entitlement selon les coûts, mais la décision de packaging reste ouverte.

## 4. Bundles de travail (prix non décidés)
- **Business:** POS, Inventory, Finance, fonctions CRM de base.
- **Business Pro:** Business + Procurement, CRM avancé, Workforce, BI.
- **Intelligence:** ajout Business AI & Automation.
Ce sont des hypothèses de packaging à tester à Kinshasa, pas des offres tarifaires publiables. Monnaie de facturation USD/CDF, périodicité mensuelle/annuelle et tarifs: OPEN.

## 5. Facturation et portée
- Facturation portée par l'organisation, avec nombre de membres inclus; ne pas supposer une facturation par employé.
- Les capacités doivent fonctionner sur WhatsApp, Web et Mobile selon le périmètre du plugin; l'achat d'un plugin ne crée pas une interface métier distincte.
- Les plugins sont déployés, versionnés et maintenus par Trezutil. Il ne s'agit pas d'exécuter arbitrairement du code tiers téléversé par un utilisateur.
- Store doit expliquer capacité, dépendances, limites, données utilisées, prix, renouvellement, état et effets d'expiration.

## 6. Sources d'entitlement
Sources conceptuelles: CORE, PLUGIN, BUNDLE, PROMOTION, ADMIN_GRANT. Plusieurs sources peuvent accorder le même droit. Annuler une source ne révoque pas un droit encore accordé par une autre source active.

## 7. Cycle de vie conceptuel
`PENDING_PAYMENT, TRIALING, ACTIVE, PAST_DUE, GRACE_PERIOD, SUSPENDED, CANCELLED, EXPIRED`.
Les transitions, durée de grâce et conséquences doivent être configurées et auditées. Ne pas supposer qu'un paiement échoué coupe immédiatement l'accès.

## 8. Expiration et conservation
À expiration:
- bloquer les nouvelles actions premium selon politique;
- préserver les données historiques et la propriété des données;
- permettre consultation/export raisonnable selon droits;
- expliquer ce qui est suspendu;
- réactiver sans recréer ni perdre l'historique;
- ne jamais supprimer automatiquement les données métier du seul fait de l'expiration.
Durée légale de conservation et export réglementaire: OPEN.

## 9. Autorisation serveur
Pour chaque action: authentification, membership actif, tenant, rôle/permission, entitlement, quota, état de l'objet, politique de risque, confirmation et idempotence selon le cas. L'UI peut masquer une action mais ne remplace jamais le contrôle serveur.

## 10. Credits — principes
- Les crédits mesurent l'accès à des actions orchestrées de valeur, non les messages de chat.
- Chaque action facturable a un identifiant de tarif versionné, une règle d'estimation et une règle de débit.
- Afficher une estimation avant engagement lorsque pertinent.
- Débit atomique et idempotent; historique auditable.
- Définir les règles de remboursement de crédits sur échec, annulation et compensation.
- OPEN: catalogue des actions facturables, unités, prix, quotas gratuits, expirations, promotions, transferts, taxes et remboursement.

## 11. Permissions à définir par action
Matrice minimale à construire à partir des rôles réellement présents:
- lire les ventes/rapports;
- ouvrir/fermer caisse;
- enregistrer vente;
- appliquer remise;
- modifier prix;
- recevoir achat;
- ajuster stock;
- voir/exporter finance;
- initier paiement/remboursement;
- gérer employés et rôles;
- publier offre;
- vérifier fournisseur;
- gérer plugins/abonnement.
Ne pas inventer des rôles si le dépôt en possède déjà; mapper puis proposer les écarts.
