import { describe, expect, it } from 'vitest'
import { routeSeo } from '@/lib/seo'

describe('routeSeo', () => {
  it('indexes the home page under its own address', () => {
    expect(routeSeo('/', true)).toEqual({ canonical: '/', robots: 'index, follow, max-image-preview:large' })
  })
  it('keeps every private screen out of the index', () => {
    for (const p of ['/c/123', '/purchases/o-1', '/business/orders', '/admin/orders', '/suivi/abc.b.def', '/settings/profile', '/negotiations/n1', '/login', '/courier', '/procurement', '/proforma/1b2c']) {
      expect(routeSeo(p, true).robots).toBe('noindex, nofollow')
      expect(routeSeo(p, true).canonical).toBe('')
    }
  })
  it('keeps the legal pages out of the index until the company has reviewed them', () => {
    expect(routeSeo('/legal/conditions', false).robots).toBe('noindex, follow')
    expect(routeSeo('/legal/conditions', true)).toEqual({ canonical: '/legal/conditions', robots: 'index, follow, max-image-preview:large' })
  })
  it('does not care about a trailing slash', () => {
    expect(routeSeo('/legal/mentions/', true).canonical).toBe('/legal/mentions')
  })
})
