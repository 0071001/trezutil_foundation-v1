import { existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { sectionOf, type Section } from '@/lib/section'

describe('the picture of a page header', () => {
  it('follows the address, the most precise part first', () => {
    const cases: [string, Section][] = [
      ['/food', 'food'], ['/food/s1', 'food'], ['/business/restaurant', 'food'], ['/business/deliveries', 'delivery'], ['/courier', 'delivery'],
      ['/business', 'business'], ['/business/finance', 'business'], ['/purchases/o1', 'orders'], ['/supplier/requests/p1', 'negotiation'],
      ['/suppliers', 'suppliers'], ['/supplier', 'suppliers'], ['/automations', 'automation'], ['/admin/delivery', 'admin'],
      ['/settings', 'default'], ['/', 'default'], ['/foodstuff', 'default'],
    ]
    for (const [path, section] of cases) expect(sectionOf(path), path).toBe(section)
  })

  it('exists as a file for every section', () => {
    for (const s of ['default', 'food', 'delivery', 'orders', 'business', 'negotiation', 'suppliers', 'automation', 'operations', 'admin']) {
      expect(existsSync(resolve(__dirname, `../../public/headers/${s}.svg`)), s).toBe(true)
    }
  })
})
