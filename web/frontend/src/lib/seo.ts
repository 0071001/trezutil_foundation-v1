import { useEffect } from 'react'
import { useLocation } from 'react-router'
import { LEGAL } from '@/lib/legal'

/*
 * What a search engine should do with the page the app is showing. The built page (index.html) describes the home page;
 * every other address of the app overrides it here: its own canonical address, and "noindex" for the private screens
 * (accounts, conversations, orders, the business space, tracking links, administration). The gateway also sends an
 * X-Robots-Tag header for those screens, which holds even for a crawler that does not run scripts.
 */

const PRIVATE = new Set(['login', 'suivi', 'voice', 'admin', 'c', 'operations', 'purchases', 'suppliers', 'supplier', 'business', 'courier', 'negotiations',
  'overview', 'profile', 'search', 'notifications', 'confirmed', 'settings', 'food', 'automations', 'procurement', 'proforma'])

export interface RouteSeo { canonical: string; robots: string }

/** `legalReviewed` false (the legal texts are still drafts with blanks to fill) keeps the legal pages out of the index. */
export function routeSeo(pathname: string, legalReviewed: boolean): RouteSeo {
  const clean = '/' + pathname.split('/').filter(Boolean).join('/')
  const first = clean.split('/')[1] ?? ''
  if (PRIVATE.has(first)) return { canonical: '', robots: 'noindex, nofollow' }
  if (first === 'legal' && !legalReviewed) return { canonical: '', robots: 'noindex, follow' }
  return { canonical: clean, robots: 'index, follow, max-image-preview:large' }
}

function setMeta(name: string, content: string) {
  let el = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)
  if (!el) { el = document.createElement('meta'); el.name = name; document.head.appendChild(el) }
  el.content = content
}

/** Keeps the canonical address and the robots directive of the document in step with the route. */
export function useRouteSeo() {
  const { pathname } = useLocation()
  useEffect(() => {
    const seo = routeSeo(pathname, LEGAL.reviewed)
    setMeta('robots', seo.robots)
    let link = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]')
    if (!seo.canonical) { link?.remove(); return }
    if (!link) { link = document.createElement('link'); link.rel = 'canonical'; document.head.appendChild(link) }
    link.href = window.location.origin + (seo.canonical === '/' ? '/' : seo.canonical)
  }, [pathname])
}
