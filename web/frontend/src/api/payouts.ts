import { http } from '@/api/client'

export interface Balance {
  payee_type: 'seller' | 'courier'
  payee_id: string
  name: string
  phone: string
  currency: string
  earned_minor: number
  pending_minor: number
  paid_minor: number
  owed_minor: number
  orders: number
}
export type PayoutMethod = 'mobile_money' | 'cash' | 'bank' | 'correction'
export interface Payout {
  id: string
  payee_type: 'seller' | 'courier'
  payee_id: string
  amount_minor: number
  currency: string
  method: PayoutMethod
  reference: string
  note: string
  created_at: string
}
export interface PayoutStatement { balances: Balance[]; payouts: Payout[]; commission_bps: number }
export interface NewPayout { payee_type: 'seller' | 'courier'; payee_id: string; amount_minor: number; currency: string; method: PayoutMethod; reference: string; note: string }

export const payoutsApi = {
  all: (): Promise<PayoutStatement> => http.get<PayoutStatement>('/admin/payouts'),
  record: (input: NewPayout, idempotencyKey: string): Promise<unknown> => http.post('/admin/payouts', input, { idempotencyKey }),
  setCommission: (bps: number): Promise<unknown> => http.put('/admin/payouts/commission', { bps }),
  mine: (organizationId: string): Promise<PayoutStatement> => http.get<PayoutStatement>(`/sellers/payouts?organization_id=${encodeURIComponent(organizationId)}`),
}
