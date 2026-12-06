#!/usr/bin/env bash
# Checks, against a running Trezutil, that the search-engine layer behaves: real robots.txt and sitemaps, 404 for
# invented addresses, noindex on private screens and the API, canonical on public pages, one address per page.
#
#   check-seo.sh                       https://trezutil.com
#   check-seo.sh http://127.0.0.1:18080    (from the VPS, before touching nginx)
#
# Read-only. Exits 1 if any check fails.
set -uo pipefail
BASE="${1:-https://trezutil.com}"
fail=0
ok()  { printf '  ok    %s\n' "$1"; }
bad() { printf '  FAIL  %s\n' "$1"; fail=1; }
req() { curl -s -m 20 -o "${2:-/dev/null}" -D - "$BASE$1" | tr -d '\r'; }
code() { curl -s -m 20 -o /dev/null -w '%{http_code}' "$BASE$1"; }
header() { req "$1" | grep -i "^$2:" | head -1 | cut -d: -f2- | sed 's/^ *//'; }

echo "== $BASE"
[ "$(code /robots.txt)" = 200 ] && header /robots.txt content-type | grep -qi '^text/plain' && ok "robots.txt is text/plain" || bad "robots.txt is not served as text/plain"
curl -s -m 20 "$BASE/robots.txt" | grep -q '^Sitemap: ' && ok "robots.txt names the sitemap" || bad "robots.txt has no Sitemap line"
curl -s -m 20 "$BASE/robots.txt" | grep -q '^Disallow: /api/' && ok "robots.txt closes /api/" || bad "robots.txt does not close /api/"
curl -s -m 20 "$BASE/sitemap.xml" | grep -q '<sitemapindex' && ok "sitemap.xml is a sitemap index" || bad "sitemap.xml is not a sitemap index"
for s in sitemap-pages.xml sitemap-guides.xml; do
  curl -s -m 20 "$BASE/$s" | grep -q '<urlset' && ok "$s is a urlset" || bad "$s is missing"
done
urls="$(curl -s -m 20 "$BASE/sitemap-pages.xml" "$BASE/sitemap-guides.xml" | grep -o '<loc>[^<]*</loc>' | sed 's/<[^>]*>//g')"
n=0
for u in $urls; do
  n=$((n+1))
  path="${u#https://trezutil.com}"
  c="$(code "$path")"
  [ "$c" = 200 ] || bad "sitemap URL $path answers $c"
done
[ "$n" -gt 0 ] && ok "$n sitemap URLs checked (each must answer 200)"
for p in /fr/ /fr/guides/ /en/; do
  curl -s -m 20 "$BASE$p" | grep -q '<link rel="canonical" href="https://trezutil.com'"$p"'"' && ok "$p has its own canonical" || bad "$p has no canonical of its own"
done
[ "$(code /fr/guides)" = 301 ] && ok "a page without its trailing slash redirects (one address per page)" || bad "/fr/guides does not redirect"
[ "$(code /this-page-does-not-exist)" = 404 ] && ok "an invented address answers 404" || bad "an invented address does not answer 404"
[ "$(code /fr/guides/nope/)" = 404 ] && ok "an invented guide answers 404" || bad "an invented guide does not answer 404"
for p in /business/orders /c/x /purchases/x /suivi/x /admin/x /login /settings; do
  header "$p" x-robots-tag | grep -qi noindex && ok "$p is noindex" || bad "$p is not noindex"
done
header /api/v1/site/content x-robots-tag | grep -qi noindex && ok "the API is noindex" || bad "the API is not noindex"
header /assets/ x-robots-tag >/dev/null
[ -z "$(header /fr/ x-robots-tag)" ] && ok "public pages carry no noindex" || bad "/fr/ carries an X-Robots-Tag"
echo
[ "$fail" = 0 ] && echo "SEO checks passed" || { echo "SEO checks FAILED"; exit 1; }
