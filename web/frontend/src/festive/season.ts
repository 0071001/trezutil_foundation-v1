/*
 * The festive season: Christmas from 15 to 25 December, New Year from 26 December to 5 January, by the date in
 * Kinshasa. Outside these days nothing festive is shown and nothing has to be switched off: the season is decided by
 * the date alone, so it ends by itself on 5 January and comes back by itself on 15 December.
 */

export type Festive = { kind: 'christmas' | 'newyear'; year: number }

const TIME_ZONE = 'Africa/Kinshasa'

/** The calendar day in Kinshasa (the visitor's own clock may be anywhere). */
export function kinshasaDay(now: Date): { year: number; month: number; day: number } {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: TIME_ZONE, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(now)
  const get = (type: string) => Number(parts.find((p) => p.type === type)?.value)
  return { year: get('year'), month: get('month'), day: get('day') }
}

/** The season of a moment, or null outside it. `year` is the year being wished: 5 January 2027 wishes 2027, 31 December 2026 too. */
export function festiveSeason(now: Date = new Date()): Festive | null {
  const { year, month, day } = kinshasaDay(now)
  if (month === 12 && day >= 15 && day <= 25) return { kind: 'christmas', year }
  if (month === 12 && day >= 26) return { kind: 'newyear', year: year + 1 }
  if (month === 1 && day <= 5) return { kind: 'newyear', year }
  return null
}

/** `?festive=christmas` or `?festive=newyear` previews a season, `?festive=off` hides it; nothing else changes it. */
export function festiveFor(now: Date, search: string): Festive | null {
  const forced = new URLSearchParams(search).get('festive')
  if (forced === 'off') return null
  if (forced === 'christmas' || forced === 'newyear') {
    const { year } = kinshasaDay(now)
    return { kind: forced, year: forced === 'newyear' ? year + 1 : year }
  }
  return festiveSeason(now)
}

/** Time until the next check: the season is re-read every ten minutes, so it ends at midnight without a reload. */
export const RECHECK_MS = 10 * 60 * 1000
