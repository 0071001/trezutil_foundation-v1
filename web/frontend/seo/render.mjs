import { NAV, SITE, UI } from './site.mjs'

/* Pure functions that turn a page description into HTML, structured data and sitemap entries. No file access here. */

export const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

/** Inline text: **bold** and [label](/path). Everything else is escaped. */
export function inline(text) {
  return esc(text)
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\[([^\]]+)\]\((\/[^)\s]*|https:\/\/[^)\s]+)\)/g, (_, label, href) => `<a href="${href}">${label}</a>`)
}

export const absolute = (p) => (p.startsWith('http') ? p : SITE.url + p)

export function whatsappLink(lang) {
  if (!SITE.whatsapp) return null
  return `https://wa.me/${SITE.whatsapp}?text=${encodeURIComponent(UI[lang].whatsappMessage)}`
}

/** Every visible word of a page, for the quality gate. */
export function wordsOf(page) {
  const parts = [page.h1, page.intro ?? '']
  for (const s of page.sections ?? []) parts.push(s.h2, ...(s.paragraphs ?? []), ...(s.list ?? []), ...(s.steps ?? []), ...(s.cards ?? []).flatMap((c) => [c.title, c.text]))
  for (const f of page.faq ?? []) parts.push(f.q, f.a)
  return parts.join(' ').replace(/\]\([^)]*\)/g, ' ').replace(/[*\[\]]/g, ' ').split(/\s+/).filter((w) => /[\p{L}\p{N}]/u.test(w)).length
}

export function jsonLd(page, pagesById) {
  const url = absolute(page.path)
  const graph = []
  const org = { '@type': 'Organization', '@id': `${SITE.url}/#organization`, name: SITE.name, url: SITE.url + '/', logo: absolute(SITE.logo), description: SITE.description }
  if (SITE.sameAs.length) org.sameAs = SITE.sameAs
  if (page.type === 'landing') {
    graph.push(org, { '@type': 'WebSite', '@id': `${SITE.url}/#website`, url: SITE.url + '/', name: SITE.name, inLanguage: page.lang, publisher: { '@id': org['@id'] } })
  }
  const web = { '@type': 'WebPage', '@id': url + '#webpage', url, name: page.title, description: page.description, inLanguage: page.lang, isPartOf: { '@id': `${SITE.url}/#website` } }
  if (page.type === 'guide') {
    graph.push({
      '@type': 'Article', '@id': url + '#article', mainEntityOfPage: { '@id': url + '#webpage' }, headline: page.h1, description: page.description,
      inLanguage: page.lang, datePublished: page.published, dateModified: page.updated, author: { '@id': org['@id'] }, publisher: { '@id': org['@id'] },
      image: absolute(SITE.ogImage),
    }, { ...org })
  }
  graph.push(web)
  if (page.type !== 'landing') {
    const trail = [{ name: UI[page.lang].breadcrumbHome, path: `/${page.lang}/` }, ...(page.breadcrumb ?? []), { name: page.h1, path: page.path }]
    graph.push({ '@type': 'BreadcrumbList', itemListElement: trail.map((t, i) => ({ '@type': 'ListItem', position: i + 1, name: t.name, item: absolute(t.path) })) })
  }
  // FAQ markup only for questions that are visible on the page, word for word.
  if (page.faq?.length) {
    graph.push({ '@type': 'FAQPage', mainEntity: page.faq.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a.replace(/[*]/g, '').replace(/\[([^\]]+)\]\([^)]*\)/g, '$1') } })) })
  }
  return { '@context': 'https://schema.org', '@graph': dedupe(graph) }
}

function dedupe(items) {
  const seen = new Set()
  return items.filter((i) => (i['@id'] ? (seen.has(i['@id']) ? false : seen.add(i['@id'])) : true))
}

