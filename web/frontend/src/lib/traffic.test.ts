import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { setTrafficTransport, track, trackView } from '@/lib/traffic'

type Sent = Record<string, string | boolean>
let sent: Sent[] = []
beforeEach(() => { sent = []; setTrafficTransport((p) => sent.push(p)); window.history.pushState({}, '', '/') })
afterEach(() => setTrafficTransport(null))

describe('audience measurement', () => {
  it('reports a screen with its path and the campaign of the first one only', () => {
    trackView('/purchases', '?utm_source=facebook&utm_medium=social&utm_campaign=noel&secret=1')
    trackView('/suppliers', '?utm_source=facebook')
    expect(sent[0]).toMatchObject({ kind: 'view', path: '/purchases', utm_source: 'facebook', utm_medium: 'social', utm_campaign: 'noel' })
    expect(JSON.stringify(sent)).not.toContain('secret')
    expect(sent[1]).toMatchObject({ kind: 'view', path: '/suppliers' })
    expect(sent[1]).not.toHaveProperty('utm_source')
    expect(String(sent[1]!.referrer)).toContain('/purchases')
  })

  it('never reports the administration or a live tracking page', () => {
    trackView('/admin/traffic'); trackView('/suivi/abc123')
    window.history.pushState({}, '', '/admin/orders'); track('search', { term: 'riz' })
    expect(sent).toEqual([])
  })

  it('reports an action with only what says what interests the visitor', () => {
    window.history.pushState({}, '', '/c/42')
    track('offer_view', { vertical: 'products', category: 'Riz' })
    expect(sent).toEqual([expect.objectContaining({ kind: 'event', name: 'offer_view', vertical: 'products', category: 'Riz', path: '/c/42' })])
    expect(sent[0]).not.toHaveProperty('term')
  })
})
