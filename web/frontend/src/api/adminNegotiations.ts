import { http, query } from '@/api/client'
import { arr, num, obj, str } from '@/api/json'
import type { AdminListQuery, AdminPage } from '@/api/admin'

/* Negotiations as the Trezutil team reads them: no target or ceiling of the buyer, no phone number, no message text. */

export interface AdminNegotiation {
  id: string
  title: string
  status: string
  currency: string
  quantity: number
  buyerName: string
  suppliers: number
  answered: number
  bestUnitMinor: number
  orderId: string
  deadline: string
  createdAt: string
}

export interface AdminNegotiationDetail extends AdminNegotiation {
  maxRounds: number
  autoCounter: boolean
  participants: { id: string; supplierName: string; listingTitle: string; status: string; listUnitMinor: number; round: number; lastActivityAt: string }[]
  offers: { participantId: string; author: string; source: string; status: string; note: string; round: number; quantity: number; unitMinor: number; deliveryDays: number | null; createdAt: string }[]
  events: { participantId: string; actor: string; kind: string; createdAt: string }[]
  messages: { participantId: string; channel: string; state: string; attempts: number; createdAt: string }[]
}

function mapLine(value: unknown): AdminNegotiation {
  const r = obj(value)
  return {
    id: str(r.id), title: str(r.title), status: str(r.status), currency: str(r.currency), quantity: num(r.quantity), buyerName: str(r.buyer_name),
    suppliers: num(r.suppliers), answered: num(r.answered), bestUnitMinor: num(r.best_unit_minor), orderId: str(r.order_id),
    deadline: str(r.deadline), createdAt: str(r.created_at),
  }
}

export const adminNegotiationsApi = {
  async list(params: AdminListQuery = {}): Promise<AdminPage<AdminNegotiation>> {
    const raw = obj(await http.get<unknown>(`/admin/negotiations${query({ q: params.q, status: params.status, page: params.page, page_size: params.pageSize })}`))
    return { items: arr(raw.items).map(mapLine), total: num(raw.total), page: num(raw.page) || 1, pageSize: num(raw.page_size) || 25 }
  },
  async get(id: string): Promise<AdminNegotiationDetail> {
    const raw = obj(await http.get<unknown>(`/admin/negotiations/${encodeURIComponent(id)}`))
    return {
      ...mapLine(raw), maxRounds: num(raw.max_rounds), autoCounter: raw.auto_counter === true,
      participants: arr(raw.participants).map((v) => { const p = obj(v); return { id: str(p.id), supplierName: str(p.supplier_name), listingTitle: str(p.listing_title), status: str(p.status), listUnitMinor: num(p.list_unit_minor), round: num(p.round), lastActivityAt: str(p.last_activity_at) } }),
      offers: arr(raw.offers).map((v) => { const o = obj(v); return { participantId: str(o.participant_id), author: str(o.author), source: str(o.source), status: str(o.status), note: str(o.note), round: num(o.round), quantity: num(o.quantity), unitMinor: num(o.unit_minor), deliveryDays: typeof o.delivery_days === 'number' ? o.delivery_days : null, createdAt: str(o.created_at) } }),
      events: arr(raw.events).map((v) => { const e = obj(v); return { participantId: str(e.participant_id), actor: str(e.actor), kind: str(e.kind), createdAt: str(e.created_at) } }),
      messages: arr(raw.messages).map((v) => { const m = obj(v); return { participantId: str(m.participant_id), channel: str(m.channel), state: str(m.state), attempts: num(m.attempts), createdAt: str(m.created_at) } }),
    }
  },
}
