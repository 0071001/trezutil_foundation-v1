/*
 * What a visitor wrote during this visit, so that signing in keeps it. Only the ids are noted, for this tab: the
 * conversations themselves stay where the store keeps them. The server decides on its own whether each one may be
 * attached to the account (POST /conversations/claim).
 */

const KEY = 'trezutil_guest_visit'
const MAX = 20

export function guestVisit(): string[] {
  try {
    const list = JSON.parse(sessionStorage.getItem(KEY) ?? '[]') as unknown
    return Array.isArray(list) ? list.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

/** The conversation is part of this visit, or the one the person is signing in from. */
export function keepForSignIn(id: string) {
  if (!id) return
  try { sessionStorage.setItem(KEY, JSON.stringify([...guestVisit().filter((x) => x !== id), id].slice(-MAX))) } catch { /* this page only */ }
}

export function forgetGuestVisit() {
  try { sessionStorage.removeItem(KEY) } catch { /* nothing kept */ }
}
