import type { Dish, GroupInput, Window } from '@/api/food'

/** "11:30" <-> minutes from midnight. 24:00 is a valid closing time. */
export const toMinutes = (hhmm: string): number | null => {
  const m = /^(\d{1,2}):(\d{2})$/.exec(hhmm)
  if (!m) return null
  const v = Number(m[1]) * 60 + Number(m[2])
  return Number(m[2]) < 60 && v <= 1440 ? v : null
}
export const toClock = (minutes: number): string => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`

/** A weekday's two possible services as typed in the form ("" = none). */
export interface DayServices { open1: string; close1: string; open2: string; close2: string }
export const emptyDay = (): DayServices => ({ open1: '', close1: '', open2: '', close2: '' })

export function toDays(windows: Window[]): DayServices[] {
  // A time input cannot show 24:00: closing at midnight is shown as 00:00, which means the same.
  const closing = (minutes: number) => toClock(minutes % 1440)
  return Array.from({ length: 7 }, (_, weekday) => {
    const [a, b] = windows.filter((w) => w.weekday === weekday).sort((x, y) => x.open - y.open)
    return { open1: a ? toClock(a.open) : '', close1: a ? closing(a.close) : '', open2: b ? toClock(b.open) : '', close2: b ? closing(b.close) : '' }
  })
}

/** The windows to save. An incomplete or unreadable service returns null, so that nothing is saved by mistake.
 *  A closing time earlier than the opening runs past midnight, which the server allows. */
export function toWindows(days: DayServices[]): Window[] | null {
  const out: Window[] = []
  for (const [weekday, d] of days.entries()) {
    for (const [o, c] of [[d.open1, d.close1], [d.open2, d.close2]]) {
      if (!o && !c) continue
      const open = toMinutes(o)
      const close = toMinutes(c)
      if (open === null || close === null || open >= 1440 || open === close) return null
      out.push({ weekday, open, close })
    }
  }
  return out
}

/** "Frites; Banane +1.5" -> options; the surcharge is optional and never negative. */
export function parseOptions(text: string): { name: string; price_delta_minor: number }[] {
  return text.split(/[;\n]/).map((part) => part.trim()).filter(Boolean).map((part) => {
    const m = /^(.*?)\s*\+\s*(\d+(?:[.,]\d{1,2})?)$/.exec(part)
    return m ? { name: m[1].trim(), price_delta_minor: Math.round(Number(m[2].replace(',', '.')) * 100) } : { name: part, price_delta_minor: 0 }
  }).filter((o) => o.name)
}
export const optionsText = (options: { name: string; price_delta_minor: number }[]): string =>
  options.map((o) => (o.price_delta_minor ? `${o.name} +${o.price_delta_minor / 100}` : o.name)).join('; ')

export interface GroupDraft { name: string; required: boolean; multiple: boolean; options: string }
export const emptyGroup = (): GroupDraft => ({ name: '', required: true, multiple: false, options: '' })

export function toGroups(drafts: GroupDraft[]): GroupInput[] {
  return drafts.map((g) => {
    const options = parseOptions(g.options)
    return { name: g.name.trim(), min: g.required ? 1 : 0, max: g.multiple ? options.length : 1, options }
  }).filter((g) => g.name && g.options.length > 0)
}
export const toDrafts = (dish: Dish): GroupDraft[] =>
  dish.option_groups.map((g) => ({ name: g.name, required: g.min > 0, multiple: g.max > 1, options: optionsText(g.options) }))
