# Smart Units & Flexible Selling

## Objectif
Permettre au commerçant d'acheter, stocker et vendre un produit dans des unités différentes, y compris des mesures locales, sans fausser les quantités, le chiffre d'affaires ni l'historique de stock.

## Types de mesure à supporter progressivement
1. Comptage: pièce, bouteille, œuf.
2. Hiérarchie d'emballage: caisse de 24 bouteilles, carton de 12 paquets.
3. Mesure calibrée: verre de sucre, bol de riz.
4. Quantité variable: 1,75 kg de viande, 1,25 m de tissu.
5. Fraction/portion: demi-savon.
6. Bundle composite: ensemble de produits dont chaque composant est décrémenté.
7. Transformation/reconditionnement: sac vers petits sacs, avec pertes documentées.

## Modèle conceptuel
- Base stock unit: unité canonique de conservation (g, ml, piece, m).
- Purchase unit: unité d'achat (sac 50 kg, bidon 20 L, caisse).
- Selling unit: unité affichée au POS (kg, demi-kg, verre, bouteille).
- Conversion rule: ratio vers unité de base, type exact/calibré/approximatif, version, dates d'effet, auteur et statut.
- Calibration record: échantillons, moyenne/dispersion, méthode, opérateur, date, récipient et version.
- Sale line snapshot: libellé, unité vendue, quantité, prix, conversion/version, quantité base calculée et niveau de confiance.

## Exemples
- Sucre: achat sac 50 kg; stock en grammes ou kg; vente kg, demi-kg et verre.
- Huile: achat bidon 20 L; stock ml/L; vente bouteille, litre, demi-litre ou verre si calibré.
- Riz: sac 25/50 kg; vente kg, demi-kg, bol.
- Tissu: rouleau; vente au mètre et longueur décimale.
- Boissons: caisse de 24; réception de 5 caisses = 120 unités si le ratio du conditionnement est exact.

Les valeurs d'un verre ou d'un bol ne sont jamais universelles. Un verre de sucre peut varier selon récipient, remplissage, densité et méthode. Ne pas coder une conversion par défaut.

## Calibration
Le commerçant pèse plusieurs échantillons représentatifs. Le système enregistre les valeurs, calcule moyenne et dispersion, puis demande validation. Une conversion calibrée doit indiquer qu'elle est estimative. Si la variabilité dépasse un seuil configuré, demander pesée à chaque vente ou quantité manuelle. Recalibrer quand le récipient ou la méthode change.

## Ledger et précision
- Stock ledger immuable; mouvements d'entrée, vente, ajustement, retour, transfert, perte et transformation.
- Toute ligne de vente conserve le snapshot de conversion utilisé à la date de transaction.
- Ne jamais recalculer l'historique avec la dernière conversion.
- Stock en unité de base avec précision définie; argent en entier d'unité mineure.
- Éviter les nombres flottants binaires pour quantités critiques; choisir NUMERIC/decimal suivant les conventions du projet.
- Décrément atomique et idempotent; gestion de concurrence et politique explicite de stock négatif.
- Retour/annulation: mouvement inverse référant le mouvement initial, sans suppression.

## POS
L'écran doit offrir des actions rapides et configurables: 1 verre, ½ kg, 1 kg, 1 bouteille, etc. Afficher unité et prix clairement. La quantité de base déduite doit être visible au détail, pas imposée au client. Les mesures approximatives doivent être signalées à l'opérateur.

## Cas de tests
Ratios exacts, fractions, quantités variables, arrondis, calibration instable, recalibration, vente simultanée du dernier stock, retries réseau, doublons d'événement, retour après recalibration, bundle, transformation avec perte, unités incompatibles, prix par unité de vente et conversions multi-étapes.
