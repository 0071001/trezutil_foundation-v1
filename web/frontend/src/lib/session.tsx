import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { authApi } from '@/api/auth'
import { SESSION_CHANGED_EVENT, tokens } from '@/api/client'
import { resetConversationChannel } from '@/api/conversations'
import { forgetGuestVisit } from '@/conversation/continuity'
import { forgetSignInProgress } from '@/auth/progress'
import type { User } from '@/types'

interface SessionState {
  /** undefined while the stored session is being checked. */
  user: User | null | undefined
  signedIn: boolean
  /** True after an explicit sign-out (protected pages then go home, not to sign-in). */
  signedOut: boolean
  refreshUser: () => Promise<void>
  /** The sign-in that just succeeded answered with this account: it is the session's from now. */
  completeSignIn: (user: User) => void
  signOut: () => void
}

const SessionContext = createContext<SessionState | null>(null)

export function SessionProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null | undefined>(() => (tokens.access() ? undefined : null))
  const [signedOut, setSignedOut] = useState(false)

  const refreshUser = useCallback(async () => {
    if (!tokens.access()) { setUser(null); return }
    try {
      setUser(await authApi.me())
      setSignedOut(false)
    } catch {
      // An expired session is renewed or cleared by the HTTP client.
      setUser(null)
    }
  }, [])

  useEffect(() => { void refreshUser() }, [refreshUser])

  useEffect(() => {
    const onChange = () => { if (!tokens.access()) setUser(null) }
    window.addEventListener(SESSION_CHANGED_EVENT, onChange)
    // Another tab signed in or out.
    const onStorage = (e: StorageEvent) => { if (e.key?.startsWith('trezutil_')) void refreshUser() }
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(SESSION_CHANGED_EVENT, onChange)
      window.removeEventListener('storage', onStorage)
    }
  }, [refreshUser])

  const completeSignIn = useCallback((signed: User) => {
    setSignedOut(false)
    setUser(signed)
  }, [])

  const signOut = useCallback(() => {
    authApi.signOut()
    forgetGuestVisit()
    forgetSignInProgress()
    try { localStorage.removeItem('trezutil_cart') } catch { /* ignore */ }
    window.dispatchEvent(new StorageEvent('storage', { key: 'trezutil_cart' }))
    resetConversationChannel()
    try { sessionStorage.removeItem('trezutil_thread') } catch { /* ignore */ }
    setSignedOut(true)
    setUser(null)
  }, [])

  const value = useMemo(() => ({ user, signedIn: !!user, signedOut, refreshUser, completeSignIn, signOut }), [user, signedOut, refreshUser, completeSignIn, signOut])
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export function useSession(): SessionState {
  const ctx = useContext(SessionContext)
  if (!ctx) throw new Error('useSession outside SessionProvider')
  return ctx
}

/**
 * Only addresses inside this site are accepted as post-login destinations. The value is read the way the browser would
 * read it (a tab or a line break inside "//host" disappears, a backslash counts as a slash), and what comes back is
 * the normalised path: never another site, never the sign-in screen itself.
 */
export function safeReturnTo(value: string | null | undefined, fallback = '/'): string {
  // eslint-disable-next-line no-control-regex
  if (!value || value.length > 600 || !value.startsWith('/') || /[\\\u0000-\u001f\u007f]/.test(value)) return fallback
  const here = 'https://trezutil.invalid'
  let url: URL
  try { url = new URL(value, here) } catch { return fallback }
  if (url.origin !== here || url.pathname.startsWith('//')) return fallback
  if (url.pathname.startsWith('/login') || url.pathname.startsWith('/register')) return fallback
  return url.pathname + url.search + url.hash
}