const CSS = `:root{--ink:#0f172a;--muted:#475569;--line:#e2e8f0;--green:#16a34a;--bg:#fff;--soft:#f8fafc}
*{box-sizing:border-box}html{-webkit-text-size-adjust:100%}body{margin:0;font:17px/1.65 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:var(--ink);background:var(--bg)}
a{color:#166534}a:hover{color:#14532d}.skip{position:absolute;left:-999px}.skip:focus{left:8px;top:8px;background:#fff;padding:8px 12px;z-index:9}
header.top{border-bottom:1px solid var(--line)}header.top div{max-width:860px;margin:0 auto;padding:12px 18px;display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
.brand{font-weight:800;font-size:22px;letter-spacing:-.02em;text-decoration:none;color:var(--ink)}.brand i{color:var(--green);font-style:normal}
nav.menu{display:flex;gap:16px;flex-wrap:wrap;font-size:15px}nav.menu a{color:var(--muted);text-decoration:none}nav.menu a:hover{color:var(--ink)}
main{max-width:760px;margin:0 auto;padding:22px 18px 40px}article>h1{background:url('/headers/default.svg') no-repeat right center/auto 100%;min-height:96px;display:flex;align-items:center;padding-right:170px}@media (max-width:720px){article>h1{background-size:auto 64px;background-position:right top;padding-right:64px}}h1{font-size:clamp(28px,5vw,40px);line-height:1.15;letter-spacing:-.02em;margin:.4em 0 .5em}
h2{font-size:clamp(21px,3.4vw,27px);line-height:1.25;margin:1.7em 0 .4em}h3{font-size:19px;margin:1.3em 0 .3em}p,li{color:#1e293b}.lede{font-size:19px;color:var(--muted)}
ul,ol{padding-left:1.3em}li{margin:.3em 0}.crumbs{font-size:14px;color:var(--muted)}.crumbs ol{list-style:none;display:flex;gap:6px;flex-wrap:wrap;padding:0;margin:0}.crumbs li+li::before{content:"›";margin-right:6px}
.meta{font-size:14px;color:var(--muted)}.cta{margin:2.2em 0;padding:22px;border:1px solid var(--line);border-radius:14px;background:var(--soft)}
.cta p{margin:0 0 12px;font-weight:700;font-size:19px}.btn{display:inline-block;margin:4px 8px 4px 0;padding:12px 18px;border-radius:999px;background:var(--ink);color:#fff;text-decoration:none;font-weight:600;min-height:44px}
.btn.alt{background:#16a34a}.btn:hover{color:#fff;opacity:.92}.cards{display:grid;gap:14px;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));padding:0;list-style:none}
.cards li{border:1px solid var(--line);border-radius:12px;padding:16px;margin:0}.cards a{font-weight:700;text-decoration:none}.cards p{margin:.4em 0 0;font-size:15px;color:var(--muted)}
details{border-bottom:1px solid var(--line);padding:10px 0}summary{cursor:pointer;font-weight:600}footer{border-top:1px solid var(--line);color:var(--muted);font-size:14px}footer div{max-width:860px;margin:0 auto;padding:18px;display:flex;gap:16px;flex-wrap:wrap;justify-content:space-between}`

function cta(page) {
  const ui = UI[page.lang]
  const wa = whatsappLink(page.lang)
  return `<aside class="cta" aria-label="${esc(ui.cta)}"><p>${esc(ui.ctaText)}</p><a class="btn" href="/?src=seo&amp;page=${esc(page.id)}">${esc(ui.open)}</a>${wa ? `<a class="btn alt" rel="noopener" href="${esc(wa)}">${esc(ui.whatsapp)}</a>` : ''}</aside>`
}

/* The page for suppliers: a hero with the registration button, blocks of cards, numbered steps, questions, and the
   button again. Same head, header and footer as every public page. */
const SUPPLIER_CSS = `main.wide{max-width:980px}.hero{padding:30px 24px;border-radius:20px;background:var(--ink);color:#fff}.hero h1{margin:.2em 0 .4em;max-width:20ch}
.hero p{color:#e2e8f0;max-width:62ch}.eyebrow{margin:0;font-size:13px;font-weight:700;letter-spacing:.09em;text-transform:uppercase;color:#4ade80!important}
.hero .btn{background:#fff;color:var(--ink)}.hero .btn.alt{background:#15803d;color:#fff}.jump{display:flex;gap:10px;flex-wrap:wrap;padding:0;margin:18px 0 0;list-style:none}
.jump a{display:inline-flex;align-items:center;min-height:44px;padding:0 14px;border:1px solid var(--line);border-radius:999px;text-decoration:none;font-weight:600;font-size:15px}
.grid{display:grid;gap:14px;grid-template-columns:repeat(auto-fit,minmax(250px,1fr));padding:0;list-style:none}.grid li{margin:0;padding:18px;border:1px solid var(--line);border-top:4px solid var(--green);border-radius:14px}
.grid h3{margin:0 0 .3em}.grid p{margin:0;color:var(--muted);font-size:15.5px}
ol.path{list-style:none;padding:0;counter-reset:s;display:grid;gap:12px}ol.path li{counter-increment:s;position:relative;margin:0;padding:16px 16px 16px 64px;background:var(--soft);border-radius:14px}
ol.path li::before{content:counter(s);position:absolute;left:16px;top:16px;width:32px;height:32px;border-radius:50%;display:grid;place-items:center;background:var(--ink);color:#fff;font-weight:700}
section{scroll-margin-top:16px}`

