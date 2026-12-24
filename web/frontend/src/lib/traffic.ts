import { tokens } from '@/api/client'

/*
 * Audience measurement of the site and the app, sent to Trezutil's own server (never to a third party).
 *
 * What it does not do: no cookie, no identifier stored in the browser, no address, no query string, no sign-in token,
 * no free text beyond a short search term without digits (the server also refuses those). Administrators' screens and
 * live tracking links are never reported. A browser that sends Do Not Track or Global Privacy Control is not measured
 * at all, and nothing is sent while developing.
 *
 * What it does: one "view" per screen, and a few named actions that say what visitors are interested in.
 */

export type TrafficAction = 'search' | 'offer_view' | 'cart_add' | 'negotiate' | 'checkout' | 'signup' | 'whatsapp_click'

export interface TrafficDetails { vertical?: string; category?: string; term?: string }

type Payload = Record<string, string | boolean>
type Transport = (payload: Payload) => void

const ENDPOINT = '/api/v1/traffic/collect'
const SKIPPED = [/^\/admin(\/|$)/, /^\/suivi(\/|$)/]

const optedOut = (): boolean => {
  if (typeof navigator === 'undefined') return true
  const nav = navigator as Navigator & { globalPrivacyControl?: boolean; msDoNotTrack?: string }
  return nav.doNotTrack === '1' || nav.doNotTrack === 'yes' || nav.msDoNotTrack === '1' || nav.globalPrivacyControl === true
}

const defaultTransport: Transport = (payload) => {
  if (import.meta.env.DEV || import.meta.env.MODE === 'test' || optedOut()) return
  try {
    const body = JSON.stringify(payload)
    if (typeof navigator.sendBeacon === 'function' && navigator.sendBeacon(ENDPOINT, new Blob([body], { type: 'application/json' }))) return
    void fetch(ENDPOINT, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body, keepalive: true, credentials: 'omit' }).catch(() => undefined)
  } catch {
    // Measuring the audience never disturbs the visitor.
  }
}

let transport: Transport = defaultTransport
let previous = ''
let first = true

/** Replaces how events leave (tests). */
export function setTrafficTransport(next: Transport | null) {
  transport = next ?? defaultTransport
  previous = ''
  first = true
}

const skipped = (path: string) => SKIPPED.some((re) => re.test(path))

const language = (): string => (typeof document !== 'undefined' && document.documentElement.lang) || (typeof navigator !== 'undefined' ? navigator.language : '') || ''

/** The campaign the first page of a visit was opened with (utm_*), read from the address and never stored. */
function campaign(search: string): Payload {
  const q = new URLSearchParams(search)
  const out: Payload = {}
  for (const key of ['utm_source', 'utm_medium', 'utm_campaign'] as const) {
    const v = q.get(key)
    if (v) out[key] = v.slice(0, 80)
  }
  return out
}

/** Reports one screen. Called on every navigation. */
export function trackView(pathname: string, search = '') {
  if (skipped(pathname)) return
  const payload: Payload = { kind: 'view', path: pathname, lang: language(), signed_in: Boolean(tokens.access()) }
  if (first) {
    // The page the visitor came from, and the campaign: only the first screen of a visit has them.
    payload.referrer = typeof document !== 'undefined' ? document.referrer : ''
    Object.assign(payload, campaign(search))
    first = false
  } else {
    payload.referrer = typeof location !== 'undefined' ? `${location.origin}${previous}` : ''
  }
  previous = pathname
  transport(payload)
}

/** Reports something a visitor did that says what they are interested in. */
export function track(name: TrafficAction, details: TrafficDetails = {}) {
  const path = typeof location !== 'undefined' ? location.pathname : '/'
  if (skipped(path)) return
  const payload: Payload = { kind: 'event', name, path, lang: language(), signed_in: Boolean(tokens.access()) }
  if (details.vertical) payload.vertical = details.vertical
  if (details.category) payload.category = details.category
  if (details.term) payload.term = details.term
  transport(payload)
}
