/*
 * The same app runs in a browser and inside the iOS / Android shell (Capacitor). The shell injects `Capacitor` into the
 * page; nothing else in the code base needs to know which one it is, except the few places listed here.
 */

declare global { interface Window { Capacitor?: { isNativePlatform?: () => boolean; getPlatform?: () => string } } }

export function isNative(): boolean {
  try { return window.Capacitor?.isNativePlatform?.() === true } catch { return false }
}

export function nativePlatform(): 'ios' | 'android' | 'web' {
  const p = window.Capacitor?.getPlatform?.()
  return p === 'ios' || p === 'android' ? p : 'web'
}