function renderSupplierBody(page) {
  const wa = SITE.whatsapp ? `https://wa.me/${SITE.whatsapp}?text=${encodeURIComponent(page.whatsapp.message)}` : null
  const buttons = `<a class="btn" href="${esc(page.primary.href)}">${esc(page.primary.label)}</a>${wa ? `<a class="btn alt" rel="noopener" href="${esc(wa)}">${esc(page.whatsapp.label)}</a>` : ''}`
  const sections = page.sections.map((s) => `<section id="${esc(s.id)}"><h2>${esc(s.h2)}</h2>${(s.paragraphs ?? []).map((p) => `<p>${inline(p)}</p>`).join('')}${
    s.cards ? `<ul class="grid">${s.cards.map((c) => `<li><h3>${esc(c.title)}</h3><p>${inline(c.text)}</p></li>`).join('')}</ul>` : ''}${
    s.steps ? `<ol class="path">${s.steps.map((l) => `<li>${inline(l)}</li>`).join('')}</ol>` : ''}</section>`).join('\n')
  const faq = `<section><h2>${page.lang === 'fr' ? 'Questions fréquentes' : 'Frequently asked questions'}</h2>${page.faq.map((f) => `<details><summary>${esc(f.q)}</summary><p>${inline(f.a)}</p></details>`).join('')}</section>`
  return `<article><div class="hero"><p class="eyebrow">${esc(page.eyebrow)}</p><h1>${esc(page.h1)}</h1><p>${inline(page.intro)}</p><p>${buttons}</p></div>
<ul class="jump">${page.sections.map((s) => `<li><a href="#${esc(s.id)}">${esc(s.h2)}</a></li>`).join('')}</ul>
${sections}
${faq}
<aside class="cta"><p>${esc(page.primary.label)}</p>${buttons}</aside></article>`
}

export function renderPage(page, pagesById) {
  const ui = UI[page.lang]
  const url = absolute(page.path)
  const alternates = Object.entries(page.alternates ?? {})
  const links = [`<link rel="canonical" href="${esc(url)}">`]
  if (alternates.length) {
    links.push(`<link rel="alternate" hreflang="${page.lang}" href="${esc(url)}">`)
    for (const [lang, p] of alternates) links.push(`<link rel="alternate" hreflang="${lang}" href="${esc(absolute(p))}">`)
    links.push(`<link rel="alternate" hreflang="x-default" href="${esc(absolute(page.lang === 'fr' ? page.path : page.alternates.fr ?? page.path))}">`)
  }
  const og = [
    ['og:type', page.type === 'guide' ? 'article' : 'website'], ['og:site_name', SITE.name], ['og:title', page.title], ['og:description', page.description],
    ['og:url', url], ['og:locale', page.lang === 'fr' ? 'fr_CD' : 'en_US'], ['og:image', absolute(SITE.ogImage)], ['og:image:width', '1200'], ['og:image:height', '630'],
  ].map(([k, v]) => `<meta property="${k}" content="${esc(v)}">`)
  const tw = [['twitter:card', 'summary_large_image'], ['twitter:title', page.title], ['twitter:description', page.description], ['twitter:image', absolute(SITE.ogImage)]]
    .map(([k, v]) => `<meta name="${k}" content="${esc(v)}">`)

  const crumbs = page.type === 'landing' ? '' :
    `<nav class="crumbs" aria-label="Fil d’Ariane"><ol><li><a href="/${page.lang}/">${esc(ui.breadcrumbHome)}</a></li>${(page.breadcrumb ?? []).map((b) => `<li><a href="${b.path}">${esc(b.name)}</a></li>`).join('')}<li aria-current="page">${esc(page.h1)}</li></ol></nav>`
  const sections = (page.sections ?? []).map((s) => {
    const body = [
      ...(s.paragraphs ?? []).map((p) => `<p>${inline(p)}</p>`),
      s.list ? `<ul>${s.list.map((l) => `<li>${inline(l)}</li>`).join('')}</ul>` : '',
      s.steps ? `<ol>${s.steps.map((l) => `<li>${inline(l)}</li>`).join('')}</ol>` : '',
    ].join('')
    return `<section><h2>${esc(s.h2)}</h2>${body}</section>`
  }).join('\n')
  const faq = page.faq?.length ? `<section><h2>${page.lang === 'fr' ? 'Questions fréquentes' : 'Frequently asked questions'}</h2>${page.faq.map((f) => `<details><summary>${esc(f.q)}</summary><p>${inline(f.a)}</p></details>`).join('')}</section>` : ''
  const cards = page.cards ? `<ul class="cards">${page.cards.map((c) => `<li><a href="${c.href}">${esc(c.title)}</a><p>${esc(c.text)}</p></li>`).join('')}</ul>` : ''
  const related = (page.related ?? []).map((id) => pagesById.get(id)).filter(Boolean)
  const relatedHtml = related.length ? `<section><h2>${esc(ui.related)}</h2><ul>${related.map((r) => `<li><a href="${r.path}">${esc(r.h1)}</a></li>`).join('')}</ul></section>` : ''
  const meta = page.type === 'guide' ? `<p class="meta">${esc(ui.updated)} <time datetime="${page.updated}">${page.updated}</time></p>` : ''
  const menu = NAV[page.lang].map((n) => `<a href="${n.href}">${esc(n.label)}</a>`).join('')

  return `<!doctype html>
<html lang="${page.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(page.title)}</title>
<meta name="description" content="${esc(page.description)}">
<meta name="robots" content="index, follow, max-image-preview:large">
<meta name="theme-color" content="#ffffff">
${links.join('\n')}
${og.join('\n')}
${tw.join('\n')}
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<style>${CSS}${page.type === 'suppliers' ? SUPPLIER_CSS : ''}</style>
<script type="application/ld+json">${JSON.stringify(jsonLd(page, pagesById))}</script>
</head>
<body>
<a class="skip" href="#content">${esc(ui.skip)}</a>
<header class="top"><div><a class="brand" href="/${page.lang}/" aria-label="${SITE.name}">trezutil<i>.</i></a><nav class="menu" aria-label="Menu">${menu}</nav></div></header>
${page.type === 'suppliers' ? `<main id="content" class="wide">${renderSupplierBody(page)}</main>` : `<main id="content"><article>
${crumbs}
<h1>${esc(page.h1)}</h1>
${meta}
${page.intro ? `<p class="lede">${inline(page.intro)}</p>` : ''}
${cards}
${sections}
${faq}
</article>
${cta(page)}
${relatedHtml}
</main>`}
<footer><div><span>${esc(ui.footer)}</span><span><a href="/${page.lang}/guides/">${esc(ui.guides)}</a> · <a href="/legal">${esc(ui.legal)}</a></span></div></footer>
</body>
</html>
`
}

