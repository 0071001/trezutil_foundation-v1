import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { conversationStore } from '@/conversation/store'
import { safeReturnTo } from '@/lib/session'
import { me, mockApi, renderAt, signIn, type MockCall } from '@/test/utils'

/*
 * Signing in from a conversation, in the app, against a played server: Google's script is a stub that hands back a
 * made-up token, and the API answers are the shapes the Go handlers return. Nothing here reaches Google or WhatsApp.
 */

let draws = 0
let clickGoogle: (() => void) | null = null

function stubGoogle() {
  draws = 0
  window.google = { accounts: { id: {
    initialize: (config: Record<string, unknown>) => {
      const nonce = config.nonce as string
      clickGoogle = () => (config.callback as (r: { credential: string }) => void)({ credential: `token-for-${nonce}` })
    },
    renderButton: (parent: HTMLElement) => {
      draws += 1
      const b = document.createElement('button')
      b.type = 'button'
      b.textContent = 'Continuer avec Google'
      b.onclick = () => clickGoogle?.()
      parent.appendChild(b)
    },
    disableAutoSelect: () => {},
  } } }
}

afterEach(async () => {
  delete window.google
  clickGoogle = null
  localStorage.clear()
  sessionStorage.clear()
  await act(async () => { conversationStore.setOwner('x'); conversationStore.setOwner('') })
})

const NEED = 'Je cherche 20 panneaux solaires de 550 W à Kinshasa.'
const tokens = { access_token: 'acc', refresh_token: 'ref' }

const answer = (text: string, metadata: Record<string, unknown> = {}, confirmation?: Record<string, unknown>) => ({
  conversation_id: 'srv-1', is_confirmation: !!confirmation,
  response: { text, metadata, ...(confirmation ? { confirmation } : {}) },
})

/** The server of the journeys: a visitor is asked to sign in; the claim puts the order up for approval. */
function server(extra: Parameters<typeof mockApi>[0] = {}) {
  let nonce = 0
  let sender = ''
  const api = mockApi({
    'GET /auth/providers': () => ({ body: { google: { enabled: true, client_id: 'cid.apps.googleusercontent.com' } } }),
    'POST /auth/google/nonce': () => ({ body: { nonce: `nonce-${++nonce}` } }),
    'POST /auth/google': () => ({ body: { user: me, tokens } }),
    'POST /auth/request-otp': () => ({ body: { request_id: 'req-1', expires_at: new Date(Date.now() + 300_000).toISOString(), phone: '+243810000001' } }),
    'POST /auth/otp-status': () => ({ body: { status: 'accepted' } }),
    'POST /auth/verify-otp': () => ({ body: { user: me, tokens } }),
    'GET /auth/users/me': () => ({ body: me }),
    'POST /conversations/message': (call: MockCall) => {
      sender = (call.body as { sender_external_id: string }).sender_external_id
      return { body: answer('Pour continuer, il faut que vous soyez connecté.', { requires_authentication: true, action_type: 'CREATE_ORDER' }) }
    },
    'POST /conversations/claim': () => ({ body: {
      conversation_id: 'srv-1', status: 'claimed',
      reply: answer('Vous êtes connecté. Je reprends là où nous en étions.', { action_type: 'CREATE_ORDER' }, { summary: 'ACTION_REQUIRES_CONFIRMATION', details: { confirmation_token: 'confirm_1', action_type: 'CREATE_ORDER' } }),
    } }),
    'GET /conversations?channel=web&limit=80': () => ({ body: { items: [] } }),
    'GET /conversations': () => ({ body: { items: [{ id: 'srv-1', external_id: sender, title: NEED, message_count: 2, created_at: 1, last_activity_at: 2 }] } }),
    'GET /missions': () => ({ body: { items: [], total: 0 } }),
    'GET /orders': () => ({ body: { items: [] } }),
    ...extra,
  })
  return { ...api, sender: () => sender }
}

/** A visitor writes their need and follows the sign-in offered under the answer. */
async function askThenSignIn() {
  const user = userEvent.setup()
  renderAt('/')
  const box = await screen.findByRole('textbox')
  await user.type(box, `${NEED}{Enter}`)
  await user.click(await screen.findByRole('link', { name: 'Se connecter pour continuer' }))
  await screen.findByRole('heading', { name: 'Connecte-toi à Trezutil' })
  return user
}

const stored = (owner: string) => JSON.parse(localStorage.getItem(`trezutil_conversations:${owner}`) ?? '[]') as { id: string; sender: string; serverId: string; turns: { text: string }[]; claim?: string }[]

