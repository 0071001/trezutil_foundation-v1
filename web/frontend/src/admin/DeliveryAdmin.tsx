import { useState, type FormEvent } from 'react'
import { deliveryApi, type DeliveryZone } from '@/api/delivery'
import { toApiError, type ApiError } from '@/api/client'
import { t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Empty, Failed, Loading, PageHead, Panel, Status, Tabs } from '@/admin/ui'
import { formatMinor } from '@/lib/format'

/* Delivery, for the platform's staff: who may carry parcels (an approval each), and the zones and fees every seller
   without its own zones uses. */

type Tab = 'couriers' | 'zones'

function Couriers() {
  const list = useAsync(() => deliveryApi.adminCouriers(), [])
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState('')
  const decide = async (id: string, approved: boolean) => {
    setBusy(id)
    setError(null)
    try { await deliveryApi.approveCourier(id, approved); list.reload() } catch (err) { setError(toApiError(err)) } finally { setBusy('') }
  }
  if (list.loading) return <Loading />
  if (list.error) return <Failed error={list.error} onRetry={list.reload} />
  const rows = list.data ?? []
  return (
    <Panel title={t('Livreurs')} sub={t('Un livreur n’a accès aux courses qu’une fois approuvé.')} wide>
      {error && <Failed error={error} />}
      {!rows.length ? <Empty icon="users" title={t('Aucun livreur inscrit')} /> : (
        <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Nom')}</th><th>{t('Téléphone')}</th><th>{t('Véhicule')}</th><th>{t('Livraisons')}</th><th>{t('Statut')}</th><th /></tr></thead><tbody>
          {rows.map((c) => (
            <tr key={c.id}>
              <td>{c.name}{c.organization_id ? <small> · {t('entreprise')}</small> : null}</td><td>{c.phone}</td><td>{c.vehicle}</td><td>{c.deliveries_done}</td>
              <td><Status tone={c.approved ? 'good' : 'warn'}>{c.approved ? (c.online ? t('En ligne') : t('Approuvé')) : t('En attente')}</Status></td>
              <td><button type="button" className="cc-btn" disabled={busy === c.id} onClick={() => void decide(c.id, !c.approved)}>{c.approved ? t('Suspendre') : t('Approuver')}</button></td>
            </tr>
          ))}
        </tbody></table></div>
      )}
    </Panel>
  )
}

function ZoneForm({ zone, onDone, onCancel }: { zone: DeliveryZone | null; onDone: () => void; onCancel: () => void }) {
  const [name, setName] = useState(zone?.name ?? '')
  const [fee, setFee] = useState(zone ? String(zone.fee_minor / 100) : '')
  const [currency, setCurrency] = useState(zone?.currency ?? 'USD')
  const [active, setActive] = useState(zone?.active ?? true)
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const value = Number(fee.replace(',', '.'))
  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try { await deliveryApi.savePlatformZone({ id: zone?.id, name: name.trim(), fee_minor: Math.round(value * 100), currency, active, sort: zone?.sort ?? 0 }); onDone() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <form className="cc-form" onSubmit={(e) => void save(e)}>
      <label>{t('Zone')}<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
      <label>{t('Tarif')}<input inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} required /></label>
      <label>{t('Devise')}<select value={currency} onChange={(e) => setCurrency(e.target.value)}><option>USD</option><option>CDF</option></select></label>
      <label><input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} /> {t('Active')}</label>
      {error && <Failed error={error} />}
      <div><button type="button" className="cc-btn" onClick={onCancel}>{t('Annuler')}</button> <button type="submit" className="cc-btn primary" disabled={busy || !name.trim() || fee === '' || !(value >= 0)}>{t('Enregistrer')}</button></div>
    </form>
  )
}

function Zones() {
  const list = useAsync(() => deliveryApi.platformZones(), [])
  const [editing, setEditing] = useState<DeliveryZone | 'new' | null>(null)
  if (list.loading) return <Loading />
  if (list.error) return <Failed error={list.error} onRetry={list.reload} />
  const rows = list.data ?? []
  return (
    <Panel title={t('Zones et tarifs de la plateforme')} sub={t('S’appliquent aux vendeurs qui n’ont pas défini leurs propres zones.')} wide action={<button type="button" className="cc-btn" onClick={() => setEditing('new')}>{t('Ajouter une zone')}</button>}>
      {editing && <ZoneForm zone={editing === 'new' ? null : editing} onCancel={() => setEditing(null)} onDone={() => { setEditing(null); list.reload() }} />}
      {!rows.length ? <Empty icon="globe" title={t('Aucune zone')}>{t('Sans zone, aucun vendeur ne peut proposer la livraison. Ajoute au moins une commune.')}</Empty> : (
        <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Zone')}</th><th>{t('Tarif')}</th><th>{t('Statut')}</th><th /></tr></thead><tbody>
          {rows.map((z) => (
            <tr key={z.id}><td>{z.name}</td><td>{formatMinor(z.fee_minor, z.currency)}</td><td><Status tone={z.active ? 'good' : 'neutral'}>{z.active ? t('Active') : t('Désactivée')}</Status></td>
              <td><button type="button" className="cc-btn" onClick={() => setEditing(z)}>{t('Modifier')}</button></td></tr>
          ))}
        </tbody></table></div>
      )}
    </Panel>
  )
}

export function DeliveryAdmin() {
  const [tab, setTab] = useState<Tab>('couriers')
  return (
    <>
      <PageHead eyebrow={t('Opérations')} title={t('Livraison')} description={t('Approuve les livreurs et fixe les zones et les tarifs de livraison.')} />
      <Tabs value={tab} onChange={setTab} options={[{ id: 'couriers', label: t('Livreurs') }, { id: 'zones', label: t('Zones et tarifs') }]} />
      {tab === 'couriers' ? <Couriers /> : <Zones />}
    </>
  )
}
