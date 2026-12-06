import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from '@/App'
// Text uses the device's interface font (the stack ChatGPT declares): nothing to download before the first paint.
import { applyTheme } from '@/lib/theme'
import { initNative } from '@/lib/nativeInit'
// The design of "Redesign Trezutil" (Figma Make) and the states the real data needs, in one stylesheet.
import '@/styles/app.css'
import '@/styles/production.css'
// On a phone: the mobile design (Design Trezutil Mobile App), with its own typefaces served by Trezutil.
import '@/styles/fonts.css'
import '@/styles/mobile.css'

// The light or dark theme is set before the first render, so the page never flashes the other one.
applyTheme()

// In the iOS / Android shell, the native pieces (back button, speech) are ready before the first screen, but never hold it up for long.
void Promise.race([initNative().catch(() => undefined), new Promise((resolve) => setTimeout(resolve, 1500))]).then(() => {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
})
