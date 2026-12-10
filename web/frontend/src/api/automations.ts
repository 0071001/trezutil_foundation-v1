import { http } from '@/api/client'

export type AutomationKind = 'price_alert' | 'stock_alert' | 'menu_reset'
export interface AutomationParams { query?: string; max_minor?: number; currency?: string; threshold?: number; store_id?: string; hour?: number }
export interface Automation { id: string; kind: AutomationKind; organization_id: string; params: AutomationParams; active: boolean; created_at: string; last_fired_at?: string }

export const automationsApi = {
  list: (): Promise<{ automations: Automation[] }> => http.get<{ automations: Automation[] }>('/automations'),
  create: (input: { kind: AutomationKind; organization_id?: string; params: AutomationParams }): Promise<Automation> => http.post<Automation>('/automations', input),
  setActive: (id: string, active: boolean): Promise<unknown> => http.post(`/automations/${encodeURIComponent(id)}/active`, { active }),
  remove: (id: string): Promise<unknown> => http.del(`/automations/${encodeURIComponent(id)}`),
}
