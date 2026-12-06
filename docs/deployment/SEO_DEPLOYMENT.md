# Deploying the SEO layer

Prepared 2026-12-06 on branch `seo/foundations`. It contains **everything** of `audit/production-readiness` (delivery
engine, WhatsApp publishing, native-app API access: see `DELIVERY_AND_PUBLISHING_DEPLOYMENT.md`) plus the SEO work, so one
deployment of this branch ships all of it. **Nothing here has been run on the server.** Production runs 10b03b3.

## What changes for visitors and crawlers
- Invented addresses answer 404 (they used to answer 200 with the home page).
- `robots.txt`, `sitemap.xml` and the sitemaps exist; `/fr/…` and `/en/…` pages are served as static HTML.
- Private screens and the API send `X-Robots-Tag: noindex, nofollow`.
- Static files get cache lifetimes; the administration and map page load on demand (smaller first download).
- **nginx change (separate, needs root):** compression of JavaScript and CSS. Today JavaScript is sent uncompressed (the live
  response of `/assets/*.js` has no `Content-Encoding`); the snippet is in `deployments/nginx/trezutil.conf`.

## Order
1. Push done: `seo/foundations`. On the VPS, as `trezutil-deploy`:
   ```
   cd ~/trezutil && git fetch origin && git checkout seo/foundations && git pull --ff-only
   ```
   (the server stays on this branch afterwards; merging it into the main line is a separate decision).
2. Make sure the public WhatsApp number is passed at build time so the pages show the button: `VITE_WHATSAPP_NUMBER` in
   `deployments/docker/app.env` (the compose file already forwards it as a build argument). Without it the pages simply have no WhatsApp button.
3. `bash scripts/ops/deploy.sh` (checks, backup, build — the build now also pre-renders the pages and **fails if the quality gate fails** —, migrate, health).
4. `bash scripts/ops/check-seo.sh http://127.0.0.1:18080` — every line must be `ok` before going further (checks the gateway directly, before nginx).
5. nginx compression (as root, only the site file; reload, never restart: Odoo shares this nginx):
   ```
   cp /etc/nginx/sites-available/trezutil.conf /etc/nginx/sites-available/trezutil.conf.bak-$(date +%Y%m%d)
   # apply the gzip block from deployments/nginx/trezutil.conf inside the "server_name trezutil.com" 443 block
   nginx -t && systemctl reload nginx
   curl -s -D - -o /dev/null -H 'Accept-Encoding: gzip' https://trezutil.com/assets/$(ls ~/trezutil/web/frontend/dist/assets 2>/dev/null | head -1) | grep -i content-encoding
   ```
   (or read the real file name from `curl -s https://trezutil.com/ | grep -o '/assets/index-[^"]*js'`).
6. `bash scripts/ops/check-seo.sh https://trezutil.com` — all `ok` through nginx too.
7. Search Console and Bing: owner steps in `docs/seo/SEO_MONITORING_GUIDE.md` (DNS verification, submit `sitemap.xml`, request indexing of `/fr/` and one guide).

## Before step 1 (owner)
- Read the five guides (`web/frontend/seo/content/fr.mjs`): they were written by Claude and are marked `reviewed`; the owner confirms.
- Decide whether to ship the SEO layer together with the delivery and publishing release or after: this branch carries both, so the pages
  describe publishing on WhatsApp as available (it is, once this branch is deployed). If the delivery/publishing release is delayed,
  remove that sentence from `seo/content/fr.mjs` and `en.mjs` (search "WhatsApp : tu envoies une photo").

## Checks after deployment
`check-seo.sh` covers: robots.txt content type and rules, sitemap index and both sitemaps, every sitemap URL answering 200,
canonicals, one address per page (301), 404 for invented addresses, `noindex` on private screens and the API, no `noindex` on public pages.
Then by hand: open `/` and sign in (the app still works), `/fr/guides/negocier-le-prix/` renders, `/legal/conditions` still opens.

## Rollback
`bash scripts/ops/rollback.sh` restores the previous images. For nginx, restore the `.bak-…` copy and `nginx -t && systemctl reload nginx`.
The SEO layer alone can be switched off by removing ` && node seo/build.mjs` from `web/frontend/package.json` and rebuilding.

## Known limits at release
Core Web Vitals not measured; legal pages `noindex` until reviewed; conversion from organic visits not recorded; no English guides yet.
