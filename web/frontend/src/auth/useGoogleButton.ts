import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { authApi } from '@/api/auth'
import { googleButtonWidth, renderGoogleButton } from '@/lib/google'
import { isNative } from '@/lib/native'
import { useTheme } from '@/lib/theme'

/*
 * Google's button, drawn once and kept. Redrawing it replaces Google's frame: done while the person is choosing their
 * account, the answer is lost, or comes back carrying a number (nonce) the page no longer holds. So it is drawn again
 * only when something requires it: a refused attempt (the nonce is used up), a nonce about to expire, another theme or
 * another width. Each drawing hands its own nonce to its own callback.
 */

export type GoogleButtonState = 'loading' | 'off' | 'ready' | 'busy' | 'unavailable'

/** The server accepts a nonce for 10 minutes: a button older than this is drawn again. */
const NONCE_LIFE_MS = 9 * 60_000

export function useGoogleButton(holder: RefObject<HTMLDivElement | null>, options: {
  /** False: nothing is asked of the server or of Google. */
  enabled?: boolean
  text: 'continue_with' | 'signin_with'
  /** Receives Google's ID token with the nonce it was asked with; resolves true when a new button is needed. */
  onCredential: (credential: string, nonce: string) => Promise<boolean>
}) {
  const enabled = options.enabled ?? true
  const [state, setState] = useState<GoogleButtonState>('loading')
  const latest = useRef(options)
  latest.current = options
  const drawing = useRef(0)
  const busy = useRef(false)
  const drawn = useRef({ at: 0, width: 0 })
  const alive = useRef(true)

  const draw = useCallback(async () => {
    const turn = ++drawing.current
    const current = () => alive.current && turn === drawing.current
    try {
      // Google refuses to sign in from an embedded view: in the apps, people use their phone number.
      if (isNative()) { setState('off'); return }
      const providers = await authApi.providers()
      if (!current()) return
      if (!providers.google.enabled) { setState('off'); return }
      const nonce = await authApi.googleNonce()
      const parent = holder.current
      if (!current() || !parent) return
      await renderGoogleButton(parent, {
        clientId: providers.google.clientId, nonce, text: latest.current.text,
        onCredential: (credential) => {
          if (busy.current) return
          busy.current = true
          setState('busy')
          const over = (again: boolean) => {
            busy.current = false
            if (!alive.current) return
            if (again) void draw() // a nonce works once
            else setState('ready')
          }
          void latest.current.onCredential(credential, nonce).then(over, () => over(true))
        },
      })
      if (!current()) return
      drawn.current = { at: Date.now(), width: googleButtonWidth(parent) }
      setState('ready')
    } catch {
      if (current()) setState('unavailable')
    }
  }, [holder])

  const theme = useTheme()
  useEffect(() => {
    alive.current = true
    if (enabled && !busy.current) void draw()
    return () => { alive.current = false }
  }, [enabled, theme, draw])

  useEffect(() => {
    if (!enabled) return
    const again = () => { if (!busy.current && !document.hidden && drawn.current.at) void draw() }
    const stale = () => { if (Date.now() - drawn.current.at > NONCE_LIFE_MS) again() }
    const timer = setInterval(stale, 30_000)
    document.addEventListener('visibilitychange', stale)
    const system = window.matchMedia?.('(prefers-color-scheme: dark)')
    system?.addEventListener?.('change', again)
    const parent = holder.current
    const observer = parent && typeof ResizeObserver !== 'undefined'
      ? new ResizeObserver(() => { if (drawn.current.width && Math.abs(googleButtonWidth(parent) - drawn.current.width) > 8) again() })
      : null
    if (parent) observer?.observe(parent)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', stale)
      system?.removeEventListener?.('change', again)
      observer?.disconnect()
    }
  }, [enabled, draw, holder])

  return { state, retry: () => { setState('loading'); void draw() } }
}
