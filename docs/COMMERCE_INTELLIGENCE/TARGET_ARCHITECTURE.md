# Architecture cible Commerce Intelligence

## 1. Positionnement
Trezutil est une infrastructure qui transforme les intentions commerciales en opérations. L'expérience est conversationnelle et omnicanale; le système métier reste déterministe. L'utilisateur n'a pas à comprendre les modules internes.

## 2. Chaîne logique
`Channel → Conversation/Interaction → Intent Understanding → Context Resolution → Plan → Capability Resolution → Policy/Entitlement Check → Confirmation → Domain Command → Result → Audit/History`

- Channels: WhatsApp, Web, Mobile; interfaces POS rapides pour les tâches répétitives.
- Interaction: texte, boutons, médias, audio; conserve identité du canal et corrélation.
- Understanding: extraction structurée de l'objectif, entités, contraintes, langue et confiance.
- Context: organisation, établissement, employé, conversation, catalogue, disponibilité et historique autorisé.
- Planning: étapes typées, dépendances, préconditions et risques.
- Capability resolution: services/plugins réellement disponibles; ne jamais simuler une intégration.
- Policy: permissions utilisateur, état de l'organisation, entitlements, quotas, limites et règles métier.
- Confirmation: requise selon risque; explicite, contextualisée, limitée dans le temps.
- Execution: commandes métier déterministes via services existants.
- Result: état réel, référence, erreurs récupérables, historique et notifications.

## 3. Frontières
**IA**: classification, extraction, désambiguïsation, résumé, génération de questions, proposition de plan, transcription et formulation de réponse.

**Services métier**: validation, prix, taxes, stock, réservations, commandes, paiements, crédits, remboursements, autorisations, numérotation, écritures comptables et transitions d'état.

**Orchestration**: séquence les capacités et garde l'état de l'opération; ne remplace pas les domaines métier.

## 4. Modules logiques
- Product Intelligence: résolution d'entités produits et variantes.
- Unit & Measurement: conversions et calibrations commerciales.
- Voice Interaction: capture/transcription/TTS/temps réel.
- Intent-to-Action: orchestration et politique.
- Supplier OS: opérations internes du commerçant.
- Commerce Network: recherche, comparaison, vérification, négociation, réservation/commande et fulfillment multi-acteurs.

Ces noms ne prescrivent pas de nouveaux microservices. Dans l'architecture actuelle, privilégier un modular monolith et des interfaces internes, sauf preuve qu'une séparation est nécessaire.

## 5. Données et isolation
Chaque commande est liée à un actor, organization, channel, correlation_id et idempotency_key lorsque pertinent. Les données d'un fournisseur ne sont pas visibles à un autre. L'accès au contexte est filtré par permissions et consentements.

## 6. Résilience
- Outbox transactionnelle pour publier des événements.
- Retries bornés avec backoff; idempotence de bout en bout.
- Timeouts et circuit breakers pour fournisseurs externes.
- Dégradation contrôlée: si IA/ASR indisponible, permettre saisie manuelle; si réseau indisponible, file locale uniquement pour opérations supportées.
- Aucune confirmation client ne doit être présentée comme succès tant que le domaine n'a pas confirmé l'opération.

## 7. Observabilité
Tracer correlation_id, operation_id, actor/org pseudonymisés, capability, durée, état, erreurs et modèle/version IA. Ne pas journaliser contenu sensible complet. Mesurer taux de résolution correcte, ambiguïtés, annulations, échecs d'exécution, latence et coût par action.

## 8. Décisions à confirmer par audit
Le choix du stockage, broker, moteur de recherche, cache, framework d'API, structure de packages, provider IA et schéma d'événements doit suivre l'existant du dépôt. Cette spécification ne force aucune technologie.
