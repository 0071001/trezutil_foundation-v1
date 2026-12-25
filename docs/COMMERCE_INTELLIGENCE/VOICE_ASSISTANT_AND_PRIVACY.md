# Voice Interaction & Trezy Assistant — Functional, Platform and Privacy Specification
Version 2.0 | Spécification cible

## 1. Objectif
Permettre aux acheteurs et fournisseurs d'utiliser Trezutil naturellement par la voix, notamment pour rechercher, publier, préparer et enregistrer des opérations commerciales. La voix est une interface vers les mêmes services métier, jamais un moteur transactionnel autonome.

## 2. Langues et évaluation
Priorités de conception: français, lingala, swahili, mélanges français-lingala et français-swahili. L'architecture doit permettre d'ajouter d'autres langues.
Évaluer avec des échantillons représentatifs: accents, débit, bruit de boutique, noms de produits locaux, chiffres, montants, unités, noms propres et alternance de langues. Publier des mesures par tâche et langue (WER/transcription, exactitude des entités, taux de correction, réussite opérationnelle). Ne pas annoncer une précision non mesurée.
Conserver un lexique métier par organisation avec validation/correction des alias.

## 3. Parcours note vocale asynchrone
1. Réception audio et validation format/taille/durée.
2. Consentement et politique de traitement applicables.
3. Transcription et détection de langue; signaler l'incertitude.
4. Extraction structurée: intention, produits, variantes, unités, quantités, prix, devise, mode et montant de paiement, client éventuel.
5. Résolution dans le catalogue et le contexte organisationnel.
6. Questions ciblées sur les champs ambigus ou manquants.
7. Prévisualisation de la vente/demande: chaque ligne, unité, conversion, prix et total.
8. Confirmation utilisateur selon le risque.
9. Services métier enregistrent vente/paiement/stock avec idempotence.
10. Retour vocal/texte dans la langue appropriée et référence de l'opération.

## 4. Exemple de vente vocale
Entrée: « J'ai vendu deux bouteilles de Regina d'un litre à 3 dollars chacune, payé cash. »
Le système doit identifier la variante exacte, confirmer que le prix est autorisé, vérifier la quantité disponible si stockable, calculer le total avec arithmétique déterministe, montrer le brouillon et demander validation selon politique. Si « Regina » correspond à plusieurs formats, demander le format. « Cash » ne peut être enregistré comme paiement reçu qu'après validation explicite de l'opérateur autorisé.

## 5. Modes d'interaction
- **Push-to-talk:** mode universel V1 sur Web/Mobile.
- **Voice note:** mode asynchrone, notamment WhatsApp.
- **Realtime voice:** conversation avec interruption/barge-in, à livrer seulement lorsque la stack et les coûts le permettent.
- **Wake phrase “Trezy”:** souhait produit, mais contraintes OS. Android peut permettre une expérimentation avec service visible et permissions explicites; iOS ne doit pas promettre une écoute permanente lorsque l'app est fermée/suspendue. Prévoir Siri Shortcuts/App Intents, Action Button ou widgets lorsque supportés.
Le V1 doit rester utile sans wake word.

## 6. Architecture logique
Canal → Voice Interaction (audio, transcription, TTS, langue) → Intent-to-Action → services métier (catalogue, ventes, paiements, stock, missions). Les providers sont derrière des interfaces et interchangeables. L'audio n'est pas une source d'autorité pour prix, stock ou règlement.

## 7. Identité et équipe
Un assistant peut partager le contexte organisationnel, mais chaque action est autorisée pour l'employé connecté. Sur appareil partagé, exiger session/PIN/biométrie ou autre mécanisme de plateforme pour les actions sensibles. La reconnaissance vocale seule ne suffit pas à autoriser paiement, remboursement ou modification critique.

## 8. Confidentialité et sécurité
- Indicateur visible lorsque le micro enregistre/écoute.
- Pas d'enregistrement caché.
- Audio envoyé uniquement après activation claire.
- Limiter conservation audio; définir suppression, accès, consentement et sous-traitants.
- Ne pas écrire audio brut ou transcription sensible dans les logs techniques standards.
- Les permissions micro/notifications sont demandées au moment où la fonctionnalité en a besoin.
- Expliquer clairement traitement local vs distant.
OPEN: durées de conservation, régions d'hébergement, providers STT/TTS, base légale et consentement par marché.

## 9. Dégradation gracieuse
Si transcription ou provider échoue: demander répétition, proposer saisie texte ou transfert humain. Si réseau faible: enregistrer une note locale et la transmettre plus tard si la plateforme le permet; ne pas promettre du temps réel offline.
