import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { foodOrdersApi, type FoodOrder } from '@/api/foodOrders'
import { toApiError, type ApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { t, tx } from '@/lib/i18n'
import { ErrorNote, Loading } from '@/ui/kit'

export const FOOD_STATUS: Record<FoodOrder['status'], string> = {
  awaiting_payment: tx('En attente de ton paiement'), awaiting_acceptance: tx('Envoyée au restaurant, en attente de sa réponse'),
  accepted: tx('Acceptée'), preparing: tx('En préparation'), ready: tx('Prête'), completed: tx('Terminée, bon appétit !'),
  rejected: tx('Refusée par le restaurant'), expired: tx('Le restaurant n’a pas répondu'), cancelled: tx('Annulée'),
}
const OVER: FoodOrder['status'][] = ['completed', 'rejected', 'expired', 'cancelled']

/** What happens to the money of an order that will not be served. */
export function refundLabel(state: FoodOrder['refund_state']): string {
  if (state === 'requested') return t('Ton remboursement est en cours.')
  if (state === 'done') return t('Tu as été remboursé.')
  if (state === 'failed') return t('Le remboursement demande une vérification : contacte-nous.')
  return ''
}

/** One food order, followed until it is over: it asks the server again every few seconds. */
export function FoodOrderPage() {
  const { orderId = '' } = useParams()
  const [order, setOrder] = useState<FoodOrder | null>(null)
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const load = useCallback(async () => {
    try { setOrder(await foodOrdersApi.get(orderId)); setError(null) } catch (err) { setError(toApiError(err)) }
  }, [orderId])
  const over = order ? OVER.includes(order.status) : false
  useEffect(() => {
    void load()
    if (over) return
    const timer = window.setInterval(() => void load(), 8000)
    return () => window.clearInterval(timer)
  }, [load, over])

  if (!order) return <div className="page">{error ? <ErrorNote error={error} onRetry={() => void load()} /> : <Loading />}</div>
  const cancellable = order.status === 'awaiting_payment' || order.status === 'awaiting_acceptance'
  const cancel = async () => {
    if (!window.confirm(t('Annuler cette commande ?'))) return
    setBusy(true)
    try { setOrder(await foodOrdersApi.cancel(order.order_id)) } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <div className="page food-page">
      <header className="page-head">
        <h1>{order.restaurant}</h1>
        <p role="status" aria-live="polite"><strong>{t(FOOD_STATUS[order.status])}</strong></p>
      </header>
      {order.status === 'awaiting_payment' && <p><Link className="primary-btn" to={`/purchases/${order.order_id}`}>{t('Payer {amount}', { amount: formatMinor(order.total_minor, order.currency) })}</Link></p>}
      {order.ready_by && order.status === 'preparing' && <p>{t('Prête vers {time}', { time: new Date(order.ready_by).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' }) })}</p>}
      {order.pickup_code && <p className="food-code">{t('Code à montrer au restaurant :')} <strong>{order.pickup_code}</strong></p>}
      {order.mode === 'delivery' && !OVER.includes(order.status) && order.status !== 'awaiting_payment' && <p><Link to={`/purchases/${order.order_id}`}>{t('Suivre la livraison et voir le code de remise')}</Link></p>}
      {order.reason && <p>{t('Motif : {reason}', { reason: order.reason })}</p>}
      {order.refund_state && <p>{refundLabel(order.refund_state)}</p>}
      <p>{order.summary}</p>
      {order.note && <p>{order.note}</p>}
      <p><strong>{formatMinor(order.total_minor, order.currency)}</strong> · {order.mode === 'delivery' ? t('Livraison') : t('À emporter')}</p>
      {error && <ErrorNote error={error} />}
      <div className="food-filters">
        {cancellable && <button type="button" className="secondary-btn" disabled={busy} onClick={() => void cancel()}>{t('Annuler la commande')}</button>}
        <Link className="secondary-btn" to={`/food/${order.store_id}`}>{t('Voir le menu')}</Link>
      </div>
    </div>
  )
}
