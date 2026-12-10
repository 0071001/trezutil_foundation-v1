import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Dish } from '@/api/food'
import { addLine, missingChoices } from '@/food/cart'
import { RestaurantPage } from '@/food/RestaurantPage'
import { SessionProvider } from '@/lib/session'
import { mockApi } from '@/test/utils'

const dish: Dish = { listing_id: 'd1', section_id: '', title: 'Poulet braisé', description: '', image_url: '', price_minor: 800, currency: 'USD', sold_out: false, allergens: [],
  option_groups: [{ id: 'g1', name: 'Accompagnement', min: 1, max: 1, options: [{ id: 'o1', name: 'Frites', price_delta_minor: 0, available: true }, { id: 'o2', name: 'Plantain', price_delta_minor: 100, available: true }] }] }

beforeEach(() => window.localStorage.clear())

describe('the food cart', () => {
  it('asks for required choices and adds up identical lines', () => {
    expect(missingChoices(dish, {})).toEqual(['Accompagnement'])
    let lines = addLine([], dish, { g1: ['o2'] }, '')
    lines = addLine(lines, dish, { g1: ['o2'] }, '')
    lines = addLine(lines, dish, { g1: ['o1'] }, '')
    expect(lines.map((l) => [l.quantity, l.labels.join()])).toEqual([[2, 'Plantain'], [1, 'Frites']])
  })

  it('sends only ids and quantities, and shows the price computed by the server', async () => {
    const { calls } = mockApi({
      'GET /food/restaurants/s1': () => ({ body: { restaurant: { store_id: 's1', name: 'Chez Mama', address: '', cuisines: [], prep_minutes: 20, currency: 'USD', open: true, state: '', pickup_allowed: true }, hours: [], sections: [], dishes: [dish] } }),
      'POST /food/quote': () => ({ body: { lines: [], subtotal_minor: 900, fee_minor: 0, total_minor: 900, currency: 'USD', prep_minutes: 20, zones: [{ id: 'z1', name: 'Gombe', fee_minor: 300 }] } }),
    })
    render(<SessionProvider><MemoryRouter initialEntries={['/food/s1']}><Routes><Route path="/food/:storeId" element={<RestaurantPage />} /></Routes></MemoryRouter></SessionProvider>)
    await userEvent.click(await screen.findByRole('button', { name: 'Ajouter' }))
    await userEvent.click(screen.getByRole('button', { name: 'Mettre au panier' }))
    expect(screen.getByRole('alert').textContent).toContain('Accompagnement')
    await userEvent.click(screen.getByRole('radio', { name: /Plantain/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Mettre au panier' }))
    await waitFor(() => expect(calls.some((c) => c.path === '/food/quote')).toBe(true))
    const quote = calls.filter((c) => c.path === '/food/quote').at(-1)!
    expect(quote.body).toMatchObject({ store_id: 's1', lines: [{ listing_id: 'd1', quantity: 1, choices: [{ group_id: 'g1', option_ids: ['o2'] }], note: '' }] })
    expect(JSON.stringify(quote.body)).not.toContain('price')
    // Not signed in: the button says so rather than failing at the last step.
    expect(await screen.findByRole('button', { name: 'Se connecter pour commander' })).toBeTruthy()
  })
})
