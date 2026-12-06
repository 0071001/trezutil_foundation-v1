# Monitoring guide — what the owner must do, and what to read

Nothing below was done for the real site: it needs the owner's accounts. No indexing, submission or ranking is claimed.

## 1. Google Search Console (do first)
1. Go to https://search.google.com/search-console → **Add property** → **Domain** → `trezutil.com`.
2. Verify with the **DNS TXT record** Google gives (add it at the domain registrar). This covers `https`, `http`, `www` at once and needs no code change.
3. **Sitemaps** → submit `https://trezutil.com/sitemap.xml` (the index; it lists `sitemap-pages.xml` and `sitemap-guides.xml`). Status should read "Success".
4. **URL inspection** → test `https://trezutil.com/fr/` and one guide → "Request indexing" (a handful, not all).
5. Add a second user (the team) with at least "Restricted" access.

## 2. Bing Webmaster Tools
Sign in at https://www.bing.com/webmasters → **Import from Google Search Console** (fastest) or add the site and verify by DNS. Submit the same `sitemap.xml`. Bing also feeds other engines and several AI assistants.

## 3. What to read, weekly
| Report | Question it answers | Action |
|---|---|---|
| Pages → Indexing | Is every published page indexed? Any "Crawled — currently not indexed"? | thin-page signal: deepen the page or merge it |
| Pages → "Not indexed" reasons | Do private screens appear (they should be excluded by `noindex`)? | any private URL listed = urgent, check headers |
| Performance → Queries | Which searches bring impressions/clicks? | new guide ideas; rewrite titles with impressions but low CTR |
| Performance → Pages / Countries / Devices | Where does the traffic come from? | prioritise Kinshasa/DRC, mobile |
| Experience → Core Web Vitals | Field data (appears after enough traffic) | fix what is "Poor" |
| Links | Who links to us? | thank, learn, never buy links |

## 4. Core Web Vitals — measure for real
Not measured yet. Run https://pagespeed.web.dev on `/`, `/fr/`, one guide, **mobile**, then read CrUX field data in Search Console once it exists.
Targets: LCP ≤ 2.5 s, INP ≤ 200 ms, CLS ≤ 0.1. Known facts: the app's first JavaScript download was cut from 311 KB to 248 KB gzipped by lazy-loading the administration and the map page (still large: the next step is splitting the business space and the conversation screens); the static pages load no JavaScript.

## 5. Conversion — what exists and what is missing
- **Exists:** every public page ends with a call to action to the app (`/?src=seo&page=<page id>`) and, if `VITE_WHATSAPP_NUMBER` is set at build time, to WhatsApp.
- **Missing (not built):** recording `src=seo` when a conversation starts, counting WhatsApp clicks, linking an organic visit to an order. To measure organic conversion without a third-party tracker: store `src`/`page` in `sessionStorage` on arrival and send them with the first message of the conversation (server-side counter), after the privacy review below.
- **GA4 / Tag Manager:** not configured; nothing was added. If adopted: load only after consent, anonymise IP, declare it in the privacy policy (`/legal/confidentialite`) and the cookie page.

## 6. After every release
`curl -sI https://trezutil.com/robots.txt` → `text/plain`; `curl -s https://trezutil.com/sitemap.xml` → XML index; a private URL (`/c/x`) → `X-Robots-Tag: noindex, nofollow`; an invented URL → **404**; `/fr/guides/` → 200 with the canonical in the head.

## 7. Owner decisions that unlock more SEO
- Fill the company identity in `src/lib/legal.ts`, have the legal texts reviewed, set `reviewed: true` → the legal pages become indexable.
- Provide verified social profiles (they go into the Organization data) and the public WhatsApp number at build time.
- Google Business Profile: only if Trezutil has a real, verifiable physical location or service-area business. **None was created.**
- Provide verified local facts for local pages.