async function expectTheSameConversation(calls: MockCall[], sender: string) {
  expect(await screen.findByText('Vous êtes connecté. Je reprends là où nous en étions.')).toBeInTheDocument()
  expect(screen.getAllByText(NEED).length).toBeGreaterThan(0)
  // Put back for approval, never approved by signing in.
  expect(screen.getByRole('button', { name: 'Approuver' })).toBeInTheDocument()
  expect(calls.filter((c) => c.path.endsWith('/confirm'))).toHaveLength(0)
  const claim = calls.filter((c) => c.path === '/conversations/claim')
  expect(claim).toHaveLength(1)
  expect(claim[0]!.body).toMatchObject({ sender_external_id: sender, conversation_id: 'srv-1' })
  expect(claim[0]!.headers.Authorization).toBe('Bearer acc')
  // Nothing was sent twice, and the conversation exists once, in the account.
  expect(calls.filter((c) => c.path === '/conversations/message')).toHaveLength(1)
  await waitFor(() => expect(stored('u1')).toHaveLength(1))
  expect(stored('u1')[0]!.serverId).toBe('srv-1')
  expect(stored('u1')[0]!.claim).toBeUndefined()
  expect(stored('guest')).toHaveLength(0)
}

describe('a conversation survives signing in', () => {
  it('with Google (scenarios A and C, Google simulated)', async () => {
    stubGoogle()
    const api = server()
    const user = await askThenSignIn()
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    await expectTheSameConversation(api.calls, api.sender())
    // The answer that stopped for sign-in shows no step as done.
    expect(screen.getAllByText('Commande préparée')).toHaveLength(1)
    const post = api.calls.find((c) => c.method === 'POST' && c.path === '/auth/google')!
    expect(post.body).toEqual({ credential: 'token-for-nonce-1', nonce: 'nonce-1' })
    // The person can go on in the same server conversation.
    await user.type(screen.getByRole('textbox'), 'Et la livraison ?{Enter}')
    await waitFor(() => expect(api.calls.filter((c) => c.path === '/conversations/message')).toHaveLength(2))
    const last = api.calls.filter((c) => c.path === '/conversations/message')[1]!
    expect((last.body as { sender_external_id: string }).sender_external_id).toBe(api.sender())
    expect(last.headers.Authorization).toBe('Bearer acc')
  })

  it('with a phone code (scenarios B and D)', async () => {
    const api = server({ 'GET /auth/providers': () => ({ body: { google: { enabled: false } } }) })
    const user = await askThenSignIn()
    await user.type(screen.getByLabelText('Numéro de téléphone'), '081 000 0001')
    await user.click(screen.getByRole('button', { name: /Recevoir le code/ }))
    expect(await screen.findByText(/Code demandé pour le \+243810000001/)).toBeInTheDocument()
    // The number goes as typed; the server reads it.
    expect(api.calls.find((c) => c.path === '/auth/request-otp')!.body).toEqual({ phone: '081 000 0001', website: '', challenge_token: '' })
    await user.type(screen.getByLabelText('Code de connexion'), '123456')
    await user.click(screen.getByRole('button', { name: /Se connecter/ }))
    await expectTheSameConversation(api.calls, api.sender())
  })

  it('survives refused attempts, then a retry (scenario E)', async () => {
    stubGoogle()
    let google = 0
    let send = 0
    let verify = 0
    const api = server({
      'POST /auth/google': () => (++google === 1 ? { status: 401, body: { error: { code: 'GOOGLE_TOKEN_INVALID', message: 'x' } } } : { body: { user: me, tokens } }),
      'POST /auth/request-otp': () => (++send === 1 ? { status: 503, body: { error: { code: 'OTP_DELIVERY_FAILED', message: 'x' } } } : { body: { request_id: 'req-1', expires_at: new Date(Date.now() + 300_000).toISOString(), phone: '+243810000001' } }),
      'POST /auth/verify-otp': () => (++verify === 1 ? { status: 401, body: { error: { code: 'INVALID_CREDENTIALS', message: 'x' } } } : { body: { user: me, tokens } }),
    })
    const user = await askThenSignIn()

    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    expect(await screen.findByText(/La connexion avec Google n’a pas abouti/)).toBeInTheDocument()
    expect(localStorage.getItem('trezutil_access_token')).toBeNull()
    await waitFor(() => expect(draws).toBe(2)) // a new button, with a new nonce

    await user.type(screen.getByLabelText('Numéro de téléphone'), '0810000001')
    await user.click(screen.getByRole('button', { name: /Recevoir le code/ }))
    expect(await screen.findByText(/n’a pas pu être envoyé sur WhatsApp/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Recevoir le code/ }))
    await user.type(await screen.findByLabelText('Code de connexion'), '000000')
    await user.click(screen.getByRole('button', { name: /Se connecter/ }))
    // A wrong code says so, not "your session expired".
    expect(await screen.findByText(/Code incorrect ou expiré/)).toBeInTheDocument()
    expect(localStorage.getItem('trezutil_access_token')).toBeNull()
    expect(stored('guest')).toHaveLength(1)

    await user.click(screen.getByRole('button', { name: /Se connecter/ }))
    await expectTheSameConversation(api.calls, api.sender())
  })

  it('keeps the button it drew while the person types: redrawing would lose a sign-in under way', async () => {
    stubGoogle()
    const api = server()
    const user = userEvent.setup()
    renderAt('/login')
    await screen.findByRole('button', { name: 'Continuer avec Google' })
    await user.type(screen.getByLabelText('Numéro de téléphone'), '0810000001')
    expect(draws).toBe(1)
    expect(api.calls.filter((c) => c.path === '/auth/google/nonce')).toHaveLength(1)
  })

  it('does not show an account a conversation the server says is someone else’s', async () => {
    stubGoogle()
    server({ 'POST /conversations/claim': () => ({ status: 403, body: { error: { code: 'FORBIDDEN', message: 'x' } } }), 'GET /conversations': () => ({ body: { items: [] } }) })
    const user = await askThenSignIn()
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    expect(await screen.findByText('Cette conversation n’est pas sur cet appareil')).toBeInTheDocument()
    await waitFor(() => expect(stored('u1')).toHaveLength(0))
  })

  it('tries the attachment again when the server could not be asked', async () => {
    stubGoogle()
    let attempts = 0
    const api = server({ 'POST /conversations/claim': () => (++attempts === 1 ? { status: 503, body: {} } : { body: { conversation_id: 'srv-1', status: 'claimed' } }), 'GET /conversations': () => ({ body: { items: [] } }) })
    const user = await askThenSignIn()
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    await waitFor(() => expect(stored('u1')[0]?.claim).toBe('pending'))
    expect(screen.getAllByText(NEED).length).toBeGreaterThan(0)
    await act(async () => { await conversationStore.claimPending() })
    expect(stored('u1')[0]!.claim).toBeUndefined()
    expect(api.calls.filter((c) => c.path === '/conversations/claim')).toHaveLength(2)
  })

  it('does not hand an earlier visitor’s conversations to whoever signs in', async () => {
    stubGoogle()
    localStorage.setItem('trezutil_conversations:guest', JSON.stringify([{ id: 'old', sender: 'web-00000000-0000-4000-8000-000000000000', serverId: 's-old', title: 'Ancienne', turns: [{ id: 't', role: 'user', text: 'Ancienne demande', at: 1 }], createdAt: 1, updatedAt: 1 }]))
    const api = server()
    const user = userEvent.setup()
    renderAt('/login')
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    await waitFor(() => expect(api.calls.some((c) => c.path.startsWith('/conversations?'))).toBe(true))
    expect(api.calls.filter((c) => c.path === '/conversations/claim')).toHaveLength(0)
    expect(stored('guest')).toHaveLength(1)
  })

  it('but attaches the one the person signs in from, however old', async () => {
    stubGoogle()
    localStorage.setItem('trezutil_conversations:guest', JSON.stringify([{ id: 'old', sender: 'web-00000000-0000-4000-8000-000000000000', serverId: 'srv-1', title: NEED, turns: [{ id: 't', role: 'user', text: NEED, at: 1 }], createdAt: 1, updatedAt: 1 }]))
    const api = server({ 'GET /conversations': () => ({ body: { items: [] } }) })
    const user = userEvent.setup()
    renderAt('/login?returnTo=%2Fc%2Fold')
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    expect(await screen.findByText('Vous êtes connecté. Je reprends là où nous en étions.')).toBeInTheDocument()
    expect(api.calls.find((c) => c.path === '/conversations/claim')!.body).toMatchObject({ sender_external_id: 'web-00000000-0000-4000-8000-000000000000' })
  })

  it('a page loaded again while reading the code on WhatsApp still takes it', async () => {
    const api = server({ 'GET /auth/providers': () => ({ body: { google: { enabled: false } } }) })
    sessionStorage.setItem('trezutil_signin_code', JSON.stringify({ requestId: 'req-9', phone: '+243810000001', expiresAt: new Date(Date.now() + 200_000).toISOString() }))
    const user = userEvent.setup()
    renderAt('/login')
    await user.type(await screen.findByLabelText('Code de connexion'), '123456')
    await user.click(screen.getByRole('button', { name: /Se connecter/ }))
    await waitFor(() => expect(localStorage.getItem('trezutil_access_token')).toBe('acc'))
    expect(api.calls.find((c) => c.path === '/auth/verify-otp')!.body).toEqual({ request_id: 'req-9', code: '123456' })
    expect(api.calls.filter((c) => c.path === '/auth/request-otp')).toHaveLength(0)
    expect(sessionStorage.getItem('trezutil_signin_code')).toBeNull()
  })

  it('says when WhatsApp reports that the code could not be delivered', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    server({ 'GET /auth/providers': () => ({ body: { google: { enabled: false } } }), 'POST /auth/otp-status': () => ({ body: { status: 'failed', error_code: '131026' } }) })
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    renderAt('/login')
    await user.type(await screen.findByLabelText('Numéro de téléphone'), '0810000001')
    await user.click(screen.getByRole('button', { name: /Recevoir le code/ }))
    await screen.findByLabelText('Code de connexion')
    expect(screen.queryByText(/n’a pas pu remettre le code/)).not.toBeInTheDocument()
    await act(async () => { await vi.advanceTimersByTimeAsync(3_500) })
    expect(await screen.findByText(/n’a pas pu remettre le code/)).toBeInTheDocument()
  })
})

