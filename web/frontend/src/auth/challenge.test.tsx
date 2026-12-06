import { describe, expect, it, vi } from 'vitest'
import { authApi } from '@/api/auth'
import { toApiError } from '@/api/client'
import { mockApi } from '@/test/utils'

describe('sign-in challenge and honeypot', () => {
  it('sends an empty honeypot and no token on a normal code request', async () => {
    const { calls } = mockApi({ 'POST /auth/request-otp': () => ({ body: { request_id: 'r', expires_at: '2030-01-01T00:00:00Z', phone: '+243810000001' } }) })
    await authApi.requestCode('+243810000001')
    expect(calls[0].body).toEqual({ phone: '+243810000001', website: '', challenge_token: '' })
  })

  it('exposes the server\'s challenge and sends the solved token with the same request', async () => {
    let n = 0
    const { calls } = mockApi({
      'POST /auth/request-otp': () => (n++ === 0
        ? { status: 428, body: { error: { code: 'CHALLENGE_REQUIRED', message: 'check' }, challenge: { provider: 'turnstile', site_key: 'SITE' } } }
        : { body: { request_id: 'r', expires_at: '2030-01-01T00:00:00Z' } }),
    })
    const err = await authApi.requestCode('+243810000001').then(() => { throw new Error('should have been asked for a check') }, (e: unknown) => toApiError(e))
    expect(err).toMatchObject({ status: 428, code: 'CHALLENGE_REQUIRED' })
    expect((err.body as { challenge: { site_key: string } }).challenge.site_key).toBe('SITE')
    await authApi.requestCode('+243810000001', { challengeToken: 'solved' })
    expect(calls[1].body).toMatchObject({ challenge_token: 'solved' })
    vi.restoreAllMocks()
  })
})
