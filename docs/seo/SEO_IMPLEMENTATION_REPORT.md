# SEO implementation report

Branch `seo/foundations` (cut from `audit/production-readiness` @ 9289f6c). **Nothing is deployed.** Everything below was
built and tested locally.

## What was done
| Area | Result |
|---|---|
| Soft 404s | The gateway answers **404** for addresses the app does not have; a test keeps its route list in step with `App.tsx` |
| robots.txt / sitemaps | Generated at build: `robots.txt`, `sitemap.xml` (index), `sitemap-pages.xml`, `sitemap-guides.xml` with hreflang |
| Private data | `X-Robots-Tag: noindex, nofollow` on every private screen and on `/api/`; `robots.txt` disallow; in-app `noindex` meta; legal drafts `noindex` until reviewed |
| Metadata | Unique title/description/canonical/Open Graph/Twitter/hreflang on every public page; share image `public/og/trezutil-og.png` |
| App home | `index.html`: real title, canonical, hreflang, Open Graph, JSON-LD (Organization, WebSite), H1 and text for crawlers; route-aware canonical/robots in the app (`lib/seo.ts`) |
| Public pages | 10 pre-rendered pages (see list); static HTML, no JavaScript, inline CSS |
| Quality gate | The build fails if a page is thin, unreviewed, duplicated, badly addressed, has placeholders or a one-way language alternate |
| Structured data | Organization, WebSite, WebPage, Article, BreadcrumbList, FAQPage (visible FAQ only); a test forbids ratings, prices, reviews, addresses, `sameAs` |
| Performance | Cache lifetimes by file kind; administration and map page lazy-loaded: main JS 1 087 KB → 839 KB (gzip 311 → 248 KB) |
| Content | Landing, how-it-works, guides index, 5 guides (FR); landing and how-it-works (EN) |
| Documents | The 8 files of this folder |

## Published (indexable) pages
`/` (app home), `/fr/`, `/fr/comment-ca-marche/`, `/fr/guides/`, `/fr/guides/acheter-en-ligne-en-securite/`,
`/fr/guides/reconnaitre-une-offre-frauduleuse/`, `/fr/guides/trouver-un-fournisseur-fiable/`, `/fr/guides/comparer-les-prix/`,
`/fr/guides/negocier-le-prix/`, `/en/`, `/en/how-it-works/`.

## Excluded pages
Private: login, conversations, operations, orders, negotiations, supplier and business spaces, courier space, tracking links,
settings, profile, notifications, administration, API. Not yet indexable: `/legal/*` (draft texts). Drafts (not rendered, with
reasons): delivery, services, phone, housing, birthday guide, Portuguese.

## Files
Gateway: `internal/gateway/seo.go` (+ test), `gateway.go`, `gateway_test.go`. Web: `index.html`, `package.json` (build step),
`vite.config.ts` (test include), `public/og/trezutil-og.png`, `seo/{site,render,quality,build}.mjs`, `seo/content/{fr,en,drafts}.mjs`,
`seo/seo.test.mjs`, `src/lib/seo.ts` (+ test), `src/App.tsx` (route SEO, lazy loading). Docs: `docs/seo/*`.

## Tests run (local)
| Suite | Result |
|---|---|
| Go `internal/gateway` (incl. route-sync test, 404/noindex/cache/redirect cases) | pass |
| Web (vitest, 168 tests, including 19 generator tests and 4 route-SEO tests) | pass |
| Web typecheck | pass |
| `pnpm build` (vite + SEO build, quality gate) | pass: 10 pages, sitemaps and robots written |
| Real built site served through the new static handler | verified: `/` 200, `robots.txt` text/plain, sitemaps XML, `/fr/guides/…/` 200, slash-less → 301, `/business/orders` noindex, unknown → 404 |

Not run: Lighthouse / PageSpeed (no field or lab measurement of LCP/INP/CLS yet); Search Console (no access); a real crawl of the deployed site.

## Remaining problems
1. Legal pages are drafts: indexable only after review (owner).
2. Main JavaScript is still 839 KB (248 KB gzip): split the business space and conversation screens next.
3. Fonts and hero image are not preloaded (needs measurement before changing).
4. The root `/` and `/fr/` are two entry pages: monitor cannibalisation in Search Console; if it appears, make `/` the French canonical and redirect `/fr/` (the decision is isolated in `index.html` and `seo/site.mjs`).
5. English guides do not exist yet (only the landing and how-it-works).
6. Conversion from organic visits is not recorded (see monitoring guide).

## Human actions required
1. Approve and deploy (`deploy.sh`), then check the six items in the monitoring guide §6.
2. Verify the domain in Search Console and Bing; submit `sitemap.xml`.
3. Fill the legal identity and have the legal texts reviewed (`src/lib/legal.ts`), then set `reviewed: true`.
4. Set `VITE_WHATSAPP_NUMBER` in the build arguments (the compose file already passes it) so the pages show the WhatsApp button.
5. Supply verified local facts before any local page is written; decide whether a Google Business Profile is legitimate (do not create one otherwise).
6. Review the five guides once more as a person before deploying (they are marked reviewed in the data by the author of this change; the owner must confirm).

## Roll-back
The SEO layer is additive: remove `&& node seo/build.mjs` from the build script to stop generating pages; the gateway changes
fall back to serving the app for any address if `seo.go` is reverted.
