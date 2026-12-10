import { describe, expect, it } from 'vitest'
import { emptyDay, parseOptions, toDays, toGroups, toWindows } from '@/food/menuModel'

describe('the menu forms', () => {
  it('reads answers and their surcharge, never a negative one', () => {
    expect(parseOptions('Frites; Banane plantain +1,5 ; Riz+2\n ; ')).toEqual([
      { name: 'Frites', price_delta_minor: 0 }, { name: 'Banane plantain', price_delta_minor: 150 }, { name: 'Riz', price_delta_minor: 200 },
    ])
    expect(parseOptions('Sans piment -1')).toEqual([{ name: 'Sans piment -1', price_delta_minor: 0 }])
  })

  it('turns choices into min and max, and drops an unfinished one', () => {
    expect(toGroups([
      { name: 'Taille', required: true, multiple: false, options: 'Petite; Grande +3' },
      { name: 'Suppléments', required: false, multiple: true, options: 'Oeuf +0.5; Fromage +1' },
      { name: '', required: true, multiple: false, options: 'x' },
      { name: 'Vide', required: true, multiple: false, options: '' },
    ]).map((g) => [g.name, g.min, g.max, g.options.length])).toEqual([['Taille', 1, 1, 2], ['Suppléments', 0, 2, 2]])
  })

  it('keeps two services and a night, and refuses a half-filled one', () => {
    const days = Array.from({ length: 7 }, emptyDay)
    days[1] = { open1: '11:00', close1: '15:00', open2: '18:00', close2: '02:00' }
    days[2] = { open1: '00:00', close1: '00:00', open2: '', close2: '' }
    expect(toWindows(days)).toBeNull() // opening equal to closing is not a service
    days[2] = { open1: '09:00', close1: '', open2: '', close2: '' }
    expect(toWindows(days)).toBeNull()
    days[2] = emptyDay()
    const windows = toWindows(days)
    expect(windows).toEqual([{ weekday: 1, open: 660, close: 900 }, { weekday: 1, open: 1080, close: 120 }])
    expect(toWindows(toDays(windows!))).toEqual(windows)
    expect(toDays([{ weekday: 3, open: 480, close: 1440 }])[3]).toMatchObject({ open1: '08:00', close1: '00:00' })
    expect(toWindows(toDays([{ weekday: 3, open: 480, close: 1440 }]))).toEqual([{ weekday: 3, open: 480, close: 0 }])
  })
})
