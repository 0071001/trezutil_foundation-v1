import { useState } from 'react'
import { consoleApi, FULFILMENT_NEXT, FULFILMENT_STOP, type Fulfilment } from '@/api/console'
import { reservationsApi } from '@/api/commerce'
import { sellerApi, type OrderStep } from '@/api/seller'
import { formatDateTime, formatMinor } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty, ErrorNote } from '@/ui/kit'
import { BusinessPage, Loaded, ORDER_STATUSES, Pager, Row, Tabs, statusLabel, useAction, type Business, type StatusMap } from '@/business/ui'
import { t, tn, tx } from '@/lib/i18n'

/* What a business sells: the orders it receives, its bookings, and what it has to deliver. */

/** The step a paid order waits for from the seller, with the words of its button. */
export function nextStep(status: string): [OrderStep, string] | null {
  switch (status) {
    case 'paid': return ['confirm', tx('Confirmer')]
    case 'confirmed': return ['process', tx('Préparer')]
    case 'processing': return ['ready', tx('Marquer prête')]
    case 'ready_for_fulfillment': return ['fulfil', tx('Marquer livrée')]
    case 'fulfilled': return ['complete', tx('Clôturer')]
  }
  return null
}

type OrderTab = 'todo' | 'unpaid' | 'done' | 'closed' | 'all'
const IN_TAB: Record<OrderTab, (s: string) => boolean> = {
  todo: (s) => !!nextStep(s),
  unpaid: (s) => s === 'draft' || s === 'pending_payment',
  done: (s) => s === 'completed',
  closed: (s) => ['cancelled', 'refunded', 'expired', 'disputed'].includes(s),
  all: () => true,
}

function OrderList({ org, manager }: Business) {
  const id = org.organization_id
  const orders = useAsync(() => sellerApi.incomingOrders(id), [id])
  const [tab, setTab] = useState<OrderTab>('todo')
  const action = useAction()
  return (
    <Loaded state={orders}>{(list) => {
      const count = (k: OrderTab) => list.filter((o) => IN_TAB[k](o.status)).length
      const shown = list.filter((o) => IN_TAB[tab](o.status))
      return (
        <>
          <Tabs value={tab} onChange={setTab} options={[
            { id: 'todo', label: t('À traiter'), count: count('todo') }, { id: 'unpaid', label: t('Non payées'), count: count('unpaid') },
            { id: 'done', label: t('Terminées') }, { id: 'closed', label: t('Closes') }, { id: 'all', label: t('Toutes') },
          ]} />
          {action.error && <ErrorNote error={action.error} />}
          {!shown.length ? <Empty icon="orders" title={t('Aucune commande ici')}>{t('Une commande passe à « À traiter » dès que son paiement est confirmé.')}</Empty> : (
            <div className="list">
              {shown.map((o) => {
                const [label, tone] = statusLabel(ORDER_STATUSES, o.status)
                const step = nextStep(o.status)
                return (
                  <Row key={o.id} icon="orders" title={<>{o.quantity > 1 ? `${o.quantity} × ` : ''}{o.title || t('Commande')}{o.items.length > 1 ? ` ${tn(o.items.length - 1, 'et {n} autre', 'et {n} autres')}` : ''}</>}
                    detail={`${formatDateTime(o.created_at)} · ${formatMinor(o.total_minor, o.currency)} · ${t('réf. {ref}', { ref: o.id.slice(0, 8) })}`} side={<Badge tone={tone}>{label}</Badge>}>
                    {manager && step && (
                      <button type="button" className="primary-btn small-btn" disabled={!!action.busy} aria-busy={action.busy === o.id}
                        onClick={() => void action.run(o.id, () => sellerApi.advanceOrder(o.id, step[0]), orders.reload)}>{t(step[1])}</button>
                    )}
                  </Row>
                )
              })}
            </div>
          )}
        </>
      )
    }}</Loaded>
  )
}

export function BusinessOrders() {
  return <BusinessPage title={t('Commandes clients')} lede={t('Les commandes reçues par ton entreprise, de la confirmation à la livraison.')}>{(b) => <OrderList {...b} />}</BusinessPage>
}

const BOOKING_STATUSES: StatusMap = {
  pending: [tx('En attente'), 'amber'], confirmed: [tx('Confirmée'), 'blue'], completed: [tx('Terminée'), 'green'], cancelled: [tx('Annulée'), 'red'],
}

