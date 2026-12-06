# SEO audit — trezutil.com

Audit of 2026-12-06: the live site was probed with `curl` (Googlebot user agent) and the repository was read. Every
finding below was observed, not assumed.

## How the site is built
| Layer | Finding |
|---|---|
| Frontend | React 19 + Vite 8 single-page app, client-side rendering (CSR). `web/frontend`, router in `src/App.tsx`. |
| Serving | nginx (host) → Go gateway (`internal/gateway`) → `WEB_ROOT=/app/web`. The gateway served any path that was not a file as `index.html` with **200**. |
| Languages | French and English, chosen in the browser (localStorage / `navigator.language`); **one URL space**, no language in the address. |
| Public content | The home page is the conversation screen; the legal pages (`/legal/*`) are drafts with blanks (`LEGAL.reviewed = false`). No editorial content existed. |
| Private screens | Conversations, orders, negotiations, business space, courier space, administration, tracking links: all in the same SPA. |

## What the live site returned (before this work)
| Request | Result |
|---|---|
| `/` | 200, 1 200 bytes: `<title>Trezutil</title>`, one description, **empty `<div id="root">`**, no canonical, no Open Graph, no structured data |
| `/robots.txt`, `/sitemap.xml` | **200 `text/html`** — the app shell, not a robots file or a sitemap |
| `/fr/`, `/guides`, `/about`, `/anything` | **200**, same shell (soft 404s) |
| `/login`, `/purchases`, `/business/...` | 200, same shell, no `noindex` of any kind |
| `http://` and `www.` | 301 to `https://trezutil.com` (correct) |
| Headers | HSTS present; CSP in report-only; **no `X-Robots-Tag`**, no cache lifetime on static files |

## Findings

### Critical
1. **Every address returns 200 with the same page** (soft 404). A crawler sees an unlimited number of identical pages and cannot tell real ones from invented ones.
2. **`robots.txt` and `sitemap.xml` do not exist** — they return HTML. Search engines cannot discover pages or the rules.
3. **No indexable content**: the HTML a crawler downloads is an empty container. Everything depends on JavaScript execution and a single page exists in practice.
4. **Private screens carry no indexing protection** (no header, no meta). Nothing prevents `/purchases/<id>`, `/c/<id>`, `/suivi/<token>` or `/admin` from being crawled if a link leaks.

### Major
5. One title (`Trezutil`) and one description for every URL; no canonical, no Open Graph, no Twitter card, no hreflang, no JSON-LD.
6. Legal pages are indexable although they are drafts showing `[À compléter : …]` markers.
7. **First download is heavy**: one 1.09 MB JavaScript file (311 KB gzipped) contained the administration, the map library and every screen.
8. No cache lifetime on hashed assets, fonts, images (every visit revalidates).
9. No language in the URL: French and English cannot be indexed separately.

### Minor
10. The API (`/api/…`) had no `X-Robots-Tag`.
11. `apple-touch-icon` and manifest exist (good); no social share image.
12. Images: hero images are already WebP at 900/1600/2400 px (good); fonts are self-hosted WOFF2 (good).

### Opportunities
- The product has real, explainable differentiators (conversation-first, negotiation, trust levels, WhatsApp) that no catalogue site can claim; guides can capture "how do I…" searches with honest, useful answers.
- Suppliers publishing from WhatsApp creates future public inventory — only once its quality can be guaranteed (see `SEO_ARCHITECTURE.md`, programmatic pages).

### Indexing risks to watch
- Publishing thin "city × category" pages in volume: Google treats it as scaled content abuse. The quality gate (`web/frontend/seo/quality.mjs`) exists to prevent it.
- Describing features that are not live (delivery, new cities): a page that promises what the product cannot do is a trust and policy risk. Six such pages are kept as **drafts** with the reason written down (`seo/content/drafts.mjs`).
- Structured data that does not match visible content (fake ratings, prices, addresses): none is emitted; a test forbids them.

## Not measured in this audit (needs real tools)
Core Web Vitals (LCP, INP, CLS) from real users, Search Console coverage, backlinks, rankings, search volumes. See `SEO_MONITORING_GUIDE.md`.
