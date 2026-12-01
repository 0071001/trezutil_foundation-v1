/**
 * A random identifier. Some are secrets (a conversation's channel identity proves who held it before signing in), so
 * they come from the browser's random source even where randomUUID is missing (a page served without HTTPS).
 */
export function newId(): string {
  const c = globalThis.crypto
  if (c?.randomUUID) return c.randomUUID()
  if (c?.getRandomValues) return [...c.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('')
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 12)}-${Math.random().toString(36).slice(2, 12)}`
}
