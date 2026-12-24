import { describe, expect, it } from 'vitest'
import { festiveFor, festiveSeason } from '@/festive/season'

// Noon in Kinshasa (UTC+1, no daylight saving) is 11:00 UTC.
const at = (iso: string) => new Date(`${iso}T11:00:00Z`)

describe('festive season', () => {
  it('is off before 15 December and from 6 January until the next season', () => {
    for (const d of ['2026-06-01', '2026-11-30', '2026-12-14', '2027-01-06', '2027-03-15']) expect(festiveSeason(at(d))).toBeNull()
  })

  it('is Christmas from 15 to 25 December', () => {
    for (const d of ['2026-12-15', '2026-12-24', '2026-12-25']) expect(festiveSeason(at(d))).toEqual({ kind: 'christmas', year: 2026 })
  })

  it('is New Year from 26 December to 5 January and wishes the coming year', () => {
    expect(festiveSeason(at('2026-12-26'))).toEqual({ kind: 'newyear', year: 2027 })
    expect(festiveSeason(at('2026-12-31'))).toEqual({ kind: 'newyear', year: 2027 })
    expect(festiveSeason(at('2027-01-01'))).toEqual({ kind: 'newyear', year: 2027 })
    expect(festiveSeason(at('2027-01-05'))).toEqual({ kind: 'newyear', year: 2027 })
  })

  it('ends by itself and comes back the year after', () => {
    expect(festiveSeason(at('2027-01-06'))).toBeNull()
    expect(festiveSeason(at('2027-12-20'))).toEqual({ kind: 'christmas', year: 2027 })
  })

  it('follows the date in Kinshasa, not the visitor\'s clock', () => {
    // 23:30 UTC on the 5th is 00:30 on the 6th in Kinshasa: the season is over.
    expect(festiveSeason(new Date('2027-01-05T23:30:00Z'))).toBeNull()
    // 23:30 UTC on 14 December is already the 15th in Kinshasa.
    expect(festiveSeason(new Date('2026-12-14T23:30:00Z'))).toEqual({ kind: 'christmas', year: 2026 })
  })

  it('can be previewed or hidden from the address, and nothing else', () => {
    const summer = at('2026-07-01')
    expect(festiveFor(summer, '')).toBeNull()
    expect(festiveFor(summer, '?festive=christmas')).toEqual({ kind: 'christmas', year: 2026 })
    expect(festiveFor(summer, '?festive=newyear')).toEqual({ kind: 'newyear', year: 2027 })
    expect(festiveFor(at('2026-12-24'), '?festive=off')).toBeNull()
    expect(festiveFor(summer, '?festive=whatever')).toBeNull()
  })
})
