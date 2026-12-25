# Open Decisions — Points à arbitrer avant implémentation
Version 2.0 | Registre vivant

## Règle
Un point ouvert n'est pas une permission pour Claude Code de choisir seul. Pour chaque item, proposer options, impacts, recommandation argumentée et demander décision au propriétaire produit. Toute hypothèse temporaire doit être explicitement étiquetée et ne peut modifier un contrat public ou une donnée de production.

## Produit / commercial
- **OD-001 — Tarification plugins:** prix USD/CDF, mensuel/annuel, période d'essai, bundles finaux.
- **OD-002 — Crédits:** catalogue précis des actions facturables, coût unitaire, quotas gratuits, expiration, promotions, remboursement sur échec.
- **OD-003 — Limites Core:** quotas et fonctionnalités gratuites exactes.
- **OD-004 — Voice packaging:** voix incluse dans Core ou entitlement premium; limites d'usage.
- **OD-005 — Frais réseau:** commission transactionnelle, frais de service et responsabilité des remboursements.

## Métier / RDC
- **OD-006 — Fiscalité et facturation:** exigences DGI, SYSCOHADA, numérotation et mentions des pièces; obtenir validation spécialisée avant prétention de conformité.
- **OD-007 — Arrondis et change:** règles de précision, taux USD/CDF, sources, date d'application, arrondi.
- **OD-008 — Paiement cash:** preuves, droits de validation, rapprochement, annulation et remboursement.
- **OD-009 — Stock offline:** allocation par terminal, autorisation stock négatif, conflits.
- **OD-010 — Smart Units:** procédure de calibration, tolérances, seuils d'alerte et traitement des estimations.
- **OD-011 — Politique réservation:** durée de blocage stock, expiration, acompte, no-show et annulation.

## Technique / fournisseur
- **OD-012 — Speech providers:** STT/TTS, langues couvertes, hébergement, coûts, fallback.
- **OD-013 — Wake word:** périmètre Android expérimental, intégration iOS supportée, limites produit.
- **OD-014 — Realtime voice:** provider, latence, interruption, coût et seuil qualité.
- **OD-015 — Offline storage:** choix technique selon clients et capacités existantes.
- **OD-016 — Recherche produit:** moteur lexical/vectoriel, index et stratégie d'alias selon architecture réelle.
- **OD-017 — Event transport:** Kafka, outbox, broker ou mécanisme existant; ne pas introduire un nouveau bus sans preuve.
- **OD-018 — Durées de conservation:** audio, transcription, opérations, logs et exports.
- **OD-019 — Régions et sous-traitants:** résidence des données, transferts et consentement.

## Organisation / UX
- **OD-020 — Rôles:** matrice finale par action, après audit des rôles existants.
- **OD-021 — Multi-établissement:** date de passage au multi-sites; V1 limité à un établissement.
- **OD-022 — Reçus:** format, impression, partage WhatsApp, obligations légales.
- **OD-023 — Human handoff:** équipe, horaires, SLA, files, escalade.
- **OD-024 — Confiance:** signaux publics/privés, seuils, recours et modération.
- **OD-025 — Commerce Network:** verticales prioritaires après commerce de détail et séquencement Kinshasa.

## À décider uniquement après audit du dépôt
- Noms définitifs des tables, packages, endpoints, événements et enums.
- Outil de migration, numéro de migration, framework de test, fournisseur IA.
- Existence et maturité des entitlements, credits ledger, inventory ledger, operations/missions.
- Toute refonte d'architecture ou extraction de microservice.
