# Channel Journeys — WhatsApp, Web, Mobile & POS
Version 2.0 | Parcours de référence cross-channel

## 1. Règle structurante
Les canaux sont des interfaces d'une même plateforme. Une conversation commencée sur WhatsApp peut être poursuivie sur Web/Mobile si l'identité, le consentement, les règles de session et le contexte le permettent. Ne pas dupliquer le moteur métier par canal.

## 2. WhatsApp — acheteur
1. L'utilisateur exprime un besoin en texte, note vocale, image ou lien.
2. Trezutil détecte langue et intention; conserve le contexte autorisé.
3. Le moteur recherche les offres réelles, filtre selon contraintes, fraîcheur et confiance.
4. Il présente une synthèse et un comparateur concis, avec différences explicites.
5. Il demande une précision seulement si elle change le résultat (ex. marque/format ambigus).
6. Il prépare une demande, commande ou réservation.
7. Avant engagement, il récapitule article/variante, quantité/unité, prix, devise, vendeur, livraison/visite, frais, conditions et délai connus.
8. Confirmation explicite puis exécution par les services métier.
9. Le suivi affiche uniquement des statuts confirmés par les domaines ou partenaires.
10. Transfert humain possible, avec contexte et audit.

## 3. WhatsApp — fournisseur
Le fournisseur peut:
- créer ou corriger une offre par texte, photo ou voix;
- recevoir des demandes et commandes;
- répondre, négocier et confirmer selon permissions;
- consulter des indicateurs autorisés;
- enregistrer une vente physique par conversation ou message vocal lorsque la fonctionnalité est active;
- gérer les disponibilités et opérations de base.
Pour une vente vocale, le système extrait lignes, unités, quantités, prix et paiements, présente un brouillon, résout les ambiguïtés, puis demande confirmation avant l'enregistrement ferme.

## 4. Web et Mobile — acheteur
- Même conversation, opérations et données métier.
- UI peut proposer filtres, comparateur, carte, galerie et boutons d'action en complément du langage naturel.
- L'utilisateur ne doit pas devoir refaire une recherche simplement parce qu'il change de canal.
- Les confirmations sont explicites et liées à l'opération; les notifications de canal ne sont pas elles-mêmes une preuve de paiement.

## 5. Supplier OS — Web/Mobile
Navigation fonctionnelle cible: vue d'ensemble, ventes, caisse, produits, stock, achats, clients, finance, personnel, rapports, automatisations, opérations, paramètres. Cette liste est une carte d'information, non une obligation de construire un dashboard complexe d'emblée.
- POS rapide: rechercher/scanner article, choisir unité/quantité, appliquer prix/remise autorisés, choisir paiement, récapituler, valider, imprimer/partager reçu si disponible.
- Mode caisse: ouvrir session, enregistrer opérations, clôturer avec rapprochement et écarts.
- Tous les canaux alimentent les mêmes ventes et mouvements; une vente externe peut être saisie manuellement sans être attribuée à Trezutil.
- V1: une organisation, un établissement; plusieurs membres, terminaux et caisses selon modèle existant.

## 6. Négociation et opérations
La négociation garde une trace des offres, contre-offres, échéances, acteurs et décisions. Une opération orchestrée peut afficher étapes, événements, blocages, instructions et actions disponibles (pause/reprise/arrêt) seulement si le moteur supporte réellement ces transitions.

## 7. Synchronisation de contexte
Partager le contexte utile, pas tous les messages sans discernement. Respecter consentement, confidentialité, appartenance org, permissions et durée de conservation. Un contexte d'une organisation ne doit jamais fuiter vers une autre.

## 8. Notifications
Une notification est un signal, pas une mutation métier. Les webhooks entrants doivent être authentifiés, dédupliqués et traités de façon idempotente. Les notifications d'état sensibles s'appuient sur l'état autoritaire du backend.

## 9. Accessibilité et connectivité
- Expérience texte légère et progressive.
- Voice notes asynchrones privilégiées lorsque réseau faible; interaction temps réel seulement si connectivité suffisante.
- États de chargement, attente provider, hors ligne, synchronisation et échec explicitement visibles.
- Ne jamais présenter une action locale non synchronisée comme confirmée par le serveur.
