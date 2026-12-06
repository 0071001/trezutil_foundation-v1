import { API_BASE, http, tokens } from '@/api/client'
import { forgetGoogleSelection } from '@/lib/google'
import { arr, obj, read, str, strOrNull } from '@/api/json'
import type { Session, User } from '@/types'

export function mapUser(value: unknown): User {
  const raw = obj(value)
  return {
    id: str(read(raw, 'id', 'ID')),
    phone: str(read(raw, 'phone', 'Phone')),
    email: strOrNull(read(raw, 'email', 'Email')),
    display_name: str(read(raw, 'display_name', 'DisplayName')),
    status: str(read(raw, 'status', 'Status')),
    roles: arr(read(raw, 'roles', 'Roles')).map(str).filter(Boolean),
    created_at: str(read(raw, 'created_at', 'CreatedAt')),
    verified_at: strOrNull(read(raw, 'verified_at', 'VerifiedAt')),
  }
}

export interface OtpChallenge {
  request_id: string
  expires_at: string
  /** The number as the server understood it. */
  phone?: string
}

/** What is known of the message carrying a code: 'accepted' by WhatsApp is not yet delivered. */
export type DeliveryStatus = 'unknown' | 'accepted' | 'sent' | 'delivered' | 'read' | 'failed'

/** Sign-in with a code on the phone or with Google: both open the same kind of session. */
export const authApi = {
  /** The number goes as typed: the server reads it (any usual form) and answers with the form it will use. */
  requestCode(phone: string, extra: { challengeToken?: string; trap?: string } = {}): Promise<OtpChallenge> {
    // `website` is the honeypot (always empty for a person); `challenge_token` answers the server's challenge.
    return http.post<OtpChallenge>('/auth/request-otp', { phone, website: extra.trap ?? '', challenge_token: extra.challengeToken ?? '' })
  },

  async codeStatus(requestId: string): Promise<DeliveryStatus> {
    const status = str(obj(await http.post<unknown>('/auth/otp-status', { request_id: requestId })).status)
    return (['accepted', 'sent', 'delivered', 'read', 'failed'].includes(status) ? status : 'unknown') as DeliveryStatus
  },

  /** Signed in: sends a code to a number to add to this account. */
  requestPhoneCode(phone: string): Promise<OtpChallenge> {
    return http.post<OtpChallenge>('/auth/phone/request-otp', { phone })
  },

  /** Signed in: adds the number once its code is verified. */
  async verifyPhone(requestId: string, code: string): Promise<User> {
    return mapUser(await http.post<unknown>('/auth/phone/verify', { request_id: requestId, code }))
  },

  /** Verifies the code and stores the session; returns the signed-in user. */
  async verifyCode(requestId: string, code: string): Promise<User> {
    const data = await http.post<Session>('/auth/verify-otp', { request_id: requestId, code })
    tokens.save(data)
    return mapUser(data.user)
  },

  async me(): Promise<User> {
    return mapUser(await http.get<unknown>('/auth/users/me'))
  },

  /** PATCH /auth/users/me: the display name and the e-mail address (the phone is the identity and does not change here). */
  async updateMe(patch: { display_name?: string; email?: string }): Promise<User> {
    return mapUser(await http.patch<unknown>('/auth/users/me', patch))
  },

  /** Which sign-in methods the server offers; Google's public client id when it is on. */
  async providers(): Promise<{ google: { enabled: boolean; clientId: string } }> {
    const raw = obj(await http.get<unknown>('/auth/providers'))
    const g = obj(raw.google)
    return { google: { enabled: g.enabled === true && !!str(g.client_id), clientId: str(g.client_id) } }
  },

  /** A one-time nonce for the next Google sign-in (the server checks it is in the ID token). */
  async googleNonce(): Promise<string> {
    return str(obj(await http.post<unknown>('/auth/google/nonce', {})).nonce)
  },

  /** Signs in (or creates the account) with a Google ID token and stores the session. */
  async signInWithGoogle(credential: string, nonce: string): Promise<User> {
    const data = await http.post<Session>('/auth/google', { credential, nonce })
    tokens.save(data)
    return mapUser(data.user)
  },

  /** The signed-in account's sign-in methods. */
  async identities(): Promise<{ phone: string; googleEnabled: boolean; google?: { email: string; name: string } }> {
    const raw = obj(await http.get<unknown>('/auth/identities'))
    const g = arr(raw.items).map(obj).find((i) => str(i.provider) === 'google')
    return { phone: str(raw.phone), googleEnabled: raw.google_enabled === true, ...(g ? { google: { email: str(g.email), name: str(g.name) } } : {}) }
  },

  /** Links a Google account to the signed-in account (a fresh Google sign-in proves it). */
  async linkGoogle(credential: string, nonce: string): Promise<void> {
    await http.post<unknown>('/auth/google/link', { credential, nonce })
  },

  async unlinkGoogle(): Promise<void> {
    await http.del<unknown>('/auth/identities/google')
  },

  /**
   * Signs out on this device: the server ends this sign-in (its refresh token stops working), then the stored tokens
   * are cleared. The request is fire-and-forget: a failure never keeps the person signed in on this device.
   */
  signOut() {
    const refreshToken = tokens.refresh()
    if (refreshToken) {
      try {
        void fetch(`${API_BASE}/auth/logout`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ refresh_token: refreshToken }),
          keepalive: true,
        }).catch(() => undefined)
      } catch { /* offline: the local sign-out still happens */ }
    }
    tokens.clear()
    forgetGoogleSelection()
  },
}
