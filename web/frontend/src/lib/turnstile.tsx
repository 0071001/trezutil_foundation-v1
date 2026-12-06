import { useEffect, useRef } from 'react'

/**
 * Cloudflare Turnstile, loaded only when the server asks for a challenge (after several code requests from one
 * address). Nobody sees it on a normal sign-in, and the script is never fetched before it is needed.
 */
declare global {
  interface Window {
    turnstile?: {
      render: (el: HTMLElement, options: Record<string, unknown>) => string
      remove: (id: string) => void
    }
  }
}

const SCRIPT = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
let loading: Promise<void> | null = null

function loadScript(): Promise<void> {
  if (window.turnstile) return Promise.resolve()
  loading ??= new Promise<void>((resolve, reject) => {
    const s = document.createElement('script')
    s.src = SCRIPT
    s.async = true
    s.onload = () => resolve()
    s.onerror = () => { loading = null; reject(new Error('turnstile')) }
    document.head.appendChild(s)
  })
  return loading
}

export function TurnstileBox({ siteKey, onToken }: { siteKey: string; onToken: (token: string) => void }) {
  const host = useRef<HTMLDivElement>(null)
  const callback = useRef(onToken)
  callback.current = onToken
  useEffect(() => {
    let id = ''
    let gone = false
    loadScript().then(() => {
      if (gone || !host.current || !window.turnstile) return
      id = window.turnstile.render(host.current, { sitekey: siteKey, callback: (token: string) => callback.current(token) })
    }).catch(() => undefined)
    return () => { gone = true; if (id) window.turnstile?.remove(id) }
  }, [siteKey])
  return <div ref={host} className="turnstile-box" data-testid="turnstile" />
}

/**
 * A field people never see and scripts fill in. It is off-screen rather than display:none (scripts skip hidden
 * fields), out of the tab order, hidden from screen readers, and named so that browser autofill leaves it alone.
 */
export function Honeypot({ onChange }: { onChange: (value: string) => void }) {
  return (
    <input
      type="text" name="tz_nickname_x" tabIndex={-1} autoComplete="off" aria-hidden="true"
      style={{ position: 'absolute', left: '-10000px', width: 1, height: 1, opacity: 0, pointerEvents: 'none' }}
      onChange={(e) => onChange(e.target.value)}
    />
  )
}
