import { http, query } from '@/api/client'
import { arr, num, obj, str } from '@/api/json'

/*
 * The audience of the site and the app, as the server measured it (see lib/traffic.ts for what is and is not
 * recorded). Days are Africa/Kinshasa days. A visitor is counted once per day: the identifier changes every day by
 * design, so someone who comes on three days counts three times.
 */

export interface TrafficTotals { visitors: number; views: number; sessions: number; bounceRate: number; viewsPerSession: number; events: number; signedIn: number }
export interface TrafficRow { label: string; group: string; count: number; extra: number }
export interface TrafficDay { date: string; visitors: number; views: number }
export interface TrafficStep { name: string; count: number }

export interface TrafficReport {
  timezone: string
  days: number
  from: string
  to: string
  current: TrafficTotals
  previous: TrafficTotals
  series: TrafficDay[]
  byHour: number[]
  funnel: TrafficStep[]
  topPages: TrafficRow[]
  entryPages: TrafficRow[]
  channels: TrafficRow[]
  sources: TrafficRow[]
  campaigns: TrafficRow[]
  countries: TrafficRow[]
  devices: TrafficRow[]
  browsers: TrafficRow[]
  systems: TrafficRow[]
  languages: TrafficRow[]
  verticals: TrafficRow[]
  categories: TrafficRow[]
  terms: TrafficRow[]
  events: TrafficRow[]
}

export const TRAFFIC_PERIODS = [7, 30, 90] as const
export type TrafficPeriod = (typeof TRAFFIC_PERIODS)[number]

const totals = (v: unknown): TrafficTotals => {
  const o = obj(v)
  return { visitors: num(o.visitors), views: num(o.views), sessions: num(o.sessions), bounceRate: num(o.bounce_rate), viewsPerSession: num(o.views_per_session), events: num(o.events), signedIn: num(o.signed_in_visitors) }
}
const rows = (v: unknown): TrafficRow[] => arr(v).map((r) => { const o = obj(r); return { label: str(o.label), group: str(o.group), count: num(o.count), extra: num(o.extra) } })

export function mapTraffic(value: unknown): TrafficReport {
  const raw = obj(value)
  return {
    timezone: str(raw.timezone), days: num(raw.days), from: str(raw.from), to: str(raw.to),
    current: totals(raw.current), previous: totals(raw.previous),
    series: arr(raw.series).map((p) => { const o = obj(p); return { date: str(o.date), visitors: num(o.visitors), views: num(o.views) } }),
    byHour: arr(raw.by_hour).map(num),
    funnel: arr(raw.funnel).map((s) => { const o = obj(s); return { name: str(o.name), count: num(o.count) } }),
    topPages: rows(raw.top_pages), entryPages: rows(raw.entry_pages), channels: rows(raw.channels), sources: rows(raw.sources),
    campaigns: rows(raw.campaigns), countries: rows(raw.countries), devices: rows(raw.devices), browsers: rows(raw.browsers),
    systems: rows(raw.systems), languages: rows(raw.languages), verticals: rows(raw.verticals), categories: rows(raw.categories),
    terms: rows(raw.terms), events: rows(raw.events),
  }
}

export const trafficApi = {
  /** Administrators and operators only. */
  async report(period: number): Promise<TrafficReport> {
    return mapTraffic(await http.get<unknown>(`/admin/traffic${query({ days: period })}`))
  },
}
