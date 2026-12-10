# Trezutil Entreprises : s'approvisionner avec au moins trois factures pro forma

Conception, 2026-12-10. Rien n'est encore construit.

## 1. Le besoin

Une entreprise, une ONG ou un organisme exprime un besoin, reçoit les pro forma d'au moins trois fournisseurs, les compare, choisit, et garde un dossier qu'un auditeur peut relire. Trezutil apporte les fournisseurs, la discipline de la procédure et la preuve.

## 2. Réglementation : ce qui est établi et ce qui ne l'est pas

| Point | État |
|---|---|
| Marchés publics : loi n° 10/010 du 27 avril 2010 ; manuel de procédures, décret n° 23/12 du 3 mars 2023 | existence confirmée par la recherche |
| Seuils : décret n° 10/34 de 2010, révisés par arrêté du Budget en janvier 2022 | révision rapportée par une source secondaire |
| Sous le seuil, comparaison d'au moins trois factures pro forma | source secondaire, **article non lu** |
| Publication de l'attribution sur le site de l'ARMP | source secondaire, **non vérifié** |
| Délais, procès-verbal, comité, pièces exigées, conservation | **non trouvé** |
| Facture normalisée DGI obligatoire pour les assujettis à la TVA | page de la DGI et sources secondaires ; date d'effet non vérifiée |

Les textes officiels n'ont pas pu être ouverts. Conséquences :

- Aucune règle légale n'est écrite en dur : nombre minimal d'offres, délais, seuils et niveaux d'approbation sont des **réglages** de chaque organisation.
- Trezutil ne se déclare pas « conforme à la loi » tant qu'un spécialiste des marchés publics n'a pas relu le parcours et les modèles avec les textes.
- Une entreprise privée n'est en principe pas soumise à la loi des marchés publics : sa règle des trois pro forma vient de sa politique interne ou d'un bailleur. Un organisme public a des formalités que l'outil prépare mais ne remplace pas. À confirmer par le spécialiste.
- Trezutil produit des pro forma, bons de commande et procès-verbaux. Il **n'émet pas** de facture normalisée : le fournisseur la joint.

## 3. Le profil « Entreprise acheteuse »

Il s'ajoute à une organisation existante (la même peut acheter et vendre).

- Identité : raison sociale, forme, RCCM, Id. Nat., NIF, adresse, logo (repris sur les documents).
- Équipe et rôles : **demandeur** (exprime le besoin), **acheteur** (consulte), **approbateur** (valide, avec un plafond), **finance** (réception et facture), **auditeur** (lecture seule).
- Politique d'achat : nombre minimal d'offres (3 par défaut), délai minimal de réponse, offres scellées, qui approuve selon le montant, dérogations autorisées.

## 4. Le parcours

| Étape | Contenu | Règles tenues par le code |
|---|---|---|
| 1. Besoin | lignes (désignation, quantité, unité, spécifications, pièces jointes), lieu et date de livraison, devise, budget estimé | le budget n'est jamais visible des fournisseurs |
| 2. Validation du besoin | selon la politique | pas d'auto-approbation |
| 3. Consultation | au moins N fournisseurs : proposés par Trezutil ou **invités par l'entreprise** (numéro WhatsApp ou e-mail) | impossible de lancer sous N ; le critère de choix et sa pondération sont fixés ici |
| 4. Pro forma | le fournisseur remplit ligne par ligne : prix, TVA, délai, validité, conditions de paiement, PDF signé facultatif | **scellées** : ni l'acheteur ni les concurrents ne voient un prix avant la date limite |
| 5. Ouverture | à la date limite, avec le relevé des invités, réponses et heures | moins de N offres : prolonger, relancer, ou déroger avec motif écrit et approbation |
| 6. Comparaison | tableau ligne par ligne, conformité, HT / TVA / TTC, délais, écarts au budget | les montants sont recalculés par le serveur |
| 7. Attribution | choix et justification ; déclaration d'absence de conflit d'intérêts | justification obligatoire si ce n'est pas le moins cher ; approbation par une autre personne |
| 8. Bon de commande | numéroté, envoyé au retenu ; les autres sont informés | accepter ou refuser par le fournisseur |
| 9. Réception et facture | réception totale ou partielle avec réserves ; facture normalisée jointe | écart entre commande, réception et facture signalé |
| 10. Dossier d'audit | un PDF et une archive : demande, invitations, pro forma, tableau, procès-verbal, approbations, bon, réception, facture | journal en ajout seul ; rien ne se modifie après l'ouverture |

## 5. Sécurité et confiance

- Le secret des offres est appliqué par le serveur, pas par l'écran. Un administrateur de la base pourrait encore lire : à dire honnêtement, et à chiffrer en lot ultérieur si exigé.
- Invitation d'un fournisseur non inscrit : lien signé, à usage limité, expirant ; il s'inscrit avec son numéro (inscription WhatsApp) et répond.
- Un membre de l'organisation fournisseuse ne peut ni approuver ni voir côté acheteur la même consultation (conflit d'intérêts évident bloqué ; la collusion cachée n'est pas détectable).
- Numérotation sans trou des documents, horodatage serveur, empreinte des pièces jointes.

## 6. Réutilisation et nouveautés

Réutilisé : organisations et équipes, vérification des fournisseurs et leurs documents, inscription et messages WhatsApp, journal d'audit. Le moteur de négociation reste tel quel (prix sur une offre publiée) : une consultation formelle a d'autres règles (offres scellées, lignes libres), elle a son module `procurement` et ses tables `procurement_*`.

## 7. Lots

1. **La consultation complète** : profil acheteur, besoin, invitations (dont fournisseurs externes), pro forma scellées, ouverture, comparaison, attribution justifiée et approuvée, procès-verbal PDF.
2. **L'exécution** : bon de commande, réception, facture, dossier d'audit exportable, approbations à plusieurs niveaux.
3. **WhatsApp et confort** : réponses et approbations dans le chat, relances, modèles de besoins, fournisseurs suggérés.
4. **Pilotage** : dépenses par catégorie, délais, fournisseurs, exports comptables.

## 8. Risques

- **Presque aucun fournisseur réel en base aujourd'hui** : sans invitation de fournisseurs externes, trois offres sont impossibles.
- Inviter hors fenêtre de 24 h exige un modèle WhatsApp approuvé de type « utilitaire » ; le modèle actuel est classé « marketing » par Meta.
- Promettre une conformité non vérifiée exposerait Trezutil et ses clients.

## 9. Décisions à prendre

| Question | Proposition |
|---|---|
| Public visé d'abord | entreprises privées et ONG ; organismes publics après relecture juridique |
| Fournisseurs externes invités par l'acheteur | oui, indispensable |
| Prix pour l'entreprise | gratuit pendant le pilote ; tarif à décider |
| Paiement des commandes d'entreprise | hors plateforme (virement, comme aujourd'hui), seulement enregistré |
