import { useEffect, useMemo, useState } from 'react'
import { t } from '@/lib/i18n'
import { festiveFor, RECHECK_MS, type Festive } from '@/festive/season'
import '@/styles/festive.css'

/*
 * The festive layer: a garland along the top, a few snowflakes and a short greeting. It is decoration only: it
 * takes no clicks, hides itself for people who ask for less motion (the snow stays still and thin), and a person can
 * close the greeting and stop the snow for the rest of the season.
 */

const FLAKES = 26
const OFF_KEY = 'trezutil.festive.off'

const offFor = (f: Festive | null): boolean => {
  try { return !!f && localStorage.getItem(OFF_KEY) === `${f.kind}-${f.year}` } catch { return false }
}

export function FestiveLayer() {
  const [season, setSeason] = useState<Festive | null>(() => festiveFor(new Date(), typeof location === 'undefined' ? '' : location.search))
  const [quiet, setQuiet] = useState(() => offFor(season))

  useEffect(() => {
    const check = () => setSeason((current) => {
      const next = festiveFor(new Date(), location.search)
      return current?.kind === next?.kind && current?.year === next?.year ? current : next
    })
    const id = window.setInterval(check, RECHECK_MS)
    return () => window.clearInterval(id)
  }, [])

  useEffect(() => {
    const root = document.documentElement
    if (season) root.dataset.festive = season.kind
    else delete root.dataset.festive
    return () => { delete root.dataset.festive }
  }, [season])

  // The flakes are fixed per page load: position, size, speed and delay are spread by a small recipe, not by chance on every render.
  const flakes = useMemo(() => Array.from({ length: FLAKES }, (_, i) => ({
    left: `${(i * 37 + 11) % 100}%`,
    size: 4 + ((i * 5) % 7),
    duration: 11 + ((i * 7) % 12),
    delay: -((i * 3) % 17),
    drift: ((i * 13) % 41) - 20,
  })), [])

  if (!season) return null
  const greeting = season.kind === 'christmas' ? t('Joyeux Noël de la part de Trezutil') : t('Bonne année {year} de la part de Trezutil', { year: season.year })
  const stop = () => {
    setQuiet(true)
    try { localStorage.setItem(OFF_KEY, `${season.kind}-${season.year}`) } catch { /* private mode: the choice lasts until the page closes */ }
  }
  return (
    <div className="festive" data-kind={season.kind}>
      <div className="festive-garland" aria-hidden="true">{Array.from({ length: 28 }, (_, i) => <i key={i} style={{ animationDelay: `${(i % 7) * -0.4}s` }} />)}</div>
      {!quiet && (
        <div className="festive-snow" aria-hidden="true">
          {flakes.map((f, i) => (
            <i key={i} style={{ left: f.left, width: f.size, height: f.size, animationDuration: `${f.duration}s`, animationDelay: `${f.delay}s`, ['--drift' as string]: `${f.drift}px` }} />
          ))}
        </div>
      )}
      {!quiet && (
        <p className="festive-greeting" role="status">
          <span aria-hidden="true">{season.kind === 'christmas' ? '🎄' : '✦'}</span> {greeting}
          <button type="button" onClick={stop} aria-label={t('Fermer le message de fête et arrêter la neige')}>×</button>
        </p>
      )}
    </div>
  )
}
