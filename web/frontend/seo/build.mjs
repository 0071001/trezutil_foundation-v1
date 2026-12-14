// Pre-renders the public pages into the built web app: `node seo/build.mjs` after `vite build`.
// It fails (exit 1) when a page does not pass the quality gate, so nothing thin or unfinished is published.
import { mkdir, writeFile, readFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { frPages } from './content/fr.mjs'
import { enPages } from './content/en.mjs'
import { drafts } from './content/drafts.mjs'
import { supplierPages } from './content/suppliers.mjs'
import { check } from './quality.mjs'
import { renderNotFound, renderPage, robotsTxt, sitemaps } from './render.mjs'

export const pages = [...frPages, ...enPages, ...supplierPages]

export async function build(dist) {
  const problems = check(pages)
  if (problems.length) throw new Error('SEO quality gate failed:\n - ' + problems.join('\n - '))
  const byId = new Map(pages.map((p) => [p.id, p]))
  for (const p of pages) {
    const file = path.join(dist, p.path, 'index.html')
    await mkdir(path.dirname(file), { recursive: true })
    await writeFile(file, renderPage(p, byId), 'utf8')
  }
  await writeFile(path.join(dist, '404.html'), renderNotFound(), 'utf8')
  await writeFile(path.join(dist, 'robots.txt'), robotsTxt(), 'utf8')
  for (const [name, xml] of Object.entries(sitemaps(pages))) await writeFile(path.join(dist, name), xml, 'utf8')
  return { pages: pages.length, drafts: drafts.length }
}

const here = fileURLToPath(import.meta.url)
if (process.argv[1] && path.resolve(process.argv[1]) === here) {
  const dist = path.resolve(path.dirname(here), '..', 'dist')
  try { await readFile(path.join(dist, 'index.html')) } catch { console.error('seo: build the web app first (vite build): ' + dist + ' has no index.html'); process.exit(1) }
  try {
    const r = await build(dist)
    console.log(`seo: ${r.pages} pages rendered, sitemap and robots.txt written (${r.drafts} drafts kept out)`)
  } catch (e) {
    console.error(String(e.message || e))
    process.exit(1)
  }
}
