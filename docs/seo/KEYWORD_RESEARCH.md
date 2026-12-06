# Keyword research and intent map

**No search volume is stated anywhere in this repository: none was measured.** This document maps *intents* to pages and
defines how to validate them with real data. Volumes, difficulty and seasonality must be read from Google Search Console
(own data), Google Keyword Planner (needs an Ads account) and Bing Webmaster Tools — see `SEO_MONITORING_GUIDE.md`.

## Method
1. Start from the intents in the brief; keep only those matching something Trezutil really does today.
2. Classify the intent (brand, informational "how do I", transactional/local).
3. Map to one page type; refuse a page if Trezutil cannot deliver what the query promises.
4. Validate with Search Console impressions after publication; deepen or merge pages from the data.

## Map
Status: **published** (page live in this release), **planned** (in the 90-day plan), **draft** (blocked, reason given).

### A. Brand
| Query | Intent | Page | Status |
|---|---|---|---|
| Trezutil, Trezutil RDC, Trezutil Kinshasa, Trezutil WhatsApp, Trezutil commerce | navigational | `/`, `/fr/`, `/fr/comment-ca-marche/` | published |

### B. Buying and comparing
| Query family | Intent | Page | Status |
|---|---|---|---|
| acheter en ligne en RDC / commander en ligne | informational → how to do it safely | `/fr/guides/acheter-en-ligne-en-securite/` | published |
| comparer les prix en RDC / où acheter au meilleur prix | informational | `/fr/guides/comparer-les-prix/` | published |
| comment négocier le prix | informational | `/fr/guides/negocier-le-prix/` | published |
| boutique en ligne RDC, trouver un produit à Kinshasa, acheter téléphone Kinshasa, électroménager | commercial/local | category × city pages | **draft** — needs real current offers and verified local content |

### C. Services
| Query family | Page | Status |
|---|---|---|
| comment trouver un fournisseur / prestataire fiable | `/fr/guides/trouver-un-fournisseur-fiable/` | published |
| comment trouver un plombier fiable | guide (generic method: written quote, references) | planned (days 31–45) |
| plombier / électricien / services à domicile Kinshasa | local service pages | **draft** — needs verified providers |

### D. Housing
| Query family | Page | Status |
|---|---|---|
| comment trouver une maison à louer à Kinshasa | guide (generic, no invented market data) | planned (days 46–60) |
| maison / appartement à louer (Gombe, …), agence immobilière | listing-backed pages | **draft** — needs verified listings |

### E. Delivery and organisation
| Query family | Page | Status |
|---|---|---|
| comment organiser une livraison à Kinshasa | guide | planned **only once the delivery service is live** |
| livraison colis Kinshasa / transport de colis RDC | service page | **draft** — the service is not live |
| organiser un anniversaire / un événement à Kinshasa | guide | planned (days 61–75), needs researched local facts |

### F. Conversational questions
| Question | Page | Status |
|---|---|---|
| Comment reconnaître une offre frauduleuse ? | `/fr/guides/reconnaitre-une-offre-frauduleuse/` | published |
| Comment trouver un bon fournisseur en RDC ? | `/fr/guides/trouver-un-fournisseur-fiable/` | published |
| Comment comparer les offres des commerçants ? | `/fr/guides/comparer-les-prix/` | published |
| Comment organiser un achat en ligne en RDC ? | `/fr/comment-ca-marche/` + safe-buying guide | published |

## How pages are written for these intents
Title carries the question or the benefit, H1 repeats it, the first paragraph answers it, sections answer the follow-ups,
the page ends with a call to action. Synonyms appear naturally (fournisseur / prestataire / vendeur) instead of repeating a
keyword. Local terms (Kinshasa, communes) appear only where the content is genuinely local.

## Local terms to use once local pages are justified
Kinshasa communes (Gombe, Ngaliema, Bandalungwa, Limete, Kintambo, Lemba, Matete, Masina, Ngaba, Mont-Ngafula), then
Lubumbashi, Goma, Matadi, Kisangani, Bukavu, Kolwezi. A commune page needs a reason to exist: suppliers or providers
actually available there, and facts supplied by the operations team.
