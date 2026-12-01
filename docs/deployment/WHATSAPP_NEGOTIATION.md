# Négocier un prix sur WhatsApp

Pour les personnes qui exploitent Trezutil. Les règles de négociation sont celles du site
(`docs/architecture/NEGOTIATION_ENGINE.md`) : WhatsApp n'ajoute qu'une façon de les utiliser. Aucun modèle d'IA
n'intervient dans ce dialogue.

## Parcours de l'acheteur

1. Ouvrir une offre, puis toucher « Négocier le prix » (ou écrire « négocier », ou choisir « Négocier un prix » dans le
   menu). Jusqu'à 5 offres d'une même monnaie à la fois.
2. Indiquer la quantité, le prix souhaité par unité et le maximum accepté.
3. Confirmer : la demande part (48 h pour répondre, 2 contre-propositions automatiques au plus, entre le prix souhaité
   et le maximum).
4. « mes négociations » affiche les demandes et les offres numérotées ; puis « accepter 1 », « refuser 1 »,
   « proposer 28 pour 1 » ou « annuler la négociation 1 ».
5. L'offre acceptée crée la commande au prix convenu ; le paiement mobile money est proposé dans la conversation.

Chaque envoi, acceptation, refus, contre-proposition ou annulation attend un « oui » à une phrase qui dit ce qui va
être fait. Le maximum n'apparaît dans aucun message au fournisseur ; il est visible de l'acheteur dans sa conversation.

## Alertes à l'acheteur

Pour une demande lancée depuis WhatsApp, le service de conversation écrit à l'acheteur quand un fournisseur répond,
renonce, ou que la demande expire (contrôle toutes les 30 secondes, table `whatsapp_negotiation_notices`).

- WhatsApp n'accepte un message libre que dans les **24 h** suivant le dernier message de la personne. Au-delà, l'envoi
  est refusé : il est tenté 5 fois, puis abandonné (journal « WhatsApp negotiation notice not delivered »).
  « mes négociations » donne toujours la situation. Prévenir au-delà de 24 h demande un modèle WhatsApp approuvé.
- Un arrêt entre l'envoi et son enregistrement peut faire annoncer deux fois la même réponse.
- « stop », écrit quand aucune question n'attend de réponse, arrête les alertes de négociation de cette personne. Le
  résultat d'un paiement qu'elle lance reste annoncé.

## Ce qu'il faut pour que cela serve en production

- **Des offres réelles** : les offres de démonstration ne négocient pas.
- **Des fournisseurs qui regardent leur espace** : sans le modèle WhatsApp `NEGOTIATION_WHATSAPP_TEMPLATE`, ils ne sont
  avertis que dans leur portail.

## Limites

- Le fournisseur ne répond pas encore depuis WhatsApp : il utilise le portail.
- Délai (48 h) et nombre de tours (2) ne se choisissent pas depuis WhatsApp ; ils se choisissent sur le site.
- La négociation ne consomme pas de crédits, comme sur le site.
- Le maximum de l'acheteur fait partie de l'historique de sa conversation : si un modèle d'IA est activé, un message
  ultérieur peut lui transmettre cet historique. Le fournisseur n'y a jamais accès.
