/*
 * What only the iOS / Android shell needs, loaded only there (nothing here runs in a browser):
 * the hardware back button, the status bar, the splash screen, links that leave Trezutil, and speech recognition
 * (the system web views do not offer the browser's own).
 */

import { isNative } from '@/lib/native'
import { isDark } from '@/lib/theme'

/** True for a link that leaves Trezutil: it opens in the system browser, so the app is never lost behind it. */
export function isExternalLink(href: string, here: string = window.location.origin): boolean {
  try {
    const url = new URL(href, here)
    if (url.protocol === 'tel:' || url.protocol === 'mailto:' || url.protocol === 'sms:') return true
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.origin !== here
  } catch { return false }
}

export async function initNative(): Promise<void> {
  if (!isNative()) return
  document.documentElement.classList.add('is-native')

  const [{ App }, { StatusBar, Style }, { SplashScreen }, { Browser }] = await Promise.all([
    import('@capacitor/app'), import('@capacitor/status-bar'), import('@capacitor/splash-screen'), import('@capacitor/browser'),
  ])

  // The back button goes back through the app's own history, and leaves the app from its first screen.
  void App.addListener('backButton', ({ canGoBack }) => {
    if (canGoBack || window.history.length > 1) window.history.back()
    else void App.exitApp()
  })

  // Dark text on a light page, light text on a dark one; follows the theme.
  const paint = () => { void StatusBar.setStyle({ style: isDark() ? Style.Dark : Style.Light }).catch(() => undefined) }
  paint()
  new MutationObserver(paint).observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-theme'] })

  // Links that leave Trezutil (WhatsApp, a supplier's site, a phone number) open outside the app.
  document.addEventListener('click', (event) => {
    const anchor = (event.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
    if (!anchor || event.defaultPrevented) return
    const href = anchor.getAttribute('href') ?? ''
    if (!isExternalLink(href)) return
    event.preventDefault()
    void Browser.open({ url: new URL(href, window.location.href).toString() })
  }, true)

  const nativeOpen = window.open.bind(window)
  window.open = ((url?: string | URL, ...rest: unknown[]) => {
    if (url && isExternalLink(String(url))) { void Browser.open({ url: String(url) }); return null }
    return nativeOpen(url as string, ...(rest as [string?, string?]))
  }) as typeof window.open

  await installSpeech()
  void SplashScreen.hide()
}

interface NativeResult { isFinal: boolean; 0: { transcript: string }; length: 1 }

/** Gives the app the same speech-recognition object the browser has, backed by the phone's own recogniser. */
async function installSpeech(): Promise<void> {
  const { SpeechRecognition } = await import('@capacitor-community/speech-recognition')
  const available = await SpeechRecognition.available().catch(() => ({ available: false }))
  if (!available.available) return

  class NativeRecognition {
    lang = 'fr-FR'
    interimResults = true
    continuous = false
    onresult: ((e: { resultIndex: number; results: NativeResult[] }) => void) | null = null
    onerror: ((e: { error: string }) => void) | null = null
    onend: (() => void) | null = null
    private last = ''
    private ended = false
    private handles: Array<{ remove: () => Promise<void> }> = []

    private emit(text: string, isFinal: boolean) {
      this.onresult?.({ resultIndex: 0, results: [{ isFinal, 0: { transcript: text }, length: 1 }] })
    }

    private async finish() {
      if (this.ended) return
      this.ended = true
      if (this.last) this.emit(this.last, true)
      await Promise.all(this.handles.map((h) => h.remove().catch(() => undefined)))
      this.handles = []
      this.onend?.()
    }

    start() {
      this.ended = false
      this.last = ''
      void (async () => {
        try {
          const permission = await SpeechRecognition.requestPermissions()
          if (permission.speechRecognition !== 'granted') { this.onerror?.({ error: 'not-allowed' }); await this.finish(); return }
          this.handles.push(await SpeechRecognition.addListener('partialResults', (data) => {
            this.last = data.matches?.[0] ?? this.last
            if (this.last && this.interimResults) this.emit(this.last, false)
          }))
          this.handles.push(await SpeechRecognition.addListener('listeningState', (data) => { if (data.status === 'stopped') void this.finish() }))
          await SpeechRecognition.start({ language: this.lang, partialResults: true, popup: false, maxResults: 1 })
        } catch {
          this.onerror?.({ error: 'audio-capture' })
          await this.finish()
        }
      })()
    }

    stop() { void SpeechRecognition.stop().catch(() => undefined) }
    abort() { this.onresult = null; this.stop() }
  }

  ;(window as unknown as { SpeechRecognition: unknown }).SpeechRecognition = NativeRecognition
}
