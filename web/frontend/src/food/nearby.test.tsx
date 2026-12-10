import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { NearbyPage } from '@/food/NearbyPage'
import { mockApi } from '@/test/utils'

const card = (over: Record<string, unknown>) => ({ store_id: 's1', name: 'Chez Mama', description: '', address: '', cuisines: ['congolaise'], prep_minutes: 20,
  min_order_minor: 0, currency: 'USD', pickup_allowed: true, rating: 0, rating_count: 0, open: true, state: '', distance_km: 0.6, ...over })

function geolocation(success: boolean) {
  Object.defineProperty(navigator, 'geolocation', { configurable: true, value: { getCurrentPosition: (ok: (p: unknown) => void, fail: (e: { code: number }) => void) =>
    (success ? ok({ coords: { latitude: -4.31, longitude: 15.3 } }) : fail({ code: 1 })) } })
}

afterEach(() => { vi.restoreAllMocks() })

describe('restaurants near me', () => {
  it('asks for the position only on request, then lists restaurants with distance and state', async () => {
    geolocation(true)
    const { calls } = mockApi({ 'GET /food/nearby': () => ({ body: { restaurants: [card({}), card({ store_id: 's2', name: 'Grill Lemba', open: false, state: 'paused', distance_km: 8.9 })] } }) })
    render(<MemoryRouter><NearbyPage /></MemoryRouter>)
    expect(calls).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', { name: 'Trouver près de moi' }))
    expect(await screen.findByText('Chez Mama')).toBeTruthy()
    expect(screen.getByText('Grill Lemba')).toBeTruthy()
    expect(screen.getByText('En pause')).toBeTruthy()
    expect(screen.getByRole('link', { name: /Chez Mama/ }).getAttribute('href')).toBe('/food/s1')
    expect(calls[0].path).toContain('/food/nearby')
  })

  it('explains what to do when the position is refused, without calling the server', async () => {
    geolocation(false)
    const { calls } = mockApi({})
    render(<MemoryRouter><NearbyPage /></MemoryRouter>)
    await userEvent.click(screen.getByRole('button', { name: 'Trouver près de moi' }))
    expect((await screen.findByRole('alert')).textContent).toContain('Autorise la localisation')
    expect(calls).toHaveLength(0)
  })
})
