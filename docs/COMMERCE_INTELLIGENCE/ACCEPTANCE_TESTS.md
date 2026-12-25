# Acceptance Tests — Commerce Intelligence & Supplier OS
Version 2.0 | Scénarios Given / When / Then de référence

Ces scénarios définissent le comportement attendu. Ils ne prétendent pas que les fonctionnalités existent déjà. Les tests doivent être adaptés aux fixtures, conventions et frameworks du dépôt après audit.

## A. Product Intelligence
1. **Variante unique** — Given un catalogue contenant Regina 1L unique, When l'utilisateur demande « deux bouteilles Regina de 1 litre », Then la résolution retourne le SKU exact, la quantité 2 et l'unité bouteille, sans inventer prix ou stock.
2. **Marque ambiguë** — Given plusieurs formats Regina, When l'utilisateur demande « deux Regina », Then le système pose une question ciblée sur le format.
3. **Produit absent** — Given aucun produit correspondant, When la recherche est faite, Then aucun SKU n'est inventé; le système propose recherche élargie ou création de brouillon autorisée.
4. **Alias local** — Given alias « mafuta Regina » validé pour un SKU, When la demande arrive en swahili/français mélangé, Then l'alias est proposé avec provenance et niveau de confiance.
5. **Contexte périmé** — Given une ancienne référence dans la conversation, When plusieurs produits peuvent correspondre, Then le système demande clarification.

## B. Smart Units
6. **Sachet/vrac** — Given sucre stocké en kg et conversion verre calibrée, When une vente d'un verre est confirmée, Then le ledger est décrémenté de la quantité de base correspondant à la version active.
7. **Conversion non calibrée** — Given un verre sans calibration, When le vendeur veut vendre « un verre », Then le système n'affirme pas une quantité précise; il exige configuration/estimation explicitement marquée ou saisie manuelle selon politique.
8. **Version historique** — Given une conversion modifiée après une vente, When l'historique est consulté, Then la vente conserve l'ancienne conversion et le mouvement d'origine.
9. **Retour** — Given une vente avec conversion, When retour autorisé, Then le mouvement inverse référence la vente et sa conversion snapshot.
10. **Concurrence** — Given deux ventes simultanées du dernier stock, When les deux sont confirmées, Then une politique atomique empêche ou signale le dépassement sans solde silencieusement incohérent.

## C. Intent-to-Action
11. **Recherche sans confirmation** — Given une demande de comparaison non engageante, When l'utilisateur l'envoie, Then recherche et comparaison peuvent démarrer sans confirmation préalable.
12. **Engagement protégé** — Given un panier prêt, When le système s'apprête à créer commande ferme ou paiement, Then il présente un récapitulatif et exige confirmation explicite.
13. **Payload modifié** — Given une confirmation émise pour un montant/produit donné, When payload change, Then la confirmation est invalidée.
14. **Confirmation expirée** — Given une confirmation expirée, When l'exécution est tentée, Then elle est rejetée et un nouveau consentement est demandé.
15. **Retry idempotent** — Given une mutation avec clé déjà traitée, When la même demande est rejouée, Then aucune deuxième mutation ni débit n'est créé.
16. **Permission retirée** — Given l'utilisateur perd son rôle avant exécution, When le plan confirmé est exécuté, Then le serveur refuse et journalise le refus.
17. **Capacité absente** — Given provider/plugin indisponible, When l'action est demandée, Then Trezutil explique l'indisponibilité et ne simule pas de succès.

## D. Supplier OS / POS
18. **Vente sans commande** — Given un employé POS autorisé, When une vente physique est finalisée, Then une Sale est créée sans Order artificielle.
19. **Commande vers vente** — Given une commande Trezutil confirmée, When elle est finalisée par le fournisseur, Then la vente conserve la référence de commande et snapshots.
20. **Canaux unifiés** — Given ventes POS, WhatsApp et manuelles, When le rapport est calculé, Then chaque vente est comptée une fois avec canal source.
21. **Paiement partiel** — Given une vente à 10 USD, When 4 USD sont reçus, Then 4 USD sont alloués, solde restant 6 USD et état non payé/partiel.
22. **Paiement en attente** — Given un paiement Mobile Money pending, When le rapport est consulté, Then le montant n'est pas présenté comme encaissé.
23. **Multi-devise** — Given vente en CDF et rapport en USD, When conversion autorisée, Then le rapport affiche taux/date/source et ne réécrit pas la vente historique.
24. **Session de caisse** — Given caisse fermée, When vente exige session ouverte selon politique, Then opération refusée ou chemin alternatif explicite.

## E. Entitlements et crédits
25. **Chat sans crédits** — Given solde crédits nul, When l'utilisateur pose une question ordinaire, Then la conversation reste disponible.
26. **Action facturable** — Given action avec coût versionné, When l'utilisateur accepte et exécution démarre, Then débit unique et auditable.
27. **Deux sources d'accès** — Given entitlement accordé par bundle et plugin, When plugin est annulé, Then accès reste si bundle toujours actif.
28. **Expiration** — Given plugin expiré, When l'utilisateur consulte ses données historiques, Then données restent accessibles selon politique; action premium est bloquée.
29. **Permission insuffisante** — Given abonnement actif mais permission employé absente, When employé lance action, Then serveur refuse.

## F. Offline
30. **Vente en attente** — Given réseau absent, When POS enregistre une vente offline, Then elle est PENDING_SYNC et non présentée comme serveur-confirmée.
31. **Retry** — Given file sync avec timeout, When le client réessaie, Then la même clé idempotente est réutilisée.
32. **Conflit de stock** — Given deux terminaux offline vendent dernière unité, When synchronisation, Then politique explicite et audit; aucune opération n'est effacée.
33. **Prix modifié** — Given prix local snapshot différent du prix serveur, When synchronisation, Then politique de conflit s'applique sans modification silencieuse.

## G. Voice & privacy
34. **Code-switching** — Given note vocale français-lingala, When traitée, Then les entités candidates et incertitudes sont visibles et les mesures de qualité sont enregistrées.
35. **Chiffres incertains** — Given transcription incertaine d'un prix/quantité, When préparation d'opération, Then clarification obligatoire avant engagement.
36. **Micro** — Given mode voix inactif, When l'utilisateur n'a pas activé le micro, Then aucun enregistrement caché ne démarre.
37. **Action sensible** — Given commande vocale de remboursement, When utilisateur est authentifié mais sans confirmation forte/permission, Then refus ou demande de validation conforme à la politique.

## H. Audit / isolation
38. **Tenant isolation** — Given un utilisateur d'org A, When il tente d'accéder à un SKU/vente de org B, Then accès refusé sans divulgation.
39. **Audit** — Given ajustement stock, When opération réussit, Then acteur, raison, valeur avant/après, référence et corrélation sont traçables.
40. **No silent deletion** — Given vente confirmée, When correction demandée, Then écriture compensatoire auditable plutôt que suppression.
