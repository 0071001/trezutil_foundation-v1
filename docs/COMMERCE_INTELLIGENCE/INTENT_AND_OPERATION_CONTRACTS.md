# Intent-to-Action — Contracts, Safety & Operation Lifecycle
Version 2.0 | Contrat fonctionnel cible

## 1. Responsabilité
Intent-to-Action est une capacité centrale partagée, pas un plugin payant. Elle transforme les demandes exprimées par texte, voix, image, lien ou action UI en plans d'opérations contrôlés. Elle n'est pas propriétaire des transactions métier: elle orchestre les domaines autorisés.

## 2. Pipeline obligatoire
1. **Ingress:** identifier canal, utilisateur, conversation, organisation/établissement/terminal si disponibles.
2. **Normalize:** convertir le contenu en représentation commune; conserver provenance et langue.
3. **Interpret:** produire intention candidate, entités candidates, contraintes et ambiguïtés.
4. **Resolve:** relier les entités à des IDs réels du catalogue, des acteurs, lieux ou objets autorisés.
5. **Validate:** le backend vérifie existence, tenant, état, disponibilité, permission, entitlement, quota, politique de risque et préconditions.
6. **Plan:** produire un plan typé, versionné, avec effets attendus, coûts/credits estimés et étapes.
7. **Clarify:** demander uniquement les informations nécessaires lorsqu'une ambiguïté affecte le résultat.
8. **Confirm:** demander confirmation explicite pour toute action engageante; lier l'approbation au hash/version du payload.
9. **Execute:** appeler les services métier déterministes par contrats internes.
10. **Observe:** enregistrer événements, résultats, erreurs et compensations.
11. **Report:** répondre avec résultat réel, éléments non réalisés et prochaine étape.

## 3. Enveloppe conceptuelle d'intention
Champs recommandés, à adapter aux conventions existantes:
- `intent_id`, `schema_version`;
- `actor_id`, `organization_id`, `conversation_id`, `channel`;
- `intent_type`, `goal`, `entities[]`, `constraints{}`;
- `confidence`, `missing_information[]`, `source_provenance`;
- `created_at`, `expires_at`, `correlation_id`.
Le score de confiance n'autorise jamais à contourner les validations métier.

## 4. Plan d'opération
Chaque plan doit décrire:
- résultat visé;
- étapes typées et dépendances;
- objets touchés;
- effets de bord prévus;
- permissions/entitlements/quota requis;
- coût en crédits éventuel et méthode de calcul;
- préconditions et risques;
- exigences de confirmation;
- stratégie d'idempotence et de reprise;
- version/hash du payload;
- état et horodatages.
Ne pas exposer au client un plan qui prétend réserver, payer ou modifier avant exécution effective.

## 5. États conceptuels
`RECEIVED → INTERPRETING → NEEDS_CLARIFICATION | READY_FOR_REVIEW → AWAITING_CONFIRMATION → AUTHORIZED → EXECUTING → SUCCEEDED | PARTIALLY_SUCCEEDED | FAILED | CANCELLED | EXPIRED`.
États additionnels possibles: `PAUSED`, `RETRY_WAIT`, `NEEDS_HUMAN`, à n'utiliser que si le moteur d'opération existant sait les gérer.
- Une modification des paramètres significatifs invalide la confirmation.
- Une opération expirée ne peut être exécutée avec une ancienne confirmation.
- Un retry doit être idempotent.
- Les étapes achevées restent traçables même si une étape ultérieure échoue.
- Les compensations sont explicites; ne pas prétendre à un rollback atomique de plusieurs systèmes externes.

## 6. Matrice de confirmation
| Action | Politique minimale |
|---|---|
| Recherche, découverte, comparaison non engageante | Peut démarrer sans confirmation |
| Vérification non engageante | Selon coût, confidentialité et quota; informer si nécessaire |
| Préparation d'un brouillon ou d'un panier | Pas d'engagement; montrer le brouillon |
| Publication visible à des tiers | Confirmation avant publication |
| Commande ferme, réservation engageante, acceptation d'offre | Confirmation explicite |
| Paiement, remboursement, transfert, engagement financier | Confirmation explicite et validation serveur |
| Annulation avec frais/conséquence financière | Confirmation explicite |
| Ajustement de stock ou correction de caisse | Permission renforcée, raison et audit; confirmation selon risque |

## 7. Confirmation sûre
Le backend émet un objet de confirmation opaque ou un identifiant sécurisé qui lie:
- acteur et organisation;
- opération et étape;
- payload canonique/hash;
- montant/devise/quantité/objet exact;
- date d'expiration;
- canal et méthode d'approbation.
L'exécution vérifie que le payload n'a pas changé, que l'utilisateur reste autorisé et que les préconditions sont toujours vraies. Pas de réutilisation/rejeu. Une confirmation vocale peut être acceptée seulement si l'identité/session et la politique du risque le permettent; pour les paiements sensibles, appliquer une méthode forte prévue par le système.

## 8. Erreurs normalisées
Prévoir des catégories stables: validation, ambiguity, not_found, conflict, forbidden, entitlement_required, quota_exceeded, confirmation_required, expired, unavailable, provider_error, rate_limited, internal. Les noms exacts doivent suivre le modèle d'erreurs existant.
Les erreurs exposées doivent être compréhensibles, sans divulguer données d'un autre tenant ni détails sensibles.

## 9. Idempotence, reprise et événements
- Toute mutation externe ou financière accepte une clé d'idempotence.
- Même clé + même payload = résultat antérieur ou reprise sûre.
- Même clé + payload différent = conflit.
- Les événements sont émis via le mécanisme transactionnel existant (outbox si présent).
- Les consommateurs sont idempotents.
- L'état de l'opération et l'état du domaine métier restent distincts.
- Corrélation propagée de l'entrée au provider et au résultat.

## 10. Human-in-the-loop
Transférer à un opérateur si utilisateur le demande, ambiguïté non résolue, risque élevé, litige, incident de paiement, capacité absente ou règle de politique. L'opérateur voit uniquement ce que ses permissions autorisent; la reprise par l'IA est explicite et journalisée.

## 11. Credits
Les crédits sont vérifiés et débités par le backend au moment contractuellement défini. Afficher le coût avant une action payante lorsque celui-ci peut surprendre. Ne pas débiter deux fois sur retry. Définir remboursement/compensation des crédits en cas d'échec fournisseur dans la politique commerciale à arbitrer.
