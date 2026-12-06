# SEO strategy

## Positioning
Trezutil is not a catalogue, a marketplace or a classifieds site. Search should therefore bring people with a **need**
("find me…", "how do I…", "who can…"), not people comparing product listings. Pages answer the need honestly and lead to
a conversation (web or WhatsApp). The brand promise: *Tu exprimes ton besoin. Trezutil organise. Tu décides.*

## Principles
1. **Truth first.** No page describes a feature, a city or a supplier that is not operating. Nothing local is invented.
2. **Few strong pages beat many thin ones.** Publication is gated by quality, not by quantity.
3. **Server-readable.** Public content is static HTML; private screens are never indexable.
4. **Measure, then expand.** Search Console data decides which pages to deepen or add.
5. **No tricks.** No bought links, no hidden text, no doorway pages, no fake structured data.

## Pillars
| Pillar | What | Status |
|---|---|---|
| Technical foundation | 404s, robots, sitemaps, canonicals, noindex, caching, lazy loading | **done** |
| Brand entity | Organization/WebSite data, consistent name, share image, landing page | **done** (no social profiles declared: none verified) |
| Trust guides | Safe buying, fraud signs, reliable supplier, comparing, negotiating | **5 published**, 5 more in the 90-day plan |
| Local authority | City/commune pages built on verified local data and real operating services | **not started** — needs data (see roadmap) |
| Supplier-led content | Pages from verified suppliers' published offers | **designed** (programmatic pipeline), not enabled |
| International | `/en/` live; Portuguese prepared | see `INTERNATIONAL_SEO.md` |
| Measurement | Search Console, Bing, first-party conversion | **documented**, needs the owner's accounts |

## 12-month roadmap (realistic)
**Phase 1 — Foundations (days 1–30)** — *delivered in this work, pending deployment and owner steps*
Audit, architecture, indexability, metadata, sitemaps, performance quick win, five guides, landing and how-it-works in FR/EN.
Owner: verify the domain in Search Console and Bing, submit `sitemap.xml`, fill the legal identity so the legal pages can be indexed.

**Phase 2 — Local authority (days 31–90)**
Publish the remaining five guides; collect verified local facts with the operations team (communes served, what a supplier
needs to join); publish the first local pages only where Trezutil can show real, current offers or a real operating service.
Add partner and press mentions that exist. Improve conversion from guide to conversation using Search Console queries.

**Phase 3 — Growth (months 4–6)**
Deepen what Search Console shows is working (queries with impressions but low position or CTR); category pages backed by
verified suppliers' offers (minimum volume per page); earn links legitimately (supplier directories, local business media,
partners, event organisers); refine titles/descriptions from CTR data.

**Phase 4 — International (months 7–12)**
Translate and localise the pages that perform; open Portuguese only with a real translation; country pages only for
countries where the service operates (see readiness table).

## Targets (measurable, not promised)
No ranking is promised. Targets are set from Search Console baselines once data exists (first reading ≈ 4 weeks after
submission): indexed pages = published pages; impressions and clicks trend; click-through rate per page type; organic
sessions that start a conversation (needs the conversion measurement, see monitoring guide). Technical targets: LCP ≤ 2.5 s,
INP ≤ 200 ms, CLS ≤ 0.1 measured in PageSpeed Insights / CrUX (not yet measured: see monitoring guide).

## Risks
- Promising delivery, new cities or supplier verification beyond what exists → policy and trust damage. Mitigated by the drafts list and review.
- Legal pages indexed with blanks → mitigated (`noindex` until reviewed).
- Duplicate content between `/` and `/fr/` → distinct purposes (app vs. static landing), each with its own canonical and hreflang.
- Dependence on one acquisition channel → SEO complements WhatsApp and direct acquisition.
