import { http } from '@/api/client'
import { arr, num, obj, read, str } from '@/api/json'

/* The delivery engine as the client space and the business space use it (docs/architecture/DELIVERY_ENGINE.md). */

export interface DeliveryZone { id: string; name: string; fee_minor: number; currency: string; active: boolean; sort: number; platform: boolean }
export interface DeliveryEvent { kind: string; label: string; note: string; at: number }
export interface Delivery {
  id: string
  order_id: string
  status: string
  label: string
  zone: string
  fee_minor: number
  currency: string
  address: string
  receiver_name: string
  receiver_phone: string
  note: string
  carrier: string
  carrier_name: string
  carrier_phone: string
  courier_payout_minor: number
  handover_attempts: number
  handover_locked: boolean
  failure_reason: string
  handover_code: string
  track_token: string
  events: DeliveryEvent[]
  created_at: number
  updated_at: number
}
export interface DeliveryInput { zone_id: string; address: string; receiver_name: string; receiver_phone: string; note?: string }
export interface Courier { id: string; name: string; phone: string; vehicle: string; zone_ids: string[]; online: boolean; approved: boolean; deliveries_done: number; organization_id: string }
export interface BoardItem { id: string; zone: string; fee_minor: number; payout_minor: number; currency: string; waiting_from: number }
export interface DeliverySettings { offers: boolean; self_delivery: boolean; courier_allowed: boolean }

function zone(v: unknown): DeliveryZone {
  const r = obj(v)
  return { id: str(r.id), name: str(r.name), fee_minor: num(r.fee_minor), currency: str(r.currency), active: r.active !== false, sort: num(r.sort), platform: r.platform === true }
}

export function mapDelivery(v: unknown): Delivery {
  const r = obj(v)
  return {
    id: str(r.id), order_id: str(r.order_id), status: str(r.status), label: str(r.label), zone: str(r.zone), fee_minor: num(r.fee_minor), currency: str(r.currency),
    address: str(r.address), receiver_name: str(r.receiver_name), receiver_phone: str(r.receiver_phone), note: str(r.note), carrier: str(r.carrier),
    carrier_name: str(r.carrier_name), carrier_phone: str(r.carrier_phone), courier_payout_minor: num(r.courier_payout_minor),
    handover_attempts: num(r.handover_attempts), handover_locked: r.handover_locked === true, failure_reason: str(r.failure_reason),
    handover_code: str(r.handover_code), track_token: str(r.track_token),
    events: arr(r.events).map((e) => { const x = obj(e); return { kind: str(x.kind), label: str(x.label), note: str(x.note), at: num(x.at) } }),
    created_at: num(r.created_at), updated_at: num(r.updated_at),
  }
}

function courier(v: unknown): Courier {
  const r = obj(v)
  return { id: str(r.id), name: str(r.name), phone: str(r.phone), vehicle: str(r.vehicle), zone_ids: arr(r.zone_ids).map(str), online: r.online === true, approved: r.approved === true,
    deliveries_done: num(r.deliveries_done), organization_id: str(read(r, 'organization_id')) }
}

const q = encodeURIComponent

