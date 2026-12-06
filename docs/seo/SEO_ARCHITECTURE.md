# SEO architecture

## Principle
Keep the application as it is (a client-rendered conversation app) and put a **static, pre-rendered public layer** next to
it, served by the same gateway. No framework migration. The app owns `/`; the public layer owns `/fr/…` and `/en/…`.

## Rendering
| Surface | How | Why |
|---|---|---|
| `/` (the app) | `index.html` now carries title, description, canonical, hreflang, Open Graph, Twitter, JSON-LD (Organization, WebSite) and a real H1 + text + links inside `#root` (React replaces it on load; it doubles as the first paint) | a crawler that does not run JavaScript still reads what Trezutil is |
| `/fr/…`, `/en/…` | static HTML generated at build time by `web/frontend/seo/build.mjs` (`pnpm build` = `vite build && node seo/build.mjs`, so the Docker image needs no extra step) | no JavaScript needed, tiny pages, fast LCP |
| other SPA routes | client-rendered; `lib/seo.ts` (`useRouteSeo`) sets the route's own canonical and `robots` meta | the shell's canonical would otherwise point every route at the home page |

## URLs
`/fr/`, `/fr/comment-ca-marche/`, `/fr/guides/`, `/fr/guides/<sujet>/`, `/en/`, `/en/how-it-works/`. Lowercase, hyphenated,
language prefix, trailing slash; no parameters. The gate rejects any other form. The gateway redirects the slash-less form
(301) so each page has one address.

## Gateway behaviour (`internal/gateway/seo.go`, tested)
- Known app addresses (`spaRoutes`) → the app, 200. A test reads `web/frontend/src/App.tsx` and fails when the router and this list differ.
- Unknown addresses → **404** (static `404.html` with `noindex`), never a 200 shell.
- Private screens (`noindexRoutes`) and `/api/` → `X-Robots-Tag: noindex, nofollow` (a header, effective even without JavaScript).
- Pre-rendered directories → their `index.html`; a missing file with an extension → plain 404.
- Cache: `/assets/*` immutable one year; fonts, images, brand one week; `robots.txt`/sitemaps one hour; HTML `no-cache`.

## Indexable pages / excluded pages
Published (10): `/` (app home), `/fr/`, `/fr/comment-ca-marche/`, `/fr/guides/`, five guides, `/en/`, `/en/how-it-works/`.

Excluded by design: all private screens (login, conversations, orders, operations, negotiations, business, courier,
tracking links, settings, profile, administration), the API, search-parameter URLs, `/legal/*` **until the company has
reviewed the texts** (`LEGAL.reviewed`; `noindex` meta set by the app until then, and not in the sitemap).

Drafts (written reasons in `seo/content/drafts.mjs`): `/fr/livraison-kinshasa/`, `/fr/services-a-kinshasa/`,
`/fr/acheter-telephone-kinshasa/`, `/fr/location-maison-kinshasa/`, `/fr/guides/comment-organiser-un-anniversaire-a-kinshasa/`, `/pt/`.

## Quality gate (`seo/quality.mjs`) — controlled publication
A page is rendered and put in the sitemap only if it passes **all** of: reviewed flag; unique title (≤ 65 characters) and
description (70–160); one H1; valid dates; minimum visible words (guide 480, landing 280, how-to 300); clean address;
guides need ≥ 2 internal links; no placeholder text; every language alternate must be a published page. The build fails
otherwise. Unit tests prove the gate refuses each case.

## Structured data (`seo/render.mjs`, tested)
Organization + WebSite on the home pages; Article + BreadcrumbList on guides; WebPage everywhere; FAQPage only when the
questions are visible on the page. **Never emitted**: ratings, reviews, prices, availability, postal address, telephone,
social profiles (`sameAs`, none verified), Product, LocalBusiness. A test fails if any appears.

## sitemaps and robots
`sitemap.xml` is an index of `sitemap-pages.xml` and `sitemap-guides.xml` (hreflang alternates included, root has `x-default`).
`robots.txt` closes the API and the private screens, keeps `/assets/`, `/fonts/`, `/brand/` open (pages need them to render)
and names the sitemap. Robots rules are a courtesy: the real protection of private data is server-side authentication plus the
`X-Robots-Tag` header.

## Programmatic SEO (pipeline, nothing mass-produced)
New page types (category × city) are added as **data** in `seo/content/`, not templates that multiply. A page enters only
with: real, verified local information; services effectively operating there; its own reviewed text; and a pass through the
gate. Planned data sources for listing-backed pages (later): published offers from verified suppliers, with a minimum count
per page, so a page is never empty. Until a source exists, those pages stay drafts.

## Conversion
Every public page ends with a call to action: "Parler à Trezutil" (`/?src=seo&page=<id>`) and, when
`VITE_WHATSAPP_NUMBER` is set at build time, a WhatsApp link with a prefilled sentence. (Recording the `src` parameter is
not implemented; see `SEO_MONITORING_GUIDE.md`.)

## Privacy
No third-party script is added to any page. No analytics cookie. The static pages load no JavaScript at all.
