# Content roadmap — 90 days

Rules for every article: it answers a real question; it is original and useful with or without Trezutil; it has a coherent
H1/H2/H3 structure, at least two internal links and a call to action; it is **reviewed by a person before publication**
(`reviewed: true` in the page data, enforced by the build); it contains **no invented local fact, statistic, price, law or
named business**. Local practical information is collected from the operations team or a primary source and cited in the
review notes, never generated.

## The ten starting topics
| # | Topic | Page | Status |
|---|---|---|---|
| 1 | Comment acheter en ligne en toute sécurité en RDC ? | `/fr/guides/acheter-en-ligne-en-securite/` | **published** 2026-12-06 |
| 2 | Comment trouver un fournisseur fiable à Kinshasa ? | `/fr/guides/trouver-un-fournisseur-fiable/` | **published** |
| 3 | Comment comparer les prix avant d'acheter ? | `/fr/guides/comparer-les-prix/` | **published** |
| 4 | Comment organiser une livraison à Kinshasa ? | — | blocked until the delivery service is live |
| 5 | Comment trouver une maison à louer à Kinshasa ? | — | planned, days 46–60 |
| 6 | Comment trouver un plombier fiable ? | — | planned, days 31–45 |
| 7 | Comment négocier le prix d'un produit ? | `/fr/guides/negocier-le-prix/` | **published** |
| 8 | Les précautions à prendre avant un achat en ligne | merged into #1 (avoids a duplicate page) | **published** (in #1) |
| 9 | Comment organiser un anniversaire à Kinshasa ? | — | planned, days 61–75, needs researched local facts |
| 10 | Comment reconnaître une offre commerciale frauduleuse ? | `/fr/guides/reconnaitre-une-offre-frauduleuse/` | **published** |

## Calendar
| Days | Work | Owner |
|---|---|---|
| 1–7 | Deploy; verify the domain in Search Console and Bing; submit `sitemap.xml`; fill the legal identity so legal pages can be indexed | owner |
| 8–30 | Watch indexing and queries weekly; fix anything the coverage report flags; collect questions customers actually ask on WhatsApp (anonymised) as guide ideas | SEO + support |
| 31–45 | Guide "plombier fiable" (method for any trade: references, written quote, what to check on site); English version of the five guides if Search Console shows English impressions | editorial |
| 46–60 | Guide "maison à louer" (method: visit, contract, deposit, verification of the landlord) — generic, with no market figures | editorial |
| 61–75 | Guide "organiser un anniversaire" with verified local practicalities supplied by someone on the ground | editorial + ops |
| 76–90 | First **local page** only if verified suppliers/offers exist for it (see programmatic rules); review the 90 days of Search Console data and rewrite titles/descriptions for pages with impressions but low click-through | SEO |
| continuous | Delivery guide and service page the day the delivery service is live; supplier "how to publish on WhatsApp" page once the feature is deployed | editorial |

## Review checklist (before `reviewed: true`)
- [ ] The question is real (a Search Console query, a customer question, or a documented intent).
- [ ] Every statement is either general method or verified; sources noted in the pull request.
- [ ] Nothing promises a Trezutil feature that is not live.
- [ ] No identifying detail about a customer, supplier or negotiation.
- [ ] Title ≤ 65 characters, description 70–160, one H1, ≥ 2 internal links, a call to action.
- [ ] `node seo/build.mjs` passes the quality gate.

## Internal linking
Each guide links to two others and to "Comment ça marche"; "Comment ça marche" and the landing link to the guides index; the
guides index lists every guide. The footer of every page links to the guides and the legal notice.
