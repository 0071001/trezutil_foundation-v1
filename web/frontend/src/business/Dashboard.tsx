import { Link, Navigate } from 'react-router'
import { analyticsApi } from '@/api/analytics'
import { isOpen, supplierRequestsApi } from '@/api/negotiations'
import { sellerApi } from '@/api/seller'
import { formatDateTime, formatMinor } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty } from '@/ui/kit'
import { Icon } from '@/ui/Icon'
import { BusinessPage, Loaded, ORDER_STATUSES, perCurrency, Row, Section, Stats, statusLabel, type Business } from '@/business/ui'
import { nextStep } from '@/business/Sales'
import { t, tn } from '@/lib/i18n'

/* The first screen of a business: what happened in the last thirty days, and what waits for it today. */

function Board({ org }: Business) {
  const id = org.organization_id
  const figures = useAsync(() => analyticsApi.organization(id, 30), [id])
  const orders = useAsync(() => sellerApi.incomingOrders(id), [id])
  const offers = useAsync(() => sellerApi.listings(id), [id])
  const bookings = useAsync(() => sellerApi.incomingReservations(id), [id])
  const requests = useAsync(() => supplierRequestsApi.list(), [id])

  const toHandle = (orders.data ?? []).filter((o) => nextStep(o.status))
  const waiting = (requests.data ?? []).filter((n) => {
    const p = n.participants[0]
    return p && p.organization_id === id && isOpen(n.status) && (p.status === 'invited' || p.status === 'countered')
  })
  const pending = (bookings.data ?? []).filter((b) => b.status === 'pending')
  const published = (offers.data ?? []).filter((l) => l.status === 'published').length
  const setup = [
    !org.stores.length && { to: '/business/offers', label: t('Ouvrir la boutique de ton entreprise') },
    offers.data && published === 0 && { to: '/business/offers', label: t('Publier ta première offre') },
    org.verification_status !== 'verified' && { to: '/supplier', label: t('Terminer la vérification de ton entreprise') },
  ].filter(Boolean) as { to: string; label: string }[]

  return (
    <>
      {setup.length > 0 && (
        <Section title={t('Pour commencer à vendre')}>
          <div className="list">
            {setup.map((s) => (
              <Link key={s.label} className="list-row" to={s.to}>
                <span className="list-icon amber"><Icon name="arrow" size={17} /></span><span className="list-copy"><b>{s.label}</b></span><Icon name="chevron" size={15} />
              </Link>
            ))}
          </div>
        </Section>
      )}
      <Section title={t('30 derniers jours')} action={<Link className="secondary-btn small-btn" to="/business/analytics">{t('Statistiques')}</Link>}>
        <Loaded state={figures}>{(a) => (
          <Stats items={[
            { label: t('Chiffre d’affaires'), value: perCurrency(a.current.revenue), note: t('avant : {value}', { value: perCurrency(a.previous.revenue) }), to: '/business/finance' },
            { label: t('Commandes'), value: a.current.orders, note: t('avant : {value}', { value: a.previous.orders }), to: '/business/orders' },
            { label: t('Clients'), value: a.current.customers, note: tn(a.current.returningCustomers, 'dont {n} fidèle', 'dont {n} fidèles'), to: '/business/customers' },
            { label: t('Offres publiées'), value: offers.data ? published : '…', to: '/business/offers' },
          ]} />
        )}</Loaded>
      </Section>
      <Section title={t('À faire')}>
        <Stats items={[
          { label: t('Commandes à traiter'), value: orders.data ? toHandle.length : '…', to: '/business/orders' },
          { label: t('Demandes de prix à répondre'), value: requests.data ? waiting.length : '…', to: '/supplier/requests' },
          { label: t('Réservations en attente'), value: bookings.data ? pending.length : '…', to: '/business/bookings' },
        ]} />
      </Section>
      <Section title={t('Dernières commandes')} action={<Link className="secondary-btn small-btn" to="/business/orders">{t('Tout voir')}</Link>}>
        <Loaded state={orders}>{(list) => !list.length ? <Empty icon="orders" title={t('Aucune commande reçue')}>{t('Les commandes de tes clients arrivent ici.')}</Empty> : (
          <div className="list">
            {list.slice(0, 5).map((o) => {
              const [label, tone] = statusLabel(ORDER_STATUSES, o.status)
              return <Row key={o.id} icon="orders" title={o.title || t('Commande')} detail={`${formatDateTime(o.created_at)} · ${formatMinor(o.total_minor, o.currency)}`} side={<Badge tone={tone}>{label}</Badge>} />
            })}
          </div>
        )}</Loaded>
      </Section>
    </>
  )
}

export function Dashboard() {
  return <BusinessPage title={t('Tableau de bord')} lede={t('L’activité de ton entreprise et ce qui attend ta réponse.')}>{(b) => (b.org.sells ? <Board {...b} /> : <Navigate to="/procurement" replace />)}</BusinessPage>
}
