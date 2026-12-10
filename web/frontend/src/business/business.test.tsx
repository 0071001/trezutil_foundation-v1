import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { conversationStore } from '@/conversation/store'
import { profileStore } from '@/shell/profile'
import { me, mockApi, renderAt, signIn, type MockCall } from '@/test/utils'
import { businessMenu } from '@/business/nav'

/* The business space against a mocked gateway. Every reply below is TEST DATA shaped like the server's answers. */

const business = (role = 'owner') => ({
  organization_id: 'org-1', display_name: 'Gk business', status: 'active', verification_status: 'unverified', role,
  seller_profiles: [{ id: 'sp-1', display_name: 'Gk', status: 'active', verification_status: 'unverified', mine: true }],
  stores: [{ id: 'st-1', name: 'Gk', status: 'active' }],
})

const order = (id: string, status: string) => ({
  ID: id, OrganizationID: 'org-1', Status: status, Currency: 'USD', TotalAmount: { AmountMinor: 85000, Currency: 'USD' },
  Items: [{ ListingID: 'l1', Title: 'Télé Samsung', Quantity: 1, UnitPrice: { AmountMinor: 85000, Currency: 'USD' } }], CreatedAt: 1796000000,
})

function routes(organizations: unknown[], extra: Record<string, (c: MockCall) => { status?: number; body?: unknown }> = {}) {
  signIn()
  return mockApi({
    'GET /auth/users/me': () => ({ body: me }),
    'GET /missions': () => ({ body: { items: [], total: 0 } }),
    'GET /orders': () => ({ body: { items: [] } }),
    'GET /conversations': () => ({ body: { items: [] } }),
    'GET /sellers/me': () => ({ body: { organizations } }),
    'GET /sellers/analytics': () => ({ body: { current: { orders: 2, customers: 1, revenue: { USD: 85000 } }, previous: {} } }),
    'GET /orders/incoming': () => ({ body: { items: [order('ord-11111111', 'paid'), order('ord-22222222', 'pending_payment')] } }),
    'GET /listings/manage': () => ({ body: { items: [] } }),
    'GET /reservations/incoming': () => ({ body: { items: [] } }),
    'GET /supplier-requests': () => ({ body: { items: [] } }),
    ...extra,
  })
}

beforeEach(() => {
  profileStore.setOwner('__reset__')
  profileStore.setOwner('')
  conversationStore.setOwner('__reset__')
  conversationStore.setOwner('')
})

describe('business space', () => {
  it('shows the business menu, not the personal one, to someone who belongs to a business', async () => {
    routes([business()])
    renderAt('/')
    const menu = await screen.findByRole('navigation', { name: 'Espace entreprise' })
    for (const label of ['Tableau de bord', 'Commandes clients', 'Demandes de prix', 'Offres et prix', 'Stock', 'Clients', 'Finances', 'Équipe', 'Livraisons', 'Statistiques']) {
      expect(within(menu).getByRole('link', { name: label })).toBeInTheDocument()
    }
    expect(within(menu).getAllByRole('link')).toHaveLength(businessMenu({ sells: true, buys: false, role: 'owner' }).flatMap((g) => g.items).length)
    expect(screen.queryByRole('navigation', { name: 'Espace commercial' })).not.toBeInTheDocument()
  })

  it('keeps the personal menu for someone without a business', async () => {
    routes([])
    renderAt('/')
    expect(await screen.findByRole('navigation', { name: 'Espace commercial' })).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Espace entreprise' })).not.toBeInTheDocument()
  })

  it('changes menus when the person switches between themselves and their business', async () => {
    routes([business()])
    renderAt('/')
    await screen.findByRole('navigation', { name: 'Espace entreprise' })
    await userEvent.click(screen.getByRole('button', { name: /Compte : / }))
    await userEvent.click(screen.getByRole('menuitemradio', { name: /Profil personnel/ }))
    expect(await screen.findByRole('navigation', { name: 'Espace commercial' })).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Espace entreprise' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /Compte : / }))
    await userEvent.click(screen.getByRole('menuitemradio', { name: /Gk business/ }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Tableau de bord' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Espace entreprise' })).toBeInTheDocument()
  })

  it('lists the orders to handle and moves one to its next step', async () => {
    const { calls } = routes([business()], { 'POST /orders/ord-11111111/confirm': () => ({ body: {} }) })
    renderAt('/business/orders')
    await userEvent.click(await screen.findByRole('button', { name: 'Confirmer' }))
    await waitFor(() => expect(calls.some((c) => c.method === 'POST' && c.path === '/orders/ord-11111111/confirm')).toBe(true))
    // The unpaid order offers no step: it waits for its payment.
    await userEvent.click(screen.getByRole('tab', { name: /Non payées/ }))
    expect(screen.queryByRole('button', { name: 'Confirmer' })).not.toBeInTheDocument()
  })

  it('offers no change to a member who is not a manager', async () => {
    routes([business('staff')])
    renderAt('/business/orders')
    expect(await screen.findByText(/Télé Samsung/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Confirmer' })).not.toBeInTheDocument()
  })

  it('says plainly that a role gives no access', async () => {
    routes([business('staff')], { 'GET /sellers/finance': () => ({ status: 403, body: { error: { code: 'FORBIDDEN', message: 'Insufficient permissions' } } }) })
    renderAt('/business/finance')
    expect(await screen.findByRole('heading', { name: 'Ton rôle ne donne pas accès à ces données' })).toBeInTheDocument()
  })

  it('withdraws an offer only after a yes', async () => {
    const listing = { ID: 'l1', OrganizationID: 'org-1', Title: 'Télé Samsung', PriceAmount: 850, PriceCurrency: 'USD', Status: 'published', Metadata: {} }
    const { calls } = routes([business()], {
      'GET /listings/manage': () => ({ body: { items: [listing] } }),
      'GET /categories': () => ({ body: [] }),
    })
    const confirm = vi.fn(() => false)
    window.confirm = confirm
    renderAt('/business/offers')
    await userEvent.click(await screen.findByRole('button', { name: 'Retirer' }))
    expect(confirm).toHaveBeenCalled()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    // A published offer is edited only once paused.
    expect(screen.queryByRole('button', { name: 'Modifier' })).not.toBeInTheDocument()
  })

  it('invites a person to the team with a role', async () => {
    const { calls } = routes([business()], {
      'GET /sellers/team': () => ({ body: { can_manage: true, your_role: 'owner', members: [{ user_id: 'u1', display_name: 'Jean', role: 'owner', you: true }], invitations: [] } }),
      'POST /sellers/team/invitations': () => ({ status: 201, body: {} }),
    })
    renderAt('/business/team')
    await userEvent.type(await screen.findByLabelText('Numéro de téléphone'), '+243810000009')
    await userEvent.click(screen.getByRole('button', { name: 'Inviter' }))
    await waitFor(() => expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ phone: '+243810000009', role: 'staff' }))
  })

  it('invites someone without a business to register one', async () => {
    routes([])
    renderAt('/business')
    expect(await screen.findByRole('link', { name: 'Inscrire mon entreprise' })).toHaveAttribute('href', '/supplier')
  })
})