export function renderNotFound() {
  const ui = UI.fr
  return `<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${esc(ui.notFoundTitle)}</title>
<meta name="robots" content="noindex"><style>${CSS}</style></head>
<body><main><h1>404</h1><p class="lede">${esc(ui.notFound)}</p><p><a class="btn" href="/">${esc(ui.notFoundLink)}</a></p></main></body></html>
`
}

/** The sitemaps: one index, and one file per kind of page. Only pages that passed the quality gate are given. */
export function sitemaps(pages) {
  const entry = (p) => {
    const alt = Object.entries(p.alternates ?? {}).map(([l, h]) => `<xhtml:link rel="alternate" hreflang="${l}" href="${esc(absolute(h))}"/>`)
    if (alt.length && p.root) alt.push(`<xhtml:link rel="alternate" hreflang="x-default" href="${esc(absolute(p.path))}"/>`)
    else if (alt.length) alt.unshift(`<xhtml:link rel="alternate" hreflang="${p.lang}" href="${esc(absolute(p.path))}"/>`)
    return `<url><loc>${esc(absolute(p.path))}</loc><lastmod>${p.updated}</lastmod>${alt.join('')}</url>`
  }
  const wrap = (items) => `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${items.map(entry).join('\n')}\n</urlset>\n`
  const groups = {
    'sitemap-pages.xml': [{ path: '/', root: true, updated: pages.reduce((m, p) => (p.updated > m ? p.updated : m), '2000-01-01'), lang: 'fr', alternates: { fr: '/fr/', en: '/en/' } }, ...pages.filter((p) => p.type !== 'guide' && p.type !== 'guides-index')],
    'sitemap-guides.xml': pages.filter((p) => p.type === 'guide' || p.type === 'guides-index'),
  }
  const files = {}
  const present = []
  for (const [name, list] of Object.entries(groups)) {
    if (!list.length) continue
    files[name] = wrap(list)
    present.push(name)
  }
  const last = (list) => list.reduce((m, p) => (p.updated > m ? p.updated : m), '2000-01-01')
  files['sitemap.xml'] = `<?xml version="1.0" encoding="UTF-8"?>\n<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${present.map((n) => `<sitemap><loc>${SITE.url}/${n}</loc><lastmod>${last(groups[n])}</lastmod></sitemap>`).join('\n')}\n</sitemapindex>\n`
  return files
}

/** The private screens and the API: never crawled, never indexed (the gateway also sends X-Robots-Tag for them). */
export const PRIVATE_PATHS = ['/api/', '/admin/', '/c/', '/business/', '/purchases/', '/operations/', '/negotiations/', '/supplier/', '/suppliers', '/courier', '/suivi/',
  '/settings', '/profile', '/overview', '/notifications', '/confirmed/', '/search', '/login', '/voice', '/procurement', '/proforma']

export function robotsTxt() {
  return `# Trezutil — public pages are open to every search engine; private screens and the API are not.
User-agent: *
${PRIVATE_PATHS.map((p) => `Disallow: ${p}`).join('\n')}
Allow: /assets/
Allow: /fonts/
Allow: /brand/

Sitemap: ${SITE.url}/sitemap.xml
`
}
