import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { deliveryApi, type DeliveryZone } from '@/api/delivery'
import { toApiError, type ApiError } from '@/api/client'
import type { OrderSummary } from '@/api/commerce'
import { formatDateTime, formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/lib/session'
import { Badge, ErrorNote, Loading } from '@/ui/kit'

/*
 * The delivery of an order, in two moments. Before payment: pick-up or delivery (zone, address with a landmark,
 * the person who receives); the fee is added to the order. After: where the parcel is, who carries it, the code to
 * give at handover, and the live map.
 */

const DONE = ['delivered', 'cancelled']

function Chooser({ order, zones, onDone }: { order: OrderSummary; zones: DeliveryZone[]; onDone: () => void }) {
  const { user } = useSession()
  const usable = zones.filter((z) => z.currency === order.currency)
  const [mode, setMode] = useState<'pickup' | 'delivery'>('pickup')
  const [zoneId, setZoneId] = useState(usable[0]?.id ?? '')
  const [address, setAddress] = useState('')
  const [name, setName] = useState(user?.display_name && user.display_name !== 'Trezutil user' ? user.display_name : '')
  const [phone, setPhone] = useState(user?.phone ?? '')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const zone = usable.find((z) => z.id === zoneId)

  if (usable.length === 0) return null

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (mode === 'pickup') return
    setBusy(true)
    setError(null)
    try {
      await deliveryApi.attach(order.id, { zone_id: zoneId, address: address.trim(), receiver_name: name.trim(), receiver_phone: phone.trim(), note: note.trim() })
      onDone()
    } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }

  return (
    <section className="biz-form" aria-label={t('Livraison')}>
      <h3 className="memory-heading">{t('Comment recevoir ta commande ?')}</h3>
      <div className="seg-row" role="radiogroup">
        <label><input type="radio" name="mode" checked={mode === 'pickup'} onChange={() => setMode('pickup')} /> {t('Retrait chez le vendeur')}</label>
        <label><input type="radio" name="mode" checked={mode === 'delivery'} onChange={() => setMode('delivery')} /> {t('Livraison')}</label>
      </div>
      {mode === 'delivery' && (
        <form className="form-grid" onSubmit={(e) => void submit(e)}>
          <label className="full">{t('Zone')}
            <select value={zoneId} onChange={(e) => setZoneId(e.target.value)}>
              {usable.map((z) => <option key={z.id} value={z.id}>{z.name} — {formatMinor(z.fee_minor, z.currency)}</option>)}
            </select>
          </label>
          <label className="full">{t('Adresse avec un repère')}
            <textarea value={address} rows={2} maxLength={300} onChange={(e) => setAddress(e.target.value)} placeholder={t('Avenue du Commerce 12, près de la pharmacie')} required />
          </label>
          <label>{t('Nom de la personne qui reçoit')}<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
          <label>{t('Son téléphone')}<input inputMode="tel" value={phone} maxLength={32} onChange={(e) => setPhone(e.target.value)} required /></label>
          <label className="full">{t('Précision pour le livreur (facultatif)')}<input value={note} maxLength={300} onChange={(e) => setNote(e.target.value)} /></label>
          {error && <div className="full"><ErrorNote error={error} /></div>}
          <div className="full biz-actions">
            <button type="submit" className="primary-btn" disabled={busy || !zone || address.trim().length < 5 || !name.trim() || phone.trim().length < 6}>
              {zone ? t('Ajouter la livraison ({fee})', { fee: formatMinor(zone.fee_minor, zone.currency) }) : t('Ajouter la livraison')}
            </button>
          </div>
        </form>
      )}
      {mode === 'pickup' && <p className="track-note">{t('Tu récupères ta commande chez le vendeur, sans frais de livraison.')}</p>}
    </section>
  )
}

function Tracker({ orderId }: { orderId: string }) {
  const d = useAsync(() => deliveryApi.forOrder(orderId), [orderId])
  if (d.loading) return <Loading />
  if (d.error) return <ErrorNote error={d.error} onRetry={d.reload} />
  const del = d.data
  if (!del) return null
  const active = !DONE.includes(del.status.toLowerCase())
  return (
    <section className="biz-form" aria-label={t('Suivi de la livraison')}>
      <h3 className="memory-heading">{t('Livraison')} <Badge tone={del.status === 'DELIVERED' ? 'green' : del.status === 'FAILED' || del.status === 'CANCELLED' ? 'red' : 'blue'}>{del.label}</Badge></h3>
      <p className="track-note">{del.zone} — {del.address}</p>
      {del.carrier_name && <p>{t('Livreur')} : <b>{del.carrier_name}</b>{del.carrier_phone && <> · <a href={`tel:${del.carrier_phone}`}>{del.carrier_phone}</a></>}</p>}
      {del.handover_code && active && (
        <div className="biz-stat"><span>{t('Code de remise')}</span><strong>{del.handover_code}</strong><small>{t('À donner uniquement quand tu reçois le colis.')}</small></div>
      )}
      {del.failure_reason && <p className="track-warn">{del.failure_reason}</p>}
      {del.track_token && active && <p><Link className="primary-btn small-btn" to={`/suivi/${del.track_token}`}>{t('Suivre en direct sur la carte')}</Link></p>}
      {del.events.length > 0 && (
        <ol className="track-note">
          {del.events.map((e, i) => <li key={i}>{formatDateTime(e.at)} — {e.label}{e.note ? ` (${e.note})` : ''}</li>)}
        </ol>
      )}
    </section>
  )
}

/** The delivery part of an order page. */
export function DeliveryPanel({ order, onChanged }: { order: OrderSummary; onChanged: () => void }) {
  const unpaid = order.status === 'pending_payment' || order.status === 'draft'
  const hasFee = order.items.some((i) => i.listing_id.startsWith('delivery:'))
  const options = useAsync(() => deliveryApi.options(order.organization_id), [order.organization_id, order.id], unpaid && !hasFee && !!order.organization_id)
  if (hasFee || !unpaid) return <Tracker orderId={order.id} />
  if (options.loading || !options.data?.offers) return null
  return <Chooser order={order} zones={options.data.zones} onDone={onChanged} />
}