describe('the session', () => {
  it('renews an expired access token when the page is opened, instead of showing its person signed out', async () => {
    signIn('expired', 'refresh-ok')
    const api = server({
      'GET /auth/users/me': (c) => (c.headers.Authorization === 'Bearer acc' ? { body: me } : { status: 401, body: { error: { code: 'INVALID_TOKEN', message: 'x' } } }),
      'POST /auth/refresh': () => ({ body: { user: me, tokens } }),
      'GET /conversations': () => ({ body: { items: [] } }),
    })
    renderAt('/')
    expect(await screen.findByRole('link', { name: 'Mon profil' })).toBeInTheDocument()
    expect(api.calls.filter((c) => c.path === '/auth/refresh')).toHaveLength(1)
    expect(localStorage.getItem('trezutil_access_token')).toBe('acc')
  })

  it('keeps the session when it cannot be renewed for lack of a server', async () => {
    signIn('expired', 'refresh-ok')
    server({
      'GET /auth/users/me': () => ({ status: 401, body: { error: { code: 'INVALID_TOKEN', message: 'x' } } }),
      'POST /auth/refresh': () => ({ status: 503, body: {} }),
    })
    renderAt('/')
    await screen.findByRole('textbox')
    await act(async () => { await new Promise((r) => setTimeout(r, 50)) })
    expect(localStorage.getItem('trezutil_refresh_token')).toBe('refresh-ok')
  })
})

