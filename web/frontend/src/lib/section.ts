/*
 * Which part of the app an address belongs to. The page headers take their quiet background picture from it
 * (styles/headers.css, public/headers/<section>.svg), so no page has to choose one itself.
 */

export type Section = 'default' | 'food' | 'delivery' | 'orders' | 'business' | 'negotiation' | 'suppliers' | 'automation' | 'operations' | 'admin'

// The longest prefix wins, so the order here does not matter.
const PREFIXES: [string, Section][] = [
  ['/food', 'food'], ['/business/restaurant', 'food'],
  ['/courier', 'delivery'], ['/suivi', 'delivery'], ['/business/deliveries', 'delivery'],
  ['/purchases', 'orders'], ['/procurement', 'orders'], ['/proforma', 'negotiation'], ['/business/orders', 'orders'], ['/business/stock', 'orders'], ['/supplier/offers', 'orders'], ['/business/offers', 'orders'],
  ['/negotiations', 'negotiation'], ['/supplier/requests', 'negotiation'],
  ['/suppliers', 'suppliers'], ['/supplier', 'suppliers'], ['/business/team', 'suppliers'], ['/business/customers', 'suppliers'],
  ['/business', 'business'], ['/overview', 'business'],
  ['/automations', 'automation'],
  ['/operations', 'operations'],
  ['/admin', 'admin'],
]

export function sectionOf(pathname: string): Section {
  let best: Section = 'default'
  let length = 0
  for (const [prefix, section] of PREFIXES) {
    if (prefix.length > length && (pathname === prefix || pathname.startsWith(`${prefix}/`))) {
      best = section
      length = prefix.length
    }
  }
  return best
}
