import { useCallback, useEffect, useState } from 'react'
import { foodOrdersApi, type FoodOrder } from '@/api/foodOrders'
import { toApiError, type ApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { Badge, Empty, ErrorNote, Loading } from '@/ui/kit'
import { useAction } from '@/business/ui'
import { FOOD_STATUS } from '@/food/FoodOrderPage'

const time = (iso: string) => new Date(iso).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
const ACTIVE: FoodOrder['status'][] = ['awaiting_acceptance', 'preparing', 'ready']

function OrderCard({ order, action, reload }: { order: FoodOrder; action: ReturnType<typeof useAction>; reload: () => void }) {
  const [prep, setPrep] = useState('20')
  const [code, setCode] = useState('')
  const busy = !!action.busy
  const act = (what: Parameters<typeof foodOrdersApi.act>[1], body: Parameters<typeof foodOrdersApi.act>[2] = {}) =>
    void action.run(order.order_id, () => foodOrdersApi.act(order.order_id, what, body), reload)
  return (
    <li className={`food-ticket ${order.status}`}>
      <div className="food-meta">
        <strong>#{order.order_id.slice(0, 6).toUpperCase()}</strong>
        <Badge tone={order.status === 'awaiting_acceptance' ? 'amber' : order.status === 'ready' ? 'green' : 'blue'}>{t(FOOD_STATUS[order.status])}</Badge>
        <span>{time(order.created_at)}</span>
        <span>{order.mode === 'delivery' ? t('Livraison') : t('À emporter')}</span>
        <span>{formatMinor(order.total_minor, order.currency)}</span>
      </div>
      <p>{order.summary}</p>
      {order.note && <p className="food-tags">{order.note}</p>}
      {order.status === 'awaiting_acceptance' && (
        <div className="food-filters">
          {order.accept_deadline && <span>{t('Répondre avant {time}', { time: time(order.accept_deadline) })}</span>}
          <label>{t('Prête dans (min)')} <input type="number" min={1} max={240} value={prep} onChange={(e) => setPrep(e.target.value)} className="biz-search" style={{ width: 90, margin: 0 }} /></label>
          <button type="button" className="primary-btn" disabled={busy} onClick={() => act('accept', { prep_minutes: Number(prep) })}>{t('Accepter')}</button>
          <button type="button" className="secondary-btn" disabled={busy} onClick={() => { const reason = window.prompt(t('Pourquoi refuser ? Le client le lira et sera remboursé.'))?.trim(); if (reason) act('reject', { reason }) }}>{t('Refuser')}</button>
        </div>
      )}
      {order.status === 'preparing' && (
        <div className="food-filters">
          {order.ready_by && <span>{t('Prête vers {time}', { time: time(order.ready_by) })}</span>}
          <button type="button" className="primary-btn" disabled={busy} onClick={() => act('ready')}>{t('Commande prête')}</button>
        </div>
      )}
      {order.status === 'ready' && order.mode === 'pickup' && (
        <div className="food-filters">
          <input className="biz-search" style={{ width: 110, margin: 0 }} inputMode="numeric" maxLength={4} aria-label={t('Code du client')} placeholder={t('Code')} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} />
          <button type="button" className="primary-btn" disabled={busy || code.length !== 4} onClick={() => act('handover', { code })}>{t('Remise au client')}</button>
        </div>
      )}
      {order.status === 'ready' && order.mode === 'delivery' && <p>{t('Un livreur est appelé : suis-le dans « Livraisons ».')}</p>}
      {order.reason && <p className="food-tags">{order.reason}</p>}
    </li>
  )
}

/** The kitchen's board. It refreshes by itself, and the tab title counts what waits for an answer. */
export function RestaurantOrders({ storeId }: { storeId: string }) {
  const [orders, setOrders] = useState<FoodOrder[] | null>(null)
  const [error, setError] = useState<ApiError | null>(null)
  const action = useAction()
  const load = useCallback(async () => {
    try { setOrders((await foodOrdersApi.board(storeId)).orders); setError(null) } catch (err) { setError(toApiError(err)) }
  }, [storeId])
  useEffect(() => {
    void load()
    const timer = window.setInterval(() => void load(), 10_000)
    return () => window.clearInterval(timer)
  }, [load])
  const waiting = orders?.filter((o) => o.status === 'awaiting_acceptance').length ?? 0
  useEffect(() => {
    if (!waiting) return
    const before = document.title
    document.title = `(${waiting}) ${t('Nouvelle commande')}`
    return () => { document.title = before }
  }, [waiting])

  if (!orders) return error ? <ErrorNote error={error} onRetry={() => void load()} /> : <Loading />
  const active = orders.filter((o) => ACTIVE.includes(o.status))
  const past = orders.filter((o) => !ACTIVE.includes(o.status)).slice(0, 20)
  return (
    <>
      {error && <ErrorNote error={error} onRetry={() => void load()} />}
      {action.error && <ErrorNote error={action.error} />}
      {!active.length && <Empty icon="orders" title={t('Aucune commande en cours')}>{t('Les nouvelles commandes apparaissent ici toutes seules.')}</Empty>}
      <ul className="food-list">{[...active].reverse().map((o) => <OrderCard key={o.order_id} order={o} action={action} reload={() => void load()} />)}</ul>
      {past.length > 0 && <h2>{t('Terminées')}</h2>}
      <ul className="food-list">{past.map((o) => <OrderCard key={o.order_id} order={o} action={action} reload={() => void load()} />)}</ul>
    </>
  )
}
