# Voice Interaction Engine

## Objectif
Permettre à un commerçant ou client d'exprimer une opération par note vocale ou dialogue oral, puis convertir la parole en intention structurée que les services métier vérifient avant exécution.

## Langues prioritaires à évaluer
Français, Lingala, Swahili, français-Lingala et français-Swahili. La prise en charge doit être mesurée sur de vrais échantillons consentis et représentatifs; ne pas annoncer une précision linguistique non mesurée.

## Modes
- Voice note asynchrone: enregistrer, envoyer, transcrire, interpréter, demander clarification, préparer une opération, confirmer.
- Conversation temps réel: streaming audio, réponses TTS, interruption/barge-in, état de session. À développer après validation du mode asynchrone.
- Push-to-talk: expérience de départ recommandée sur Web/Mobile.
- Wake word: expérimental et soumis aux limites OS. Ne pas promettre un assistant toujours à l'écoute lorsque l'application est fermée, notamment sur iOS.

## Pipeline
Capture consentie → upload/transcodage → détection de langue → ASR → extraction structurée → Product Intelligence → clarification → aperçu de l'opération → confirmation → commande déterministe → réponse audio/texte.

## Extraction commerciale
Produits, variantes, unités, quantités, prix énoncés, client, fournisseur, mode de paiement, dette/avance, date et intention. Les montants et identités doivent être confirmés lorsque la confiance est insuffisante. Les prix prononcés ne remplacent pas les règles de tarification et permissions.

## Sécurité et autorisation
- La voix ne constitue pas une authentification suffisante.
- Un appareil partagé doit conserver l'identité individuelle par session/PIN/biométrie.
- Les actions financières nécessitent les permissions normales et une confirmation explicite.
- Aucun audio ne doit être enregistré en arrière-plan sans action et indicateur visible.
- Durée de rétention audio configurable et minimale; politique de suppression claire.
- Chiffrement en transit et au repos selon les standards du projet; accès restreint aux transcriptions.

## Connectivité
Notes vocales: capture locale puis upload différé si autorisé; indiquer clairement « en attente de synchronisation ». Temps réel nécessite une connexion. Ne jamais annoncer une vente synchronisée tant que le serveur n'a pas confirmé.

## Qualité et évaluation
Construire un jeu de tests consenti, anonymisé et étiqueté. Mesurer WER/CER quand pertinent, précision des produits/quantités/montants, taux de clarification, taux de fausse exécution, latence et taux d'échec par langue/bruit/appareil. Le KPI prioritaire est la sécurité de l'exécution, pas uniquement la qualité de transcription.

## Déploiement progressif
1. Notes vocales françaises vers brouillon de vente.
2. Langues locales et code-switching.
3. POS/stock intégrés avec confirmation.
4. Réponse vocale.
5. Temps réel et wake entry points spécifiques aux plateformes après preuve technique.
