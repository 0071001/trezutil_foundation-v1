import { http } from '@/api/client'

export interface ProcProfile {
  organization_id: string
  legal_name: string
  rccm: string
  id_nat: string
  nif: string
  address: string
  min_quotes: number
  min_response_hours: number
  second_approval: boolean
}
export interface ProcCompany { organization_id: string; name: string; role: string; profile: ProcProfile | null }
export interface ProcLine { id: string; position: number; designation: string; quantity_x100: number; unit: string; specs: string }
export interface ProFormaLine { line_id: string; unit_minor: number; supplied: boolean; note?: string }
export interface ProForma {
  revision: number
  supplier_name: string
  rccm: string
  id_nat: string
  nif: string
  lines: ProFormaLine[]
  vat_bps: number
  delivery_days: number
  validity_days: number
  payment_terms: string
  note: string
  subtotal_minor: number
  vat_minor: number
  total_minor: number
  complete: boolean
  submitted_at: string
}
export type ProcStatus = 'consulting' | 'opened' | 'awaiting_approval' | 'awarded' | 'cancelled'
export interface ProcRequest {
  id: string
  organization_id: string
  number: string
  title: string
  status: ProcStatus
  currency: string
  delivery_place: string
  delivery_date: string
  budget_minor: number
  conditions: string
  min_quotes: number
  second_approval: boolean
  deadline: string
  created_at: string
  opened_at: string
  derogation: string
  awarded_invitation: string
  justification: string
  awarded_at: string
  approved_at: string
  cancel_reason: string
  /** In the list only. */
  invited?: number
  answered?: number
}
export interface ProcResponse {
  invitation_id: string
  name: string
  phone: string
  invited_at: string
  declined_at: string
  decline_reason: string
  answered: boolean
  answered_at: string
  quote: ProForma | null
}
export interface ProcView extends ProcRequest {
  lines: ProcLine[]
  /** 1 read, 2 buy, 3 approve. */
  level: number
  cheapest: string
  created_by_name: string
  opened_by_name: string
  awarded_by_name: string
  approved_by_name: string
  awarded_by_me: boolean
  responses: ProcResponse[]
  events: { kind: string; detail: string; at: string }[]
}
export interface ProcInvited {
  invitation_id: string
  name: string
  buyer: string
  number: string
  title: string
  currency: string
  delivery_place: string
  delivery_date: string
  conditions: string
  deadline: string
  open: boolean
  declined: boolean
  result: '' | 'selected' | 'not_selected' | 'cancelled'
  lines: ProcLine[]
  quote: ProForma | null
}
export interface ProcDraft {
  organization_id: string
  title: string
  currency: string
  delivery_place: string
  delivery_date: string
  budget_minor: number
  conditions: string
  deadline: string
  lines: { designation: string; quantity_x100: number; unit: string; specs: string }[]
  suppliers: { name: string; phone: string }[]
}
export type ProFormaDraft = Pick<ProForma, 'supplier_name' | 'rccm' | 'id_nat' | 'nif' | 'lines' | 'vat_bps' | 'delivery_days' | 'validity_days' | 'payment_terms' | 'note'>
export type ProcAction = 'extend' | 'invite' | 'open' | 'award' | 'approve' | 'return' | 'cancel'

const id = encodeURIComponent
const items = <T>(r: { items: T[] }) => r.items ?? []

export const procurementApi = {
  companies: () => http.get<{ items: ProcCompany[] }>('/procurement/companies').then(items),
  saveProfile: (p: Partial<ProcProfile>) => http.put<ProcProfile>('/procurement/companies', p),
  requests: (organizationId: string) => http.get<{ items: ProcRequest[] }>(`/procurement/requests?organization_id=${id(organizationId)}`).then(items),
  launch: (d: ProcDraft) => http.post<ProcRequest>('/procurement/requests', d),
  request: (requestId: string) => http.get<ProcView>(`/procurement/requests/${id(requestId)}`),
  act: (requestId: string, action: ProcAction, body: Record<string, unknown> = {}) => http.post(`/procurement/requests/${id(requestId)}/${action}`, body),
  received: () => http.get<{ items: ProcInvited[] }>('/procurement/invitations').then(items),
  invitation: (invitationId: string) => http.get<ProcInvited>(`/procurement/invitations/${id(invitationId)}`),
  quote: (invitationId: string, q: ProFormaDraft) => http.post(`/procurement/invitations/${id(invitationId)}/quote`, q),
  decline: (invitationId: string, reason: string) => http.post(`/procurement/invitations/${id(invitationId)}/decline`, { reason }),
}
