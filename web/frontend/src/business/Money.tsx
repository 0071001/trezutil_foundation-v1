import { useEffect, useState } from 'react'
import { analyticsApi, PERIODS, type Period } from '@/api/analytics'
import { consoleApi } from '@/api/console'
import { formatMinor } from '@/lib/format'
import { locale, t, tn, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { MyPayouts } from '@/business/Payouts'
import { Badge, Empty } from '@/ui/kit'
import { BusinessPage, Loaded, ORDER_STATUSES, Pager, perCurrency, Row, Section, Stats, statusLabel, Tabs, type Business, type StatusMap } from '@/business/ui'

/* Who buys from a business, the money received, and how sales evolve. Every figure is the server's. */

const day = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })
}

function Customers({ org }: Business) {
  const id = org.organization_id
  const [typed, setTyped] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  // Search as the person types, without a request per keystroke.
  useEffect(() => { const timer = setTimeout(() => { setQ(typed.trim()); setPage(1) }, 300); return () => clearTimeout(timer) }, [typed])
  const list = useAsync(() => consoleApi.customers(id, { q: q || undefined, page }), [id, q, page])
  return (
    <>
      <input className="biz-search" type="search" value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={t('Chercher un client')} aria-label={t('Chercher un client')} />
      <Loaded state={list}>{(data) => !data.items.length ? <Empty icon="user" title={t('Aucun client')}>{t('Les personnes qui commandent ou réservent chez toi apparaissent ici.')}</Empty> : (
        <>
          <div className="list">
            {data.items.map((c) => (
              <Row key={c.customerId} icon="user" title={c.displayName || t('Client')}
                detail={[tn(c.orders, '{n} commande', '{n} commandes'), tn(c.reservations, '{n} réservation', '{n} réservations'), t('dernier achat : {date}', { date: day(c.lastAt) })].join(' · ')}
                side={<b className="biz-amount">{perCurrency(c.spent)}</b>} />
            ))}
          </div>
          <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPage} />
        </>
      )}</Loaded>
    </>
  )
}

export function BusinessCustomers() {
  return <BusinessPage title={t('Clients')} lede={t('Qui achète chez toi. Leurs coordonnées ne sont pas affichées.')}>{(b) => <Customers {...b} />}</BusinessPage>
}

const PAYMENT_STATUSES: StatusMap = {
  captured: [tx('Encaissé'), 'green'], authorized: [tx('Autorisé'), 'blue'], pending: [tx('En attente'), 'amber'], created: [tx('Non transmis'), 'neutral'],
  failed: [tx('Échoué'), 'red'], refunded: [tx('Remboursé'), 'neutral'], partially_refunded: [tx('Remboursé en partie'), 'neutral'], cancelled: [tx('Annulé'), 'neutral'],
}

const periodLabel = (p: Period) => t('{n} jours', { n: p })

function Finance({ org }: Business) {
  const id = org.organization_id
  const [period, setPeriod] = useState<Period>(30)
  const [page, setPage] = useState(1)
  const finance = useAsync(() => consoleApi.finance(id, { days: period, page }), [id, period, page])
  return (
    <>
      <Tabs value={String(period)} onChange={(v) => { setPeriod(Number(v) as Period); setPage(1) }} options={PERIODS.map((p) => ({ id: String(p), label: periodLabel(p) }))} />
      <Loaded state={finance}>{(data) => (
        <>
          {!data.totals.length ? <Empty icon="wallet" title={t('Aucun mouvement sur la période')}>{t('Les paiements reçus par ton entreprise apparaîtront ici.')}</Empty> : data.totals.map((c) => (
            <Section key={c.currency} title={c.currency}>
              <Stats items={[
                { label: t('Encaissé'), value: formatMinor(c.capturedMinor, c.currency), note: tn(c.payments, '{n} paiement', '{n} paiements') },
                { label: t('Remboursé'), value: formatMinor(c.refundedMinor, c.currency) },
                { label: t('Net'), value: formatMinor(c.netMinor, c.currency) },
                { label: t('Paiements échoués'), value: c.failed },
              ]} />
            </Section>
          ))}
          {data.payments.items.length > 0 && (
            <Section title={t('Paiements')}>
              <div className="list">
                {data.payments.items.map((p) => {
                  const [label, tone] = statusLabel(PAYMENT_STATUSES, p.status)
                  return <Row key={p.id} icon="wallet" title={formatMinor(p.amountMinor, p.currency)} detail={[day(p.createdAt), p.provider, t('commande {ref}', { ref: p.orderId.slice(0, 8) }), p.failureReason].filter(Boolean).join(' · ')} side={<Badge tone={tone}>{label}</Badge>} />
                })}
              </div>
              <Pager page={data.payments.page} pageSize={data.payments.pageSize} total={data.payments.total} onPage={setPage} />
            </Section>
          )}
          <p className="nego-help">{t('Un remboursement par mobile money se fait à la main : conserve la référence du paiement. Le reversement des sommes encaissées suit les conditions convenues avec Trezutil.')}</p>
        </>
      )}</Loaded>
    </>
  )
}

