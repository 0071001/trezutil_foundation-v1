import { useState } from 'react'
import { analyticsApi, PERIODS, type Period } from '@/api/analytics'
import { t, tn, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { ORDER_STATUSES, statusLabel } from '@/business/ui'
import { day, Empty, Failed, Loading, Metric, money, n, PageHead, Panel, Tabs } from '@/admin/ui'

/*
 * Analytics of the whole platform, from its own orders, bookings, listings, accounts and conversations. Days are
 * Africa/Kinshasa days, a quiet day is a real zero, and amounts are shown per currency, never added across currencies.
 */

const perCurrency = (amounts: Record<string, number>) => {
  const parts = Object.entries(amounts).filter(([, v]) => v).map(([c, v]) => money(v, c))
  return parts.length ? parts.join(' · ') : '0'
}
/** One currency per line, so a long figure never breaks in the middle. */
const stacked = (amounts: Record<string, number>) => {
  const parts = Object.entries(amounts).filter(([, v]) => v).map(([c, v]) => money(v, c))
  return parts.length ? <>{parts.map((p) => <span key={p} className="cc-line">{p}</span>)}</> : '0'
}

const BOOKING: Record<string, string> = { pending: tx('En attente'), confirmed: tx('Confirmée'), completed: tx('Terminée'), cancelled: tx('Annulée') }
const LISTING: Record<string, string> = { published: tx('Publiée'), draft: tx('Brouillon'), paused: tx('En pause'), closed: tx('Fermée'), suspended: tx('Suspendue'), archived: tx('Archivée') }
const ROLE: Record<string, string> = { customer: tx('Client'), seller: tx('Vendeur'), admin: tx('Administrateur'), operator: tx('Opérateur'), moderator: tx('Modérateur') }
const named = (map: Record<string, string>) => (key: string) => { const found = map[key.toLowerCase()]; return found ? t(found) : key.replace(/_/g, ' ').toLowerCase() }

function DayBars({ title, points, format }: { title: string; points: { date: string; value: number }[]; format: (v: number) => string }) {
  const max = Math.max(1, ...points.map((p) => p.value))
  const total = points.reduce((sum, p) => sum + p.value, 0)
  return (
    <figure className="cc-daybars" aria-label={`${title} : ${format(total)}`}>
      <figcaption><b>{title}</b><span>{format(total)}</span></figcaption>
      <div aria-hidden="true">
        {points.map((p) => <i key={p.date} title={`${day(p.date)} : ${format(p.value)}`} style={{ height: `${Math.max(p.value ? 4 : 1, Math.round((p.value / max) * 100))}%` }} />)}
      </div>
      {points.length > 0 && <div className="cc-daybars-axis" aria-hidden="true"><span>{day(points[0]!.date)}</span><span>{day(points[points.length - 1]!.date)}</span></div>}
    </figure>
  )
}

function Breakdown({ entries, label }: { entries: Record<string, number>; label?: (key: string) => string }) {
  const rows = Object.entries(entries).filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1])
  const total = rows.reduce((sum, [, v]) => sum + v, 0)
  if (!rows.length) return <p className="cc-muted cc-quiet">{t('Rien à afficher sur la période.')}</p>
  return (
    <div className="cc-bars">
      {rows.map(([key, count]) => (
        <div key={key}><span>{label ? label(key) : key.replace(/_/g, ' ').toLowerCase()}</span><strong>{n(count)}</strong><i><b style={{ width: `${Math.max(2, (count / total) * 100)}%` }} /></i></div>
      ))}
    </div>
  )
}

