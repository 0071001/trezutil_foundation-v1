import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const get = vi.fn()
const post = vi.fn()
vi.mock('@/api/client', async (orig) => ({ ...(await orig<typeof import('@/api/client')>()), http: { get: (...a: unknown[]) => get(...a), post: (...a: unknown[]) => post(...a) } }))

// A map needs a real browser: here it only has to exist.
const marker = { addTo: vi.fn().mockReturnThis(), setLatLng: vi.fn(), remove: vi.fn() }
const fakeMap = { setView: vi.fn().mockReturnThis(), fitBounds: vi.fn(), remove: vi.fn() }
vi.mock('leaflet', () => ({ default: {
  map: vi.fn(() => fakeMap), tileLayer: vi.fn(() => ({ addTo: vi.fn() })), marker: vi.fn(() => marker), divIcon: vi.fn(() => ({})),
} }))
vi.mock('leaflet/dist/leaflet.css', () => ({}))

import { TrackPage } from '@/delivery/TrackPage'
import { ApiError } from '@/api/client'

function open() {
  return render(<MemoryRouter initialEntries={['/suivi/d1.b.abc']}><Routes><Route path="/suivi/:token" element={<TrackPage />} /></Routes></MemoryRouter>)
}

describe('TrackPage', () => {
  beforeEach(() => { get.mockReset(); post.mockReset(); marker.addTo.mockClear(); marker.setLatLng.mockClear() })

  it('shows the status, the courier to call, and the courier on the map', async () => {
    get.mockResolvedValue({ status: 'IN_TRANSIT', label: 'En route', you: 'buyer', other: { lat: -4.3, lng: 15.3, accuracy_m: 10, at: 1 }, mine: null, stale: false, address: '', other_name: 'Joël', other_phone: '+243810000002' })
    open()
    expect(await screen.findByText('En route')).toBeTruthy()
    expect(screen.getByText('Joël')).toBeTruthy()
    expect(screen.getByRole('link', { name: /Appeler/ }).getAttribute('href')).toBe('tel:+243810000002')
    await waitFor(() => expect(marker.addTo).toHaveBeenCalled())
    expect(get).toHaveBeenCalledWith('/delivery/track/d1.b.abc')
  })

  it('tells the courier where to go, and waits for the buyer to share', async () => {
    get.mockResolvedValue({ status: 'IN_TRANSIT', label: 'En route', you: 'courier', other: null, mine: null, stale: false, address: 'Av. 12, près de la pharmacie', other_name: 'Awa', other_phone: '+243810000001' })
    open()
    expect(await screen.findByText(/Av\. 12/)).toBeTruthy()
    expect(screen.getByText(/pas encore partagé sa position/)).toBeTruthy()
  })

  it('says the link is over when the delivery is', async () => {
    get.mockRejectedValue(new ApiError('nope', 404, 'DELIVERY_NOT_FOUND'))
    open()
    expect(await screen.findByText('Ce lien n’est plus valable')).toBeTruthy()
  })
})