function BookingList({ org, manager }: Business) {
  const id = org.organization_id
  const bookings = useAsync(() => sellerApi.incomingReservations(id), [id])
  const action = useAction()
  return (
    <Loaded state={bookings}>{(list) => !list.length ? <Empty icon="calendar" title={t('Aucune réservation reçue')}>{t('Les réservations faites sur tes offres arrivent ici.')}</Empty> : (
      <>
        {action.error && <ErrorNote error={action.error} />}
        <div className="list">
          {list.map((b) => {
            const [label, tone] = statusLabel(BOOKING_STATUSES, b.status)
            return (
              <Row key={b.id} icon="calendar" title={formatDateTime(b.start_at)}
                detail={[b.end_at ? t('jusqu’au {date}', { date: formatDateTime(b.end_at) }) : '', b.party_size ? tn(b.party_size, '{n} personne', '{n} personnes') : '', b.total_minor ? formatMinor(b.total_minor, b.currency) : '', t('réf. {ref}', { ref: b.id.slice(0, 8) })].filter(Boolean).join(' · ')}
                side={<Badge tone={tone}>{label}</Badge>}>
                {manager && (b.status === 'pending' || b.status === 'confirmed') && (
                  <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
                    onClick={() => { if (window.confirm(t('Annuler cette réservation ? Le client en sera informé.'))) void action.run(b.id, () => reservationsApi.cancel(b.id), bookings.reload) }}>{t('Annuler')}</button>
                )}
              </Row>
            )
          })}
        </div>
      </>
    )}</Loaded>
  )
}

export function BusinessBookings() {
  return <BusinessPage title={t('Réservations reçues')} lede={t('Ce que tes clients ont réservé auprès de ton entreprise.')}>{(b) => <BookingList {...b} />}</BusinessPage>
}

const FULFILMENT_STATUSES: StatusMap = {
  PENDING: [tx('À prendre en charge'), 'amber'], ACCEPTED: [tx('Acceptée'), 'blue'], IN_PROGRESS: [tx('En cours'), 'blue'], READY: [tx('Prête'), 'blue'],
  COMPLETED: [tx('Terminée'), 'green'], CANCELLED: [tx('Annulée'), 'red'], FAILED: [tx('Échouée'), 'red'],
}
const NEXT_LABEL: Record<string, string> = { ACCEPTED: tx('Accepter'), IN_PROGRESS: tx('Démarrer'), READY: tx('Marquer prête'), COMPLETED: tx('Terminer') }

function DeliveryRow({ f, org, manager, action, reload }: { f: Fulfilment; org: string; manager: boolean; action: ReturnType<typeof useAction>; reload: () => void }) {
  const [label, tone] = statusLabel(FULFILMENT_STATUSES, f.status)
  const next = FULFILMENT_NEXT[f.status]
  const stop = FULFILMENT_STOP[f.status]
  return (
    <Row icon="truck" title={f.title || f.reference}
      detail={[f.customerName, f.trackingRef ? t('suivi : {ref}', { ref: f.trackingRef }) : '', f.assignedName ? t('pris en charge par {name}', { name: f.assignedName }) : ''].filter(Boolean).join(' · ')}
      side={<Badge tone={tone}>{label}</Badge>}>
      {manager && next && (
        <button type="button" className="primary-btn small-btn" disabled={!!action.busy} onClick={() => void action.run(f.id, () => consoleApi.fulfilmentStep(org, f.id, next), reload)}>{t(NEXT_LABEL[next] ?? next)}</button>
      )}
      {manager && !f.assignedTo && stop && (
        <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => void action.run(f.id, () => consoleApi.takeFulfilment(org, f.id), reload)}>{t('Je m’en charge')}</button>
      )}
      {manager && stop && (
        <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
          onClick={() => { const ref = window.prompt(t('Référence de suivi'), f.trackingRef); if (ref?.trim()) void action.run(f.id, () => consoleApi.trackFulfilment(org, f.id, ref.trim()), reload) }}>{t('Suivi')}</button>
      )}
      {manager && stop && (
        <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
          onClick={() => { if (window.confirm(t('Arrêter cette livraison ?'))) void action.run(f.id, () => consoleApi.fulfilmentStep(org, f.id, stop), reload) }}>{t('Arrêter')}</button>
      )}
    </Row>
  )
}

function DeliveryList({ org, manager }: Business) {
  const id = org.organization_id
  const [page, setPage] = useState(1)
  const list = useAsync(() => consoleApi.fulfilments(id, { page }), [id, page])
  const action = useAction()
  return (
    <Loaded state={list}>{(data) => !data.items.length ? <Empty icon="truck" title={t('Aucune livraison')}>{t('Les livraisons, retraits et rendez-vous de tes commandes apparaissent ici.')}</Empty> : (
      <>
        {action.error && <ErrorNote error={action.error} />}
        <div className="list">{data.items.map((f) => <DeliveryRow key={f.id} f={f} org={id} manager={manager} action={action} reload={list.reload} />)}</div>
        <Pager page={data.page} pageSize={data.pageSize} total={data.total} onPage={setPage} />
      </>
    )}</Loaded>
  )
}

export function BusinessDeliveries() {
  return <BusinessPage title={t('Livraisons')} lede={t('Ce que ton entreprise doit remettre : livraisons, retraits et rendez-vous.')}>{(b) => <DeliveryList {...b} />}</BusinessPage>
}
