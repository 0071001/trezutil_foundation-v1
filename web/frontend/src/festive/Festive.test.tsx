import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '@/lib/i18n'
import { FestiveLayer } from '@/festive/Festive'

const mount = () => render(<I18nProvider><FestiveLayer /></I18nProvider>)

describe('festive layer', () => {
  beforeEach(() => { localStorage.clear() })
  afterEach(() => { vi.useRealTimers(); delete document.documentElement.dataset.festive })

  it('greets at Christmas, marks the page, and stops the snow on request', async () => {
    vi.useFakeTimers({ toFake: ['Date'] }); vi.setSystemTime(new Date('2026-12-24T11:00:00Z'))
    mount()
    expect(screen.getByRole('status')).toHaveTextContent('Joyeux Noël')
    expect(document.documentElement.dataset.festive).toBe('christmas')
    expect(document.querySelectorAll('.festive-snow i').length).toBeGreaterThan(0)
    vi.useRealTimers()
    await userEvent.click(screen.getByRole('button', { name: /arrêter la neige/i }))
    expect(screen.queryByRole('status')).toBeNull()
    expect(document.querySelectorAll('.festive-snow i').length).toBe(0)
    expect(localStorage.getItem('trezutil.festive.off')).toBe('christmas-2026')
  })

  it('wishes the new year after Christmas', () => {
    vi.useFakeTimers({ toFake: ['Date'] }); vi.setSystemTime(new Date('2026-12-31T11:00:00Z'))
    mount()
    expect(screen.getByRole('status')).toHaveTextContent('Bonne année 2027')
    expect(document.documentElement.dataset.festive).toBe('newyear')
  })

  it('shows nothing outside the season', () => {
    vi.useFakeTimers({ toFake: ['Date'] }); vi.setSystemTime(new Date('2027-01-06T11:00:00Z'))
    const { container } = mount()
    expect(container).toBeEmptyDOMElement()
    expect(document.documentElement.dataset.festive).toBeUndefined()
  })
})
