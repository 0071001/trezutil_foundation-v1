import { screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { me, mockApi, renderAt, signIn } from '@/test/utils'

const staff = { ...me, id: 'admin-1', display_name: 'Gilio Kapapa', email: 'g@trezutil.com', roles: ['admin'] }
function staffRoutes(extra: Record<string, Parameters<typeof mockApi>[0][string]>) {
  signIn()
  return mockApi({
    'GET /auth/users/me': () => ({ body: staff }),
    'GET /admin/overview': () => ({ body: { generated_at: '2026-12-24T10:00:00Z', users: { total: 1, active: 1, suspended: 0, new_last_7_days: 0, by_role: {} }, organizations: 0, listings_by_status: {}, orders: { total: 0, last_7_days: 0 }, reservations: 0, conversations: { last_7_days: 0 } } }),
    'GET /exchange-rate': () => ({ body: { base: 'USD', quote: 'CDF', rate: null } }),
    ...extra,
  })
}

const totals = (v: number) => ({ visitors: v, views: v * 3, sessions: v, bounce_rate: 0.5, views_per_session: 3, events: v, signed_in_visitors: 1 })
const row = (label: string, count: number, extra = 0, group = '') => ({ label, count, extra, group })

const body = {
  timezone: 'Africa/Kinshasa', days: 7, from: '2026-12-18', to: '2026-12-24',
  current: totals(10), previous: totals(5),
  series: [{ date: '2026-12-23', visitors: 4, views: 12 }, { date: '2026-12-24', visitors: 6, views: 18 }],
  by_hour: Array.from({ length: 24 }, (_, h) => (h === 10 ? 9 : 0)),
  funnel: [{ name: 'visit', count: 10 }, { name: 'search', count: 4 }, { name: 'offer_view', count: 3 }, { name: 'cart_or_negotiate', count: 2 }, { name: 'checkout', count: 1 }],
  top_pages: [row('/', 20, 8)], entry_pages: [row('/', 8)], channels: [row('search', 5), row('direct', 3)], sources: [row('google', 5, 0, 'search')],
  campaigns: [row('noel', 2, 0, 'facebook')], countries: [row('CD', 7), row('', 3)], devices: [row('mobile', 8), row('desktop', 2)],
  browsers: [row('Chrome', 9)], systems: [row('Android', 7)], languages: [row('fr', 10)], verticals: [row('products', 6)], categories: [row('Riz', 3)],
  terms: [row('ciment', 4)], events: [row('search', 4), row('offer_view', 3)],
}

describe('Control Center traffic', () => {
  it('shows the audience, where it comes from and what interests it', async () => {
    const { calls } = staffRoutes({ 'GET /admin/traffic': () => ({ body }) })
    renderAt('/admin/traffic')
    expect(await screen.findByRole('heading', { name: 'Trafic' })).toBeInTheDocument()
    expect(await screen.findByText('Moteurs de recherche')).toBeInTheDocument()
    expect(screen.getByText('Accès direct')).toBeInTheDocument()
    expect(screen.getByText('ciment')).toBeInTheDocument()
    expect(screen.getByText('Produits')).toBeInTheDocument()
    expect(screen.getByText('Ont lancé une commande')).toBeInTheDocument()
    expect(screen.getAllByText('+100 %').length).toBeGreaterThan(0)
    await waitFor(() => expect(calls.some((c) => c.path.startsWith('/admin/traffic') && c.path.includes('days=30'))).toBe(true))
  })

  it('says so when nobody visited', async () => {
    const empty = { ...body, current: totals(0), previous: totals(0), series: [], by_hour: Array(24).fill(0), funnel: body.funnel.map((s) => ({ ...s, count: 0 })), top_pages: [], channels: [], sources: [], devices: [], events: [], verticals: [], terms: [] }
    staffRoutes({ 'GET /admin/traffic': () => ({ body: empty }) })
    renderAt('/admin/traffic')
    expect(await screen.findAllByText('Aucune visite sur la période.')).not.toHaveLength(0)
  })
})
