import type { Dish } from '@/api/food'
import type { CartLine } from '@/api/foodOrders'

/** A line as kept on the device: what the server needs, plus the words to show it. Prices are only the server's. */
export interface StoredLine extends CartLine { title: string; labels: string[] }

const key = (storeId: string) => `tz-food-cart:${storeId}`

export function loadCart(storeId: string): StoredLine[] {
  try {
    const raw = JSON.parse(window.localStorage.getItem(key(storeId)) ?? '[]') as unknown
    return Array.isArray(raw) ? (raw as StoredLine[]).filter((l) => l && typeof l.listing_id === 'string' && l.quantity > 0) : []
  } catch { return [] }
}

export function saveCart(storeId: string, lines: StoredLine[]): void {
  try {
    if (lines.length) window.localStorage.setItem(key(storeId), JSON.stringify(lines))
    else window.localStorage.removeItem(key(storeId))
  } catch { /* the cart still works for this visit */ }
}

/** The options still missing: the names of the required groups with too few answers. */
export function missingChoices(dish: Dish, picked: Record<string, string[]>): string[] {
  return dish.option_groups.filter((g) => (picked[g.id]?.length ?? 0) < g.min).map((g) => g.name)
}

/** Adds a dish with its choices; the same dish with the same choices and note adds to its quantity. */
export function addLine(lines: StoredLine[], dish: Dish, picked: Record<string, string[]>, note: string): StoredLine[] {
  const choices = dish.option_groups.filter((g) => picked[g.id]?.length).map((g) => ({ group_id: g.id, option_ids: [...picked[g.id]].sort() }))
  const labels = dish.option_groups.flatMap((g) => g.options.filter((o) => picked[g.id]?.includes(o.id)).map((o) => o.name))
  const same = (l: StoredLine) => l.listing_id === dish.listing_id && l.note === note && JSON.stringify(l.choices) === JSON.stringify(choices)
  if (lines.some(same)) return lines.map((l) => (same(l) ? { ...l, quantity: Math.min(20, l.quantity + 1) } : l))
  return [...lines, { listing_id: dish.listing_id, quantity: 1, choices, note, title: dish.title, labels }]
}

export const forServer = (lines: StoredLine[]): CartLine[] => lines.map(({ listing_id, quantity, choices, note }) => ({ listing_id, quantity, choices, note }))
