import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { deliveryApi, type BoardItem, type Courier, type Delivery } from '@/api/delivery'
import { toApiError, type ApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/lib/session'
import { Badge, Empty, ErrorNote, Loading } from '@/ui/kit'

/*
 * The courier's space: sign up (an admin approves), go online, see what waits in your zones, take it, carry it,
 * hand it over with the buyer's code. The same steps exist on WhatsApp; this page is for people who prefer a screen.
 */

function Signup({ onDone }: { onDone: () => void }) {
  const { user } = useSession()
  const zones = useAsync(() => deliveryApi.platformZones(), [])
  const [name, setName] = useState(user?.display_name && user.display_name !== 'Trezutil user' ? user.display_name : '')
  const [phone, setPhone] = useState(user?.phone ?? '')
  const [vehicle, setVehicle] = useState('MOTORBIKE')
  const [zoneIds, setZoneIds] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try { await deliveryApi.registerCourier({ name: name.trim(), phone: phone.trim(), vehicle, zone_ids: zoneIds }); onDone() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <form className="form-grid biz-form" onSubmit={(e) => void submit(e)}>
      <label>{t('Ton nom')}<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
      <label>{t('Téléphone WhatsApp')}<input inputMode="tel" value={phone} maxLength={32} onChange={(e) => setPhone(e.target.value)} required /></label>
      <label>{t('Véhicule')}<select value={vehicle} onChange={(e) => setVehicle(e.target.value)}><option value="MOTORBIKE">{t('Moto')}</option><option value="BICYCLE">{t('Vélo')}</option><option value="CAR">{t('Voiture')}</option></select></label>
      <fieldset className="full" style={{ border: 0, padding: 0 }}>
        <legend>{t('Zones où tu livres')}</legend>
        {(zones.data ?? []).filter((z) => z.active).map((z) => (
          <label key={z.id} style={{ display: 'inline-flex', gap: 6, marginRight: 14 }}>
            <input type="checkbox" checked={zoneIds.includes(z.id)} onChange={(e) => setZoneIds((cur) => e.target.checked ? [...cur, z.id] : cur.filter((x) => x !== z.id))} />{z.name}
          </label>
        ))}
      </fieldset>
      {error && <div className="full"><ErrorNote error={error} /></div>}
      <div className="full biz-actions"><button type="submit" className="primary-btn" disabled={busy || !name.trim() || phone.trim().length < 6 || zoneIds.length === 0}>{t('Devenir livreur')}</button></div>
    </form>
  )
}

function Job({ d, reload }: { d: Delivery; reload: () => void }) {
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const go = async (step: Parameters<typeof deliveryApi.courierStep>[1], body: Record<string, string> = {}) => {
    setBusy(true)
    setError(null)
    try { await deliveryApi.courierStep(d.id, step, body); reload() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <div className="biz-form">
      <div className="biz-section-head"><b>{d.zone}</b><Badge tone="blue">{d.label}</Badge></div>
      <p>{d.address}</p>
      <p className="track-note">{d.receiver_name} · <a href={`tel:${d.receiver_phone}`}>{d.receiver_phone}</a>{d.note ? ` · ${d.note}` : ''}</p>
      <p className="track-note">{t('Ton gain')} : {formatMinor(d.courier_payout_minor, d.currency)}</p>
      {error && <ErrorNote error={error} />}
      <div className="biz-actions">
        {d.status === 'ASSIGNED' && <button type="button" className="primary-btn" disabled={busy} onClick={() => void go('pickup')}>{t('J’ai le colis, je pars')}</button>}
        {d.status === 'ASSIGNED' && <button type="button" className="secondary-btn" disabled={busy} onClick={() => void go('release')}>{t('Rendre la course')}</button>}
        {d.status === 'IN_TRANSIT' && (
          <>
            <input className="biz-search" style={{ width: 120, margin: 0 }} inputMode="numeric" maxLength={4} placeholder={t('Code')} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} aria-label={t('Code de l’acheteur')} />
            <button type="button" className="primary-btn" disabled={busy || code.length !== 4} onClick={() => void go('confirm', { code })}>{t('Remis')}</button>
            <button type="button" className="secondary-btn" disabled={busy} onClick={() => { const r = window.prompt(t('Pourquoi la remise a échoué ?'))?.trim(); if (r) void go('missed', { reason: r }) }}>{t('Manquée')}</button>
          </>
        )}
        {d.track_token && <Link className="secondary-btn" to={`/suivi/${d.track_token}`}>{t('Carte et position')}</Link>}
      </div>
    </div>
  )
}

function Space({ me, reloadMe }: { me: Courier; reloadMe: () => void }) {
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const active = useAsync(() => deliveryApi.myDeliveries(true), [me.id, me.online])
  const board = useAsync(() => deliveryApi.board(), [me.id, me.online], me.approved && me.online)
  // What waits on the board changes while the page is open.
  useEffect(() => {
    if (!me.online) return
    const timer = window.setInterval(() => { board.reload(); active.reload() }, 10000)
    return () => window.clearInterval(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [me.online])
  const toggle = async () => {
    setBusy(true)
    setError(null)
    try { await deliveryApi.setOnline(!me.online); reloadMe() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  const take = async (b: BoardItem) => {
    setError(null)
    try { await deliveryApi.courierStep(b.id, 'claim'); board.reload(); active.reload() } catch (err) { setError(toApiError(err)); board.reload() }
  }
  return (
    <>
      <div className="biz-form biz-section-head">
        <div><b>{me.name}</b><br /><small>{me.approved ? t('{n} livraisons faites', { n: me.deliveries_done }) : t('En attente de validation par Trezutil')}</small></div>
        <button type="button" className={me.online ? 'secondary-btn' : 'primary-btn'} disabled={busy || !me.approved} onClick={() => void toggle()}>{me.online ? t('Passer hors ligne') : t('Passer en ligne')}</button>
      </div>
      {error && <ErrorNote error={error} />}
      {(active.data ?? []).map((d) => <Job key={d.id} d={d} reload={() => { active.reload(); board.reload() }} />)}
      {me.approved && me.online && (
        <>
          <h3 className="memory-heading">{t('Courses disponibles')}</h3>
          {board.loading && !board.data ? <Loading /> : !(board.data ?? []).length
            ? <Empty icon="truck" title={t('Aucune course pour le moment')}>{t('Tu seras prévenu sur WhatsApp dès qu’il y en a une dans tes zones.')}</Empty>
            : <div className="list">{board.data!.map((b) => (
              <div className="list-row biz-row" key={b.id}>
                <span className="list-copy"><b>{b.zone}</b><small>{t('Ton gain')} : {formatMinor(b.payout_minor, b.currency)}</small></span>
                <span className="biz-actions"><button type="button" className="primary-btn small-btn" onClick={() => void take(b)}>{t('Prendre')}</button></span>
              </div>
            ))}</div>}
        </>
      )}
    </>
  )
}

export function CourierPage() {
  const { signedIn } = useSession()
  const me = useAsync(() => deliveryApi.me(), [signedIn], signedIn)
  useEffect(() => { document.title = `${t('Livreur')} — Trezutil` }, [])
  return (
    <div className="settings-page biz-page">
      <div className="settings-header page-head"><div><p className="eyebrow">{t('ESPACE LIVREUR')}</p><h1>{t('Livrer avec Trezutil')}</h1><p>{t('Prends des courses près de toi et gagne un tarif fixe par livraison.')}</p></div></div>
      <div className="page-body">
        {!signedIn ? <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to="/login?returnTo=%2Fcourier">{t('Se connecter')}</Link>}>{t('L’espace livreur est lié à ton compte.')}</Empty>
          : me.loading ? <Loading /> : me.error ? <ErrorNote error={me.error} onRetry={me.reload} />
            : me.data ? <Space me={me.data} reloadMe={me.reload} /> : <Signup onDone={me.reload} />}
      </div>
    </div>
  )
}