export function BusinessFinance() {
  return <BusinessPage title={t('Finances')} lede={t('Les paiements de tes commandes, par monnaie.')}>{(b) => <><MyPayouts {...b} /><Finance {...b} /></>}</BusinessPage>
}

function Bars({ title, points, format }: { title: string; points: { date: string; value: number }[]; format: (v: number) => string }) {
  const max = Math.max(1, ...points.map((p) => p.value))
  const total = points.reduce((n, p) => n + p.value, 0)
  return (
    <figure className="biz-chart" aria-label={`${title} : ${format(total)}`}>
      <figcaption><b>{title}</b><span>{format(total)}</span></figcaption>
      <div className="biz-bars" aria-hidden="true">
        {points.map((p) => <i key={p.date} title={`${day(p.date)} : ${format(p.value)}`} style={{ height: `${Math.round((p.value / max) * 100)}%` }} />)}
      </div>
      {points.length > 0 && <div className="biz-axis" aria-hidden="true"><span>{day(points[0]!.date)}</span><span>{day(points[points.length - 1]!.date)}</span></div>}
    </figure>
  )
}

function Analytics({ org }: Business) {
  const id = org.organization_id
  const [period, setPeriod] = useState<Period>(30)
  const figures = useAsync(() => analyticsApi.organization(id, period), [id, period])
  return (
    <>
      <Tabs value={String(period)} onChange={(v) => setPeriod(Number(v) as Period)} options={PERIODS.map((p) => ({ id: String(p), label: periodLabel(p) }))} />
      <Loaded state={figures}>{(a) => (
        <>
          <Stats items={[
            { label: t('Chiffre d’affaires'), value: perCurrency(a.current.revenue), note: t('avant : {value}', { value: perCurrency(a.previous.revenue) }) },
            { label: t('Commandes'), value: a.current.orders, note: t('avant : {value}', { value: a.previous.orders }) },
            { label: t('Réservations'), value: a.current.reservations, note: t('avant : {value}', { value: a.previous.reservations }) },
            { label: t('Clients'), value: a.current.customers, note: t('avant : {value}', { value: a.previous.customers }) },
          ]} />
          <Bars title={t('Commandes par jour')} points={a.orders.map((d) => ({ date: d.date, value: d.count }))} format={(v) => String(v)} />
          {a.revenueCurrencies.map((c) => <Bars key={c} title={t('Ventes par jour ({currency})', { currency: c })} points={a.revenue.map((d) => ({ date: d.date, value: d.amounts[c] ?? 0 }))} format={(v) => formatMinor(v, c)} />)}
          <Section title={t('Offres les plus vendues')}>
            {!a.topListings.length ? <p className="nego-help">{t('Aucune vente sur la période.')}</p> : (
              <div className="list">{a.topListings.map((l) => <Row key={l.id} icon="layers" title={l.name} detail={`${tn(l.orders, '{n} commande', '{n} commandes')} · ${tn(l.units, '{n} unité', '{n} unités')}`} side={<b className="biz-amount">{perCurrency(l.revenue)}</b>} />)}</div>
            )}
          </Section>
          {Object.keys(a.ordersByStatus).length > 0 && (
            <Section title={t('Commandes par état')}>
              <div className="list">{Object.entries(a.ordersByStatus).map(([status, count]) => <Row key={status} icon="orders" title={statusLabel(ORDER_STATUSES, status)[0]} side={<b className="biz-amount">{count}</b>} />)}</div>
            </Section>
          )}
        </>
      )}</Loaded>
    </>
  )
}

export function BusinessAnalytics() {
  return <BusinessPage title={t('Statistiques')} lede={t('Comment évoluent tes ventes, jour par jour.')}>{(b) => <Analytics {...b} />}</BusinessPage>
}
