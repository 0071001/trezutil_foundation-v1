import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrderSummary } from '@/api/commerce'

const api = vi.hoisted(() => ({ options: vi.fn(), attach: vi.fn(), forOrder: vi.fn() }))
vi.mock('@/api/delivery', () => ({ deliveryApi: api }))
vi.mock('@/lib/session', () => ({ useSession: () => ({ user: { display_name: 'Awa', phone: '+243810000001' }, signedIn: true }) }))

import { DeliveryPanel } from '@/commerce/DeliveryPanel'

const order = (over: Partial<OrderSummary> = {}) => ({ id: 'o1', organization_id: 'org-1', status: 'pending_payment', currency: 'USD', items: [{ listing_id: 'l1', title: 'Ciment', quantity: 1, unit_minor: 4000 }], ...over }) as unknown as OrderSummary

describe('DeliveryPanel', () => {
  beforeEach(() => { api.options.mockReset(); api.attach.mockReset(); api.forOrder.mockReset() })

  it('offers pick-up or delivery on an unpaid order and adds the delivery with its fee', async () => {
    api.options.mockResolvedValue({ offers: true, zones: [{ id: 'z1', name: 'Gombe', fee_minor: 500, currency: 'USD', active: true, sort: 1, platform: true }] })
    api.attach.mockResolvedValue(undefined)
    const changed = vi.fn()
    render(<MemoryRouter><DeliveryPanel order={order()} onChanged={changed} /></MemoryRouter>)
    fireEvent.click(await screen.findByRole('radio', { name: /^Livraison/ }))
    fireEvent.change(screen.getByPlaceholderText(/Avenue du Commerce/), { target: { value: 'Avenue de la Paix 3, face à l’école' } })
    fireEvent.click(screen.getByRole('button', { name: /Ajouter la livraison/ }))
    await waitFor(() => expect(api.attach).toHaveBeenCalledWith('o1', expect.objectContaining({ zone_id: 'z1', receiver_name: 'Awa', receiver_phone: '+243810000001' })))
    expect(changed).toHaveBeenCalled()
  })

  it('shows nothing when the seller does not deliver', async () => {
    api.options.mockResolvedValue({ offers: false, zones: [] })
    const { container } = render(<MemoryRouter><DeliveryPanel order={order()} onChanged={() => undefined} /></MemoryRouter>)
    await waitFor(() => expect(api.options).toHaveBeenCalled())
    expect(container.textContent).toBe('')
  })

  it('follows a paid order: courier, code and the live map link', async () => {
    api.forOrder.mockResolvedValue({ id: 'd1', status: 'IN_TRANSIT', label: 'En route', zone: 'Gombe', address: 'Av. 12', carrier_name: 'Joël', carrier_phone: '+243810000002', handover_code: '4821', track_token: 'd1.b.x', events: [], failure_reason: '' })
    render(<MemoryRouter><DeliveryPanel order={order({ status: 'paid', items: [{ listing_id: 'delivery:z1', title: 'Livraison', quantity: 1, unit_minor: 500 }] } as never)} onChanged={() => undefined} /></MemoryRouter>)
    expect(await screen.findByText('4821')).toBeTruthy()
    expect(screen.getByText('Joël')).toBeTruthy()
    expect(screen.getByRole('link', { name: /Suivre en direct/ }).getAttribute('href')).toBe('/suivi/d1.b.x')
  })
})
