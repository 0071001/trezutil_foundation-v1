import { wordsOf } from './render.mjs'

/*
 * The publication gate. A page is published (rendered, put in the sitemap) only when it passes every rule; the build
 * fails otherwise, so a thin or unfinished page can never reach the index by accident. Drafts are listed in
 * content/drafts.mjs with the reason they wait, and are neither rendered nor in the sitemap.
 */

const MIN_WORDS = { landing: 280, guide: 480, howto: 300, 'guides-index': 60, page: 200 }

export function check(pages) {
  const problems = []
  const titles = new Map()
  const descriptions = new Map()
  const paths = new Set()
  for (const p of pages) {
    const at = `${p.path}`
    if (paths.has(p.path)) problems.push(`${at}: address used twice`)
    paths.add(p.path)
    if (!/^\/(fr|en)\/([a-z0-9-]+\/)*$/.test(p.path)) problems.push(`${at}: the address must be lowercase, hyphenated, language-prefixed and end with a slash`)
    if (!p.reviewed) problems.push(`${at}: not reviewed (reviewed must be true to publish)`)
    if (!p.title || p.title.length > 65) problems.push(`${at}: title missing or longer than 65 characters (${p.title?.length ?? 0})`)
    if (!p.description || p.description.length < 70 || p.description.length > 160) problems.push(`${at}: description must be 70–160 characters (${p.description?.length ?? 0})`)
    if (!p.h1) problems.push(`${at}: no h1`)
    if (!/^\d{4}-\d{2}-\d{2}$/.test(p.published ?? '') || !/^\d{4}-\d{2}-\d{2}$/.test(p.updated ?? '')) problems.push(`${at}: published/updated must be dates (YYYY-MM-DD)`)
    const need = MIN_WORDS[p.type] ?? MIN_WORDS.page
    const words = wordsOf(p)
    if (words < need) problems.push(`${at}: ${words} words, a ${p.type} needs at least ${need}`)
    for (const [map, key, what] of [[titles, p.title, 'title'], [descriptions, p.description, 'description']]) {
      if (map.has(key)) problems.push(`${at}: same ${what} as ${map.get(key)}`)
      map.set(key, at)
    }
    const body = JSON.stringify(p.sections ?? []) + (p.intro ?? '') + JSON.stringify(p.cards ?? [])
    const internal = (body.match(/\]\(\/[^)]*\)|"href":"\//g) ?? []).length + (p.related?.length ?? 0)
    if (p.type === 'guide' && internal < 2) problems.push(`${at}: a guide needs at least two internal links`)
    if (/lorem ipsum|à compléter|\[TODO|XXX/i.test(JSON.stringify(p))) problems.push(`${at}: placeholder text left in the page`)
    for (const l of Object.values(p.alternates ?? {})) {
      if (!pages.some((q) => q.path === l)) problems.push(`${at}: alternate ${l} is not a published page`)
    }
  }
  return problems
}