describe('after sign-in, only this site', () => {
  it('refuses every way of naming another one', () => {
    for (const evil of ['https://evil.example', '//evil.example', '/\\evil.example', '/\t//evil.example', '/\t/evil.example', '/\n/evil.example', '/ \\evil.example', 'javascript:alert(1)', '/..//evil.example', '/%2e%2e//evil.example', '/login', '/register', '/c/../login', '', 'c/1']) {
      expect(safeReturnTo(evil), JSON.stringify(evil)).toBe('/')
    }
    for (const fine of ['/', '/c/abc', '/purchases?tab=bookings', '/negotiations/12', '/voice?c=abc', '/settings/security']) {
      expect(safeReturnTo(fine)).toBe(fine)
    }
  })

  it('goes back to the page asked for, and never out of the site', async () => {
    stubGoogle()
    server({ 'GET /conversations': () => ({ body: { items: [] } }) })
    const user = userEvent.setup()
    renderAt('/login?returnTo=%2F%09%2Fevil.example')
    await user.click(await screen.findByRole('button', { name: 'Continuer avec Google' }))
    expect(await screen.findByRole('textbox')).toBeInTheDocument() // the main conversation screen
  })

  it('offers the way back from a thread opened signed out', async () => {
    server()
    renderAt('/c/mine')
    await screen.findByText('Cette conversation n’est pas sur cet appareil')
    const links = screen.getAllByRole('link', { name: 'Se connecter' })
    expect(links.some((l) => l.getAttribute('href') === '/login?returnTo=%2Fc%2Fmine')).toBe(true)
  })
})