export function AnalyticsAdmin() {
  const [period, setPeriod] = useState<Period>(30)
  const figures = useAsync(() => analyticsApi.platform(period), [period])
  const a = figures.data
  const before = (v: number | string) => t('avant : {value}', { value: v })
  return (
    <>
      <PageHead eyebrow={t('Plateforme / Analytics')} title={t('Analytics')} description={t('Comment évolue l’activité de la plateforme, d’après ses commandes, comptes et conversations réels.')}>
        <Tabs value={String(period)} onChange={(v) => setPeriod(Number(v) as Period)} options={PERIODS.map((p) => ({ id: String(p), label: tn(p, '{n} jour', '{n} jours') }))} />
      </PageHead>
      {figures.loading && !a ? <Loading /> : figures.error ? <Failed error={figures.error} onRetry={figures.reload} /> : a && (
        <>
          <p className="cc-muted">{t('Du {from} au {to} (heure de Kinshasa), comparé aux {n} jours précédents.', { from: day(a.from), to: day(a.to), n: a.days })}</p>
          <div className="cc-metric-grid">
            <Metric label={t('Chiffre d’affaires')} value={stacked(a.current.revenue)} note={before(perCurrency(a.previous.revenue))} icon="coins" />
            <Metric label={t('Commandes')} value={n(a.current.orders)} note={before(n(a.previous.orders))} icon="cart" />
            <Metric label={t('Clients')} value={n(a.current.customers)} note={t('dont {n} fidèles', { n: n(a.current.returningCustomers) })} icon="users" />
            <Metric label={t('Réservations')} value={n(a.current.reservations)} note={before(n(a.previous.reservations))} icon="calendar" />
            <Metric label={t('Nouveaux comptes')} value={n(a.current.newUsers)} note={before(n(a.previous.newUsers))} icon="users" />
            <Metric label={t('Conversations')} value={n(a.current.conversations)} note={before(n(a.previous.conversations))} icon="message" />
            <Metric label={t('Nouvelles offres')} value={n(a.current.newListings)} note={before(n(a.previous.newListings))} icon="layers" />
          </div>
          <div className="cc-dashboard-grid">
            <div className="cc-stack cc-full">
            <Panel wide title={t('Jour par jour')}>
              <div className="cc-daybars-grid">
                <DayBars title={t('Commandes')} points={a.orders.map((d) => ({ date: d.date, value: d.count }))} format={(v) => n(v)} />
                {a.revenueCurrencies.map((c) => <DayBars key={c} title={t('Ventes ({currency})', { currency: c })} points={a.revenue.map((d) => ({ date: d.date, value: d.amounts[c] ?? 0 }))} format={(v) => money(v, c)} />)}
                <DayBars title={t('Nouveaux comptes')} points={a.newUsers.map((d) => ({ date: d.date, value: d.count }))} format={(v) => n(v)} />
                <DayBars title={t('Conversations')} points={a.conversations.map((d) => ({ date: d.date, value: d.count }))} format={(v) => n(v)} />
                <DayBars title={t('Réservations')} points={a.reservations.map((d) => ({ date: d.date, value: d.count }))} format={(v) => n(v)} />
                <DayBars title={t('Nouvelles offres')} points={a.newListings.map((d) => ({ date: d.date, value: d.count }))} format={(v) => n(v)} />
              </div>
            </Panel>
            <Panel wide title={t('Entreprises les plus actives')} sub={t('Sur la période')}>
              {!a.topOrganizations.length ? <Empty icon="building" title={t('Aucune vente sur la période.')} /> : (
                <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Entreprise')}</th><th>{t('Commandes')}</th><th>{t('Unités')}</th><th>{t('Ventes')}</th></tr></thead><tbody>
                  {a.topOrganizations.map((o) => <tr key={o.id}><td><strong>{o.name || '—'}</strong></td><td>{n(o.orders)}</td><td>{n(o.units)}</td><td>{perCurrency(o.revenue)}</td></tr>)}
                </tbody></table></div>
              )}
            </Panel>
            </div>
            <Panel title={t('Commandes par état')}><Breakdown entries={a.ordersByStatus} label={(k) => statusLabel(ORDER_STATUSES, k)[0]} /></Panel>
            <Panel title={t('Réservations par état')}><Breakdown entries={a.reservationsByStatus} label={named(BOOKING)} /></Panel>
            <Panel title={t('Offres par état')}><Breakdown entries={a.listingsByStatus} label={named(LISTING)} /></Panel>
            <Panel title={t('Offres publiées par secteur')}><Breakdown entries={a.publishedByVertical} /></Panel>
            <Panel title={t('Comptes par rôle')}><Breakdown entries={a.usersByRole} label={named(ROLE)} /></Panel>
          </div>
        </>
      )}
    </>
  )
}