export const deliveryApi = {
  /** The zones and fees a seller delivers with; none when it does not deliver. */
  async options(organizationId: string): Promise<{ offers: boolean; zones: DeliveryZone[] }> {
    const r = obj(await http.get<unknown>(`/delivery/options?organization_id=${q(organizationId)}`))
    return { offers: r.offers === true, zones: arr(r.zones).map(zone) }
  },
  /** The buyer's delivery of an order, with the code to give on handover; null when the order has none. */
  async forOrder(orderId: string): Promise<Delivery | null> {
    try { return mapDelivery(await http.get<unknown>(`/delivery/orders/${q(orderId)}`)) } catch (e) {
      if ((e as { status?: number }).status === 404) return null
      throw e
    }
  },
  /** Asks for a delivery on an order not paid yet: the fee becomes a line of the order. */
  async attach(orderId: string, input: DeliveryInput): Promise<void> {
    await http.post<unknown>(`/delivery/orders/${q(orderId)}`, input)
  },

  // ---- seller
  async sellerList(organizationId: string, statuses: string[] = []): Promise<Delivery[]> {
    const r = obj(await http.get<unknown>(`/delivery/seller?organization_id=${q(organizationId)}${statuses.length ? `&status=${q(statuses.join(','))}` : ''}`))
    return arr(r.deliveries).map(mapDelivery)
  },
  async sellerGet(id: string): Promise<Delivery> { return mapDelivery(await http.get<unknown>(`/delivery/${q(id)}`)) },
  async step(id: string, step: 'prepare' | 'ready' | 'self' | 'ask-courier' | 'withdraw' | 'retry' | 'cancel' | 'deliver' | 'fail', body: Record<string, string> = {}): Promise<Delivery> {
    return mapDelivery(await http.post<unknown>(`/delivery/${q(id)}/${step}`, body))
  },
  async settings(organizationId: string): Promise<DeliverySettings> {
    const r = obj(await http.get<unknown>(`/delivery/settings?organization_id=${q(organizationId)}`))
    return { offers: r.offers !== false, self_delivery: r.self_delivery !== false, courier_allowed: r.courier_allowed !== false }
  },
  async saveSettings(organizationId: string, s: DeliverySettings): Promise<DeliverySettings> {
    const r = obj(await http.put<unknown>(`/delivery/settings?organization_id=${q(organizationId)}`, s))
    return { offers: r.offers !== false, self_delivery: r.self_delivery !== false, courier_allowed: r.courier_allowed !== false }
  },
  async zones(organizationId: string): Promise<DeliveryZone[]> {
    return arr(obj(await http.get<unknown>(`/delivery/zones?organization_id=${q(organizationId)}`)).zones).map(zone)
  },
  async saveZone(organizationId: string, z: { id?: string; name: string; fee_minor: number; currency: string; active: boolean; sort?: number }): Promise<DeliveryZone[]> {
    return arr(obj(await http.post<unknown>(`/delivery/zones?organization_id=${q(organizationId)}`, z)).zones).map(zone)
  },
  async providerCouriers(organizationId: string): Promise<Courier[]> {
    return arr(obj(await http.get<unknown>(`/delivery/provider/couriers?organization_id=${q(organizationId)}`)).couriers).map(courier)
  },

  // ---- courier
  async registerCourier(input: { name: string; phone: string; vehicle: string; zone_ids: string[]; organization_id?: string }): Promise<Courier> {
    return courier(await http.post<unknown>('/delivery/couriers', input))
  },
  async me(): Promise<Courier | null> {
    try { return courier(await http.get<unknown>('/delivery/couriers/me')) } catch (e) {
      if ((e as { status?: number }).status === 404) return null
      throw e
    }
  },
  async setOnline(online: boolean): Promise<Courier> { return courier(await http.post<unknown>('/delivery/couriers/me/online', { online })) },
  async board(): Promise<BoardItem[]> {
    return arr(obj(await http.get<unknown>('/delivery/couriers/board')).board).map((b) => { const x = obj(b); return { id: str(x.id), zone: str(x.zone), fee_minor: num(x.fee_minor), payout_minor: num(x.payout_minor), currency: str(x.currency), waiting_from: num(x.waiting_from) } })
  },
  async myDeliveries(activeOnly = true): Promise<Delivery[]> {
    return arr(obj(await http.get<unknown>(`/delivery/couriers/deliveries${activeOnly ? '?active=1' : ''}`)).deliveries).map(mapDelivery)
  },
  async courierStep(id: string, step: 'claim' | 'release' | 'pickup' | 'confirm' | 'missed', body: Record<string, string> = {}): Promise<Delivery> {
    return mapDelivery(await http.post<unknown>(`/delivery/${q(id)}/courier/${step}`, body))
  },

  // ---- staff
  async adminCouriers(approved?: boolean): Promise<Courier[]> {
    return arr(obj(await http.get<unknown>(`/delivery/admin/couriers${approved === undefined ? '' : `?approved=${approved ? 1 : 0}`}`)).couriers).map(courier)
  },
  async approveCourier(id: string, approved: boolean): Promise<Courier> { return courier(await http.post<unknown>(`/delivery/admin/couriers/${q(id)}/approve`, { approved })) },
  async platformZones(): Promise<DeliveryZone[]> { return arr(obj(await http.get<unknown>('/delivery/zones')).zones).map(zone) },
  async savePlatformZone(z: { id?: string; name: string; fee_minor: number; currency: string; active: boolean; sort?: number }): Promise<DeliveryZone[]> {
    return arr(obj(await http.post<unknown>('/delivery/zones', z)).zones).map(zone)
  },
}
