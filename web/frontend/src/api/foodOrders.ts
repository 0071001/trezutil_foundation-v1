import { http } from '@/api/client'

export type FoodStatus = 'awaiting_payment' | 'awaiting_acceptance' | 'accepted' | 'preparing' | 'ready' | 'completed' | 'rejected' | 'expired' | 'cancelled'

export interface CartLine { listing_id: string; quantity: number; choices: { group_id: string; option_ids: string[] }[]; note: string }
export interface Cart { store_id: string; mode: 'delivery' | 'pickup'; zone_id: string; lines: CartLine[] }
export interface Quote {
  lines: { listing_id: string; title: string; quantity: number; unit_minor: number; line_minor: number; options: string[]; note: string }[]
  subtotal_minor: number
  fee_minor: number
  total_minor: number
  currency: string
  prep_minutes: number
  zones: { id: string; name: string; fee_minor: number }[]
}
export interface Checkout extends Cart { address: string; receiver_name: string; receiver_phone: string; note: string }
export interface FoodOrder {
  order_id: string
  store_id: string
  restaurant: string
  mode: 'delivery' | 'pickup'
  status: FoodStatus
  summary: string
  note: string
  total_minor: number
  currency: string
  prep_minutes: number
  reason: string
  refund_state: '' | 'requested' | 'done' | 'failed'
  created_at: string
  accept_deadline?: string
  ready_by?: string
  pickup_code?: string
}

const path = (id: string) => `/food/orders/${encodeURIComponent(id)}`

export const foodOrdersApi = {
  quote: (cart: Cart): Promise<Quote> => http.post<Quote>('/food/quote', cart),
  place: (checkout: Checkout, idempotencyKey: string): Promise<FoodOrder> => http.post<FoodOrder>('/food/orders', checkout, { idempotencyKey }),
  mine: (): Promise<{ orders: FoodOrder[] }> => http.get<{ orders: FoodOrder[] }>('/food/orders'),
  get: (id: string): Promise<FoodOrder> => http.get<FoodOrder>(path(id)),
  cancel: (id: string): Promise<FoodOrder> => http.post<FoodOrder>(`${path(id)}/cancel`, {}),
  board: (storeId: string): Promise<{ orders: FoodOrder[] }> => http.get<{ orders: FoodOrder[] }>(`/food/restaurants/${encodeURIComponent(storeId)}/orders`),
  act: (id: string, action: 'accept' | 'reject' | 'ready' | 'handover', body: { prep_minutes?: number; reason?: string; code?: string } = {}): Promise<FoodOrder> =>
    http.post<FoodOrder>(`${path(id)}/${action}`, body),
}
