import { mkdtemp, readFile, writeFile, stat } from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { build, pages } from './build.mjs'
import { check } from './quality.mjs'
import { jsonLd, PRIVATE_PATHS, renderPage, robotsTxt, sitemaps, wordsOf } from './render.mjs'

const byId = new Map(pages.map((p) => [p.id, p]))
const guide = () => structuredClone(pages.find((p) => p.type === 'guide'))

describe('the published pages', () => {
  it('pass the quality gate', () => {
    expect(check(pages)).toEqual([])
  })

  it('have a unique title, description and address each', () => {
    for (const key of ['title', 'description', 'path']) expect(new Set(pages.map((p) => p[key])).size).toBe(pages.length)
  })

  it('declare their language alternates in both directions', () => {
    for (const p of pages) {
      for (const [lang, target] of Object.entries(p.alternates ?? {})) {
        const other = pages.find((q) => q.path === target)
        expect(other, `${p.path} -> ${target}`).toBeTruthy()
        expect(other.lang).toBe(lang)
        expect(other.alternates?.[p.lang], `${target} must point back to ${p.path}`).toBe(p.path)
      }
    }
  })

  it('render a complete head: canonical, hreflang, Open Graph, Twitter, structured data', () => {
    for (const p of pages) {
      const html = renderPage(p, byId)
      expect(html).toContain(`<html lang="${p.lang}">`)
      expect(html).toContain(`<link rel="canonical" href="https://trezutil.com${p.path}">`)
      expect(html).toContain('<meta property="og:title"')
      expect(html).toContain('<meta name="twitter:card" content="summary_large_image">')
      expect(html.match(/<h1>/g)).toHaveLength(1)
      const ld = html.match(/<script type="application\/ld\+json">(.*?)<\/script>/s)
      expect(ld, p.path).toBeTruthy()
      expect(() => JSON.parse(ld[1])).not.toThrow()
      if (p.alternates) expect(html).toContain('hreflang="x-default"')
    }
  })

  it('never state a rating, a price, a review or an address in structured data', () => {
    for (const p of pages) {
      const text = JSON.stringify(jsonLd(p, byId))
      for (const banned of ['aggregateRating', '"offers"', 'review', 'PostalAddress', 'telephone', 'sameAs']) expect(text, `${p.path} ${banned}`).not.toContain(banned)
    }
  })

  it('mark up an FAQ only when the questions are on the page', () => {
    for (const p of pages) {
      const html = renderPage(p, byId)
      for (const f of p.faq ?? []) expect(html).toContain(f.q.replace(/’/g, '’'))
      expect(JSON.stringify(jsonLd(p, byId)).includes('FAQPage')).toBe(!!p.faq?.length)
    }
  })

  it('give every guide breadcrumbs, an Article and internal links', () => {
    for (const p of pages.filter((q) => q.type === 'guide')) {
      const text = JSON.stringify(jsonLd(p, byId))
      expect(text).toContain('"@type":"Article"')
      expect(text).toContain('"@type":"BreadcrumbList"')
      expect(renderPage(p, byId).match(/href="\/fr\//g).length).toBeGreaterThan(3)
    }
  })
})

describe('the quality gate refuses what should not be published', () => {
  const problems = (mutate) => { const g = guide(); mutate(g); return check([...pages.filter((p) => p.path !== g.path), g]) }

  it('a thin page', () => expect(problems((g) => { g.sections = g.sections.slice(0, 1) }).join()).toMatch(/words/))
  it('an unreviewed page', () => expect(problems((g) => { g.reviewed = false }).join()).toMatch(/not reviewed/))
  it('a title that is too long', () => expect(problems((g) => { g.title = 'x'.repeat(80) }).join()).toMatch(/title/))
  it('a duplicated description', () => expect(problems((g) => { g.description = pages[0].description }).join()).toMatch(/same description/))
  it('an address that is not clean', () => expect(problems((g) => { g.path = '/fr/Guides/Acheter_Ici' }).join()).toMatch(/address/))
  it('placeholder text', () => expect(problems((g) => { g.intro = 'Lorem ipsum dolor sit amet' }).join()).toMatch(/placeholder/))
  it('a language alternate that does not exist', () => expect(problems((g) => { g.alternates = { en: '/en/nowhere/' } }).join()).toMatch(/not a published page/))
})

describe('sitemaps and robots', () => {
  const files = sitemaps(pages)

  it('list every published page and nothing else', () => {
    const listed = Object.values(files).join('')
    for (const p of pages) expect(listed).toContain(`<loc>https://trezutil.com${p.path}</loc>`)
    for (const path of PRIVATE_PATHS) expect(listed).not.toContain(`https://trezutil.com${path}`)
    expect(listed.replace(/<\?xml[^>]*\?>/g, '')).not.toContain('?')
  })

  it('make an index of the sitemaps', () => {
    expect(files['sitemap.xml']).toContain('<sitemapindex')
    expect(files['sitemap.xml']).toContain('sitemap-pages.xml')
    expect(files['sitemap.xml']).toContain('sitemap-guides.xml')
  })

  it('robots.txt closes the private screens and the API, opens the build assets, and names the sitemap', () => {
    const r = robotsTxt()
    for (const p of ['/api/', '/admin/', '/business/', '/c/', '/purchases/', '/negotiations/', '/settings']) expect(r).toContain(`Disallow: ${p}`)
    expect(r).toContain('Allow: /assets/')
    expect(r).not.toMatch(/Disallow: \/\s*$/m)
    expect(r).toContain('Sitemap: https://trezutil.com/sitemap.xml')
  })
})

describe('the build', () => {
  it('writes the pages, the 404 page, robots.txt and the sitemaps into the web app', async () => {
    const dist = await mkdtemp(path.join(os.tmpdir(), 'seo-'))
    await writeFile(path.join(dist, 'index.html'), '<html></html>')
    const r = await build(dist)
    expect(r.pages).toBe(pages.length)
    for (const file of ['fr/index.html', 'fr/guides/negocier-le-prix/index.html', 'en/index.html', '404.html', 'robots.txt', 'sitemap.xml', 'sitemap-pages.xml', 'sitemap-guides.xml']) {
      expect((await stat(path.join(dist, file))).size, file).toBeGreaterThan(0)
    }
    expect(await readFile(path.join(dist, '404.html'), 'utf8')).toContain('noindex')
  })

  it('counts words from visible text only', () => {
    expect(wordsOf({ h1: 'Un deux', intro: 'trois [quatre](/x)', sections: [{ h2: 'cinq', paragraphs: ['six **sept**'] }] })).toBe(7)
  })
})
