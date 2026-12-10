import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import { conversationStore } from '@/conversation/store'
import { profileStore } from '@/shell/profile'
import { me, mockApi, renderAt, signIn, type MockCall } from '@/test/utils'
import { hundredths } from '@/procurement/common'

/* The procurement screens against a mocked gateway. Every reply below is TEST DATA shaped like the server's answers. */

const line = { id: 'li-1', position: 1, designation: 'Ciment 50 kg', quantity_x100: 10000, unit: 'sac', specs: '' }

const proForma = (name: string, unit: number) => ({
  revision: 1, supplier_name: name, rccm: '', id_nat: '', nif: '', lines: [{ line_id: 'li-1', unit_minor: unit, supplied: true }],
  vat_bps: 0, delivery_days: 7, validity_days: 30, payment_terms: '', note: '', subtotal_minor: unit * 100, vat_minor: 0, total_minor: unit * 100,
  complete: true, submitted_at: '2026-12-11T08:00:00Z',
})

const response = (id: string, name: string, quote: unknown) => ({
  invitation_id: id, name, phone: '243810000102', invited_at: '2026-12-10T08:00:00Z', declined_at: '', decline_reason: '', answered: true,
  answered_at: '2026-12-11T08:00:00Z', quote,
})

const view = (over: Record<string, unknown> = {}) => ({
  id: 'r-1', organization_id: 'org-1', number: 'DP-2026-0001', title: 'Ciment du chantier', status: 'consulting', currency: 'USD',
  delivery_place: '', delivery_date: '', budget_minor: 0, conditions: '', min_quotes: 3, second_approval: true, deadline: '2099-01-01T10:00:00Z',
  created_at: '2026-12-10T08:00:00Z', opened_at: '', derogation: '', awarded_invitation: '', justification: '', awarded_at: '', approved_at: '',
  cancel_reason: '', lines: [line], level: 3, cheapest: '', created_by_name: 'Jean', opened_by_name: '', awarded_by_name: '', approved_by_name: '',
  awarded_by_me: false, responses: [response('inv-1', 'Dépôt B', null)], events: [], ...over,
})

function routes(extra: Record<string, (c: MockCall) => { status?: number; body?: unknown }>) {
  signIn()
  return mockApi({
    'GET /auth/users/me': () => ({ body: me }),
    'GET /missions': () => ({ body: { items: [], total: 0 } }),
    'GET /orders': () => ({ body: { items: [] } }),
    'GET /conversations': () => ({ body: { items: [] } }),
    'GET /sellers/me': () => ({ body: { organizations: [] } }),
    ...extra,
  })
}

beforeEach(() => {
  profileStore.setOwner('__reset__')
  profileStore.setOwner('')
  conversationStore.setOwner('__reset__')
  conversationStore.setOwner('')
})

describe('company procurement', () => {
  it('reads amounts typed with a comma or spaces, and nothing else', () => {
    expect(hundredths('12,5')).toBe(1250)
    expect(hundredths('1 200.05')).toBe(120005)
    expect(hundredths('12,555')).toBeNaN()
    expect(hundredths('-3')).toBeNaN()
    expect(hundredths('')).toBeNaN()
  })

  it('shows who answered but no amount and no opening before the deadline', async () => {
    const waiting = { ...response('inv-3', 'Dépôt D', null), answered: false, answered_at: '' }
    routes({ 'GET /procurement/requests/r-1': () => ({ body: view({ responses: [response('inv-1', 'Dépôt B', null), waiting] }) }) })
    renderAt('/procurement/r-1')
    expect(await screen.findByRole('button', { name: 'Ouvrir les offres' })).toBeDisabled()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Procès-verbal (PDF)' })).not.toBeInTheDocument()
    const send = screen.getByRole('link', { name: 'Envoyer par WhatsApp' }).getAttribute('href')!
    expect(send).toContain('https://wa.me/243810000102?text=')
    // Only the supplier who has not answered yet is offered the message.
    expect(decodeURIComponent(send)).toContain('/proforma/inv-3')
  })

  it('asks for a reason when the quote chosen is not the cheapest, and sends the declaration', async () => {
    const opened = view({
      status: 'opened', opened_at: '2026-12-14T10:00:00Z', cheapest: 'inv-1',
      responses: [response('inv-1', 'Dépôt B', proForma('Dépôt B', 1000)), response('inv-2', 'Dépôt C', proForma('Dépôt C', 1200))],
    })
    const calls = routes({
      'GET /procurement/requests/r-1': () => ({ body: opened }),
      'POST /procurement/requests/r-1/award': () => ({ body: { ok: true } }),
    })
    renderAt('/procurement/r-1')
    await userEvent.selectOptions(await screen.findByLabelText('Offre retenue'), 'inv-2')
    const why = screen.getByLabelText('Justification (obligatoire)')
    await userEvent.type(why, 'Livraison immédiate disponible')
    await userEvent.click(screen.getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: 'Attribuer' }))
    await waitFor(() => expect(calls.calls.find((c) => c.path === '/procurement/requests/r-1/award')?.body)
      .toEqual({ invitation_id: 'inv-2', justification: 'Livraison immédiate disponible', no_conflict: true }))
  })

  it('does not let the person who chose approve', async () => {
    routes({ 'GET /procurement/requests/r-1': () => ({ body: view({ status: 'awaiting_approval', awarded_by_me: true, awarded_invitation: 'inv-1', opened_at: '2026-12-14T10:00:00Z' }) }) })
    renderAt('/procurement/r-1')
    expect(await screen.findByRole('button', { name: 'Approuver' })).toBeDisabled()
  })

  it('lets a supplier price the lines and sends amounts in minor units', async () => {
    const calls = routes({
      'GET /procurement/invitations/inv-1': () => ({
        body: { invitation_id: 'inv-1', name: 'Dépôt B', buyer: 'Chantiers SARL', number: 'DP-2026-0001', title: 'Ciment du chantier', currency: 'USD',
          delivery_place: '', delivery_date: '', conditions: '', deadline: '2099-01-01T10:00:00Z', open: true, declined: false, result: '', lines: [line], quote: null },
      }),
      'POST /procurement/invitations/inv-1/quote': () => ({ status: 201, body: {} }),
    })
    renderAt('/proforma/inv-1')
    await userEvent.type(await screen.findByLabelText('Prix unitaire de Ciment 50 kg'), '12,50')
    await userEvent.click(screen.getByRole('button', { name: 'Envoyer mon offre' }))
    await waitFor(() => expect(calls.calls.find((c) => c.method === 'POST' && c.path === '/procurement/invitations/inv-1/quote')?.body)
      .toMatchObject({ supplier_name: 'Dépôt B', vat_bps: 0, lines: [{ line_id: 'li-1', supplied: true, unit_minor: 1250 }] }))
  })

  it('says plainly that a request is for another number', async () => {
    routes({ 'GET /procurement/invitations/inv-9': () => ({ status: 404, body: { error: { code: 'NOT_FOUND', message: 'Not found' } } }) })
    renderAt('/proforma/inv-9')
    expect(await screen.findByText('Cette demande n’est pas adressée à ce numéro')).toBeInTheDocument()
  })
})
