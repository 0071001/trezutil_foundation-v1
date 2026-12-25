# Product Intelligence & Resolution

## Objectif
Comprendre une référence produit exprimée naturellement et la résoudre vers le bon article commercialisable du catalogue du commerçant, avec une confiance explicite. Le résultat doit être réutilisable par conversation, POS, WhatsApp, voix, recherche et commande.

## Hiérarchie canonique
- Category: catégorie générique (huile, riz, savon).
- Brand: marque (ex. Regina, Solis).
- Product family/definition: famille ou définition commerciale.
- Variant/SKU: article réellement vendable, avec attributs discriminants (volume, poids, couleur, parfum, conditionnement, modèle).
- Merchant offer: prix, disponibilité, modalités et établissement du commerçant.
- Alias: nom local, abréviation, orthographe alternative, langue et contexte d'usage.

Ne pas confondre marque et SKU. Le stock et le prix s'attachent à la variante/offre, pas à la marque seule.

## Exemples de résolution
- « Deux bouteilles d'huile »: ambigu si plusieurs marques/formats; demander une précision.
- « Deux Regina »: demander le format si plusieurs variantes.
- « Deux Regina de 1 litre »: sélectionner la variante unique si elle existe dans le catalogue du commerçant.
- « Deux Solis de 5 litres »: même règle.
- « La même huile que tout à l'heure »: réutiliser le contexte uniquement si une référence unique est disponible et toujours valide.

## Pipeline
1. Normaliser texte sans détruire accents ni noms propres.
2. Détecter langue/code-switching et unités/quantités.
3. Extraire catégorie, marque, attributs, conditionnement, quantité et contraintes.
4. Générer candidats depuis catalogue autorisé (exact, alias, attributs, recherche).
5. Calculer score explicable par signaux: SKU exact, barcode, marque, attributs, alias validé, contexte récent.
6. Appliquer seuils configurables et calibrés par tests.
7. Si candidat unique hautement fiable: résoudre; si plusieurs proches: demander choix; si faible: demander reformulation ou proposer création de produit.
8. Conserver candidat choisi, signaux, score, version du resolver et décision utilisateur.

Ne pas inventer de prix, disponibilité, variante ou correspondance. Une correspondance sémantique seule ne prouve ni le stock ni le prix.

## Contrat de sortie conceptuel
```json
{
  "status": "resolved | ambiguous | not_found",
  "candidate_id": "opaque-id-or-null",
  "candidates": [],
  "extracted": {
    "category": "oil",
    "brand": "Regina",
    "attributes": {"volume": "1 L"},
    "quantity": "2"
  },
  "confidence": 0.0,
  "reasons": [],
  "clarification": null
}
```
Ce schéma est illustratif: adapter au format API du dépôt et ne pas exposer de score interne inutile au client.

## Alias et apprentissage
Un alias peut être proposé par l'IA, mais sa validation doit être explicite par un employé autorisé. Stocker langue, organisation, produit cible, source, auteur, statut, date et historique. Ne jamais apprendre un alias global depuis une seule boutique sans gouvernance. Prévoir rejet, désactivation et audit.

## Tests indispensables
- Marque seule avec plusieurs tailles.
- Produit sans marque, synonymes et fautes de frappe.
- Langues et code-switching français/Lingala/Swahili.
- Deux SKU proches.
- Alias contradictoires.
- Produit inactif ou non disponible.
- Catalogue d'une autre organisation inaccessible.
- Résolution avec contexte conversationnel périmé.
- Barcode exact et barcode inconnu.
- Ambiguïté: le système demande au lieu de deviner.

## Hors périmètre initial
Vision/photo de produit, reconnaissance automatique de packaging, enrichissement web de catalogues et recommandation générative: seulement après une résolution texte fiable et évaluée.
