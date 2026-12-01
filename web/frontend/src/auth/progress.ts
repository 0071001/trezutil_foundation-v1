/*
 * A sign-in under way, kept for this tab. On a phone, going to WhatsApp to read the code often makes the browser load
 * the page again: without this the code just received could not be entered, and another would have to be asked for.
 * Only the request's id and the number are kept, never the code.
 */

export interface PendingCode { requestId: string; phone: string; expiresAt: string }

const CODE_KEY = 'trezutil_signin_code'
const RESUME_KEY = 'trezutil_signin_resume'

export function pendingCode(): PendingCode | null {
  try {
    const v = JSON.parse(sessionStorage.getItem(CODE_KEY) ?? 'null') as Partial<PendingCode> | null
    if (!v || typeof v.requestId !== 'string' || typeof v.phone !== 'string' || !(Date.parse(String(v.expiresAt)) > Date.now())) return null
    return { requestId: v.requestId, phone: v.phone, expiresAt: String(v.expiresAt) }
  } catch {
    return null
  }
}

export function keepPendingCode(value: PendingCode | null) {
  try {
    if (value) sessionStorage.setItem(CODE_KEY, JSON.stringify(value))
    else sessionStorage.removeItem(CODE_KEY)
  } catch { /* this page only */ }
}

/** A visitor stopped while ordering: once signed in, the cart opens again. Nothing is ordered by itself. */
export function resumeCartAfterSignIn() {
  try { sessionStorage.setItem(RESUME_KEY, 'cart') } catch { /* this page only */ }
}

export function takeCartResume(): boolean {
  try {
    const wanted = sessionStorage.getItem(RESUME_KEY) === 'cart'
    if (wanted) sessionStorage.removeItem(RESUME_KEY)
    return wanted
  } catch {
    return false
  }
}

export function forgetSignInProgress() {
  keepPendingCode(null)
  takeCartResume()
}
