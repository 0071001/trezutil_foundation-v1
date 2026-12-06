import { describe, expect, it } from 'vitest'
import { isExternalLink } from '@/lib/nativeInit'

describe('isExternalLink', () => {
  const here = 'https://localhost'
  it('keeps the app’s own links inside the app', () => {
    expect(isExternalLink('/discover', here)).toBe(false)
    expect(isExternalLink('#top', here)).toBe(false)
    expect(isExternalLink('https://localhost/orders', here)).toBe(false)
  })
  it('sends links that leave Trezutil to the system', () => {
    expect(isExternalLink('https://wa.me/243803390613', here)).toBe(true)
    expect(isExternalLink('tel:+243803390613', here)).toBe(true)
    expect(isExternalLink('mailto:a@b.c', here)).toBe(true)
  })
})
