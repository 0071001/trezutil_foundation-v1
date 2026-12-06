import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { deliveryApi, type Delivery, type DeliveryZone } from '@/api/delivery'
import { formatDateTime, formatMinor } from '@/lib/format'
import { t, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty, ErrorNote } from '@/ui/kit'
import { BusinessPage, Loaded, Row, Section, Tabs, statusLabel, useAction, type Business, type StatusMap } from '@/business/ui'
import { DeliveryList } from '@/business/Sales'

/*
 * The seller's deliveries: one button per step (prepare, ready, who carries it, handed over with the buyer's code),
 * the delivery settings with its own zones and fees, and the way to become a delivery company with its own couriers.
 */

const STATUSES: StatusMap = {
  PLACED: [tx('Commande reçue'), 'amber'], PREPARING: [tx('En préparation'), 'blue'], READY: [tx('Prête à partir'), 'blue'],
  SEEKING_COURIER: [tx('Recherche d’un livreur'), 'amber'], ASSIGNED: [tx('Livreur trouvé'), 'blue'], IN_TRANSIT: [tx('En route'), 'blue'],
  DELIVERED: [tx('Livrée'), 'green'], FAILED: [tx('Livraison manquée'), 'red'], CANCELLED: [tx('Annulée'), 'red'],
}

type Tab = 'todo' | 'road' | 'done' | 'settings' | 'other'
const TODO = ['PLACED', 'PREPARING', 'READY', 'SEEKING_COURIER', 'FAILED']
const ROAD = ['ASSIGNED', 'IN_TRANSIT']
const DONE = ['DELIVERED', 'CANCELLED']

function Row1({ d, action, reload, courierAllowed, selfAllowed }: { d: Delivery; action: ReturnType<typeof useAction>; reload: () => void; courierAllowed: boolean; selfAllowed: boolean }) {
  const [label, tone] = statusLabel(STATUSES, d.status)
  const [code, setCode] = useState('')
  const busy = !!action.busy
  const go = (step: Parameters<typeof deliveryApi.step>[1], body: Record<string, string> = {}) => void action.run(d.id, () => deliveryApi.step(d.id, step, body), reload)
  const detail = [d.zone, d.address, d.receiver_name && `${d.receiver_name} ${d.receiver_phone}`.trim(), d.carrier_name && t('par {name}', { name: d.carrier_name })].filter(Boolean).join(' · ')
  return (
    <Row icon="truck" title={`${d.zone} — ${formatMinor(d.fee_minor, d.currency)}`} detail={`${detail} · ${formatDateTime(d.created_at)}`} side={<Badge tone={tone}>{label}</Badge>}>
      {d.status === 'PLACED' && <button type="button" className="primary-btn small-btn" disabled={busy} onClick={() => go('prepare')}>{t('Commencer la préparation')}</button>}
      {d.status === 'PREPARING' && <button type="button" className="primary-btn small-btn" disabled={busy} onClick={() => go('ready')}>{t('Marquer prête')}</button>}
      {d.status === 'READY' && selfAllowed && (
        <button type="button" className="primary-btn small-btn" disabled={busy} onClick={() => {
          const name = window.prompt(t('Qui livre ? (nom)'))?.trim()
          const phone = name ? window.prompt(t('Son téléphone'))?.trim() : ''
          if (name && phone) go('self', { carrier_name: name, carrier_phone: phone })
        }}>{t('Je livre moi-même')}</button>
      )}
      {d.status === 'READY' && courierAllowed && <button type="button" className="secondary-btn small-btn" disabled={busy} onClick={() => go('ask-courier')}>{t('Demander un livreur')}</button>}
      {d.status === 'SEEKING_COURIER' && <button type="button" className="secondary-btn small-btn" disabled={busy} onClick={() => go('withdraw')}>{t('Retirer la demande')}</button>}
      {d.status === 'IN_TRANSIT' && d.carrier === 'SELLER' && (
        <>
          <input className="biz-search" style={{ width: 110, margin: 0 }} inputMode="numeric" maxLength={4} placeholder={t('Code')} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} aria-label={t('Code de l’acheteur')} />
          <button type="button" className="primary-btn small-btn" disabled={busy || code.length !== 4} onClick={() => go('deliver', { code })}>{t('Remis')}</button>
          <button type="button" className="secondary-btn small-btn" disabled={busy} onClick={() => { const r = window.prompt(t('Pourquoi la remise a échoué ?'))?.trim(); if (r) go('fail', { reason: r }) }}>{t('Manquée')}</button>
          {d.track_token && <Link className="secondary-btn small-btn" to={`/suivi/${d.track_token}`}>{t('Carte')}</Link>}
        </>
      )}
      {d.status === 'FAILED' && <button type="button" className="primary-btn small-btn" disabled={busy} onClick={() => go('retry')}>{t('Renvoyer')}</button>}
      {['PLACED', 'PREPARING', 'READY', 'SEEKING_COURIER', 'ASSIGNED', 'FAILED'].includes(d.status) && (
        <button type="button" className="secondary-btn small-btn" disabled={busy} onClick={() => { const r = window.prompt(t('Raison de l’annulation')); if (r?.trim()) go('cancel', { reason: r.trim() }) }}>{t('Annuler')}</button>
      )}
    </Row>
  )
}

function Settings({ org, manager, reload }: Business) {
  const id = org.organization_id
  const settings = useAsync(() => deliveryApi.settings(id), [id])
  const zones = useAsync(() => deliveryApi.zones(id), [id])
  const action = useAction()
  const [editing, setEditing] = useState<DeliveryZone | 'new' | null>(null)
  return (
    <>
      {action.error && <ErrorNote error={action.error} />}
      <Section title={t('Ce que tu proposes')}>
        <Loaded state={settings}>{(s) => (
          <div className="biz-form">
            {([['offers', t('Je propose la livraison à mes clients')], ['self_delivery', t('Je peux livrer moi-même')], ['courier_allowed', t('J’accepte les livreurs Trezutil')]] as const).map(([key, label]) => (
              <label key={key} style={{ display: 'flex', gap: 10, alignItems: 'center', margin: '6px 0' }}>
                <input type="checkbox" checked={s[key]} disabled={!manager || !!action.busy} onChange={(e) => void action.run('settings', () => deliveryApi.saveSettings(id, { ...s, [key]: e.target.checked }), settings.reload)} />
                {label}
              </label>
            ))}
          </div>
        )}</Loaded>
      </Section>
      <Section title={t('Mes zones et mes tarifs')} action={manager && <button type="button" className="secondary-btn small-btn" onClick={() => setEditing('new')}>{t('Ajouter une zone')}</button>}>
        <p className="track-note">{t('Sans zone à toi, les zones de Trezutil s’appliquent. Dès que tu en ajoutes une, seules les tiennes sont proposées.')}</p>
        {editing && <ZoneForm org={id} zone={editing === 'new' ? null : editing} action={action} onDone={() => { setEditing(null); zones.reload() }} onCancel={() => setEditing(null)} />}
        <Loaded state={zones}>{(list) => !list.length ? <Empty icon="truck" title={t('Aucune zone à toi')}>{t('Les zones de Trezutil s’appliquent.')}</Empty> : (
          <div className="list">
            {list.map((z) => (
              <Row key={z.id} icon="truck" title={z.name} detail={formatMinor(z.fee_minor, z.currency)} side={<Badge tone={z.active ? 'green' : 'neutral'}>{z.active ? t('Active') : t('Désactivée')}</Badge>}>
                {manager && <button type="button" className="secondary-btn small-btn" onClick={() => setEditing(z)}>{t('Modifier')}</button>}
              </Row>
            ))}
          </div>
        )}</Loaded>
      </Section>
      <Provider org={org} manager={manager} reload={reload} />
    </>
  )
}

function ZoneForm({ org, zone, action, onDone, onCancel }: { org: string; zone: DeliveryZone | null; action: ReturnType<typeof useAction>; onDone: () => void; onCancel: () => void }) {
  const [name, setName] = useState(zone?.name ?? '')
  const [fee, setFee] = useState(zone ? String(zone.fee_minor / 100) : '')
  const [currency, setCurrency] = useState(zone?.currency ?? 'USD')
  const [active, setActive] = useState(zone?.active ?? true)
  const value = Number(fee.replace(',', '.'))
  const save = (e: FormEvent) => {
    e.preventDefault()
    void action.run('zone', () => deliveryApi.saveZone(org, { id: zone?.id, name: name.trim(), fee_minor: Math.round(value * 100), currency, active, sort: zone?.sort ?? 0 }), onDone)
  }
  return (
    <form className="form-grid biz-form" onSubmit={save}>
      <label>{t('Nom de la zone')}<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
      <label>{t('Tarif')}<input inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} required /></label>
      <label>{t('Devise')}<select value={currency} onChange={(e) => setCurrency(e.target.value)}><option>USD</option><option>CDF</option></select></label>
      <label style={{ display: 'flex', gap: 8, alignItems: 'center' }}><input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />{t('Active')}</label>
      <div className="full biz-actions">
        <button type="button" className="secondary-btn" onClick={onCancel}>{t('Annuler')}</button>
        <button type="submit" className="primary-btn" disabled={!!action.busy || !name.trim() || !(value >= 0) || fee === ''}>{t('Enregistrer')}</button>
      </div>
    </form>
  )
}

/** A supplier that also delivers for others: registers its own people as couriers of the company. */
function Provider({ org, manager }: Business) {
  const id = org.organization_id
  const couriers = useAsync(() => deliveryApi.providerCouriers(id), [id], manager)
  const platform = useAsync(() => deliveryApi.platformZones(), [])
  const action = useAction()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [vehicle, setVehicle] = useState('MOTORBIKE')
  const [zoneIds, setZoneIds] = useState<string[]>([])
  if (!manager) return null
  const save = (e: FormEvent) => {
    e.preventDefault()
    void action.run('courier', () => deliveryApi.registerCourier({ name: name.trim(), phone: phone.trim(), vehicle, zone_ids: zoneIds, organization_id: id }), () => { setOpen(false); setName(''); setPhone(''); couriers.reload() })
  }
  return (
    <Section title={t('Livrer pour d’autres')} action={<button type="button" className="secondary-btn small-btn" onClick={() => setOpen((v) => !v)}>{t('Ajouter un livreur')}</button>}>
      <p className="track-note">{t('Ton entreprise peut aussi être un prestataire de livraison : ajoute tes livreurs, Trezutil les valide, puis ils reçoivent les courses des vendeurs de leurs zones.')}</p>
      {action.error && <ErrorNote error={action.error} />}
      {open && (
        <form className="form-grid biz-form" onSubmit={save}>
          <label>{t('Nom du livreur')}<input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required /></label>
          <label>{t('Téléphone WhatsApp')}<input inputMode="tel" value={phone} maxLength={32} onChange={(e) => setPhone(e.target.value)} required /></label>
          <label>{t('Véhicule')}<select value={vehicle} onChange={(e) => setVehicle(e.target.value)}><option value="MOTORBIKE">{t('Moto')}</option><option value="BICYCLE">{t('Vélo')}</option><option value="CAR">{t('Voiture')}</option></select></label>
          <fieldset className="full" style={{ border: 0, padding: 0 }}>
            <legend>{t('Zones desservies')}</legend>
            {(platform.data ?? []).filter((z) => z.active).map((z) => (
              <label key={z.id} style={{ display: 'inline-flex', gap: 6, marginRight: 14 }}>
                <input type="checkbox" checked={zoneIds.includes(z.id)} onChange={(e) => setZoneIds((cur) => e.target.checked ? [...cur, z.id] : cur.filter((x) => x !== z.id))} />{z.name}
              </label>
            ))}
          </fieldset>
          <div className="full biz-actions"><button type="submit" className="primary-btn" disabled={!!action.busy || !name.trim() || phone.trim().length < 6 || zoneIds.length === 0}>{t('Enregistrer')}</button></div>
        </form>
      )}
      <Loaded state={couriers}>{(list) => !list.length ? null : (
        <div className="list">
          {list.map((c) => <Row key={c.id} icon="user" title={c.name} detail={`${c.phone} · ${t('{n} livraisons', { n: c.deliveries_done })}`} side={<Badge tone={c.approved ? 'green' : 'amber'}>{c.approved ? (c.online ? t('En ligne') : t('Hors ligne')) : t('En attente de validation')}</Badge>} />)}
        </div>
      )}</Loaded>
    </Section>
  )
}

function Deliveries({ org, manager, reload }: Business) {
  const id = org.organization_id
  const [tab, setTab] = useState<Tab>('todo')
  const list = useAsync(() => deliveryApi.sellerList(id), [id])
  const settings = useAsync(() => deliveryApi.settings(id), [id])
  const action = useAction()
  const by = (statuses: string[]) => (list.data ?? []).filter((d) => statuses.includes(d.status))
  const shown = tab === 'todo' ? by(TODO) : tab === 'road' ? by(ROAD) : by(DONE)
  return (
    <>
      <Tabs value={tab} onChange={setTab} options={[
        { id: 'todo', label: t('À faire'), count: by(TODO).length }, { id: 'road', label: t('En route'), count: by(ROAD).length },
        { id: 'done', label: t('Terminées') }, { id: 'settings', label: t('Réglages') }, { id: 'other', label: t('Autres remises') },
      ]} />
      {tab === 'settings' ? <Settings org={org} manager={manager} reload={reload} />
        : tab === 'other' ? <DeliveryList org={org} manager={manager} reload={reload} />
          : (
            <>
              {action.error && <ErrorNote error={action.error} />}
              <Loaded state={list}>{() => !shown.length ? <Empty icon="truck" title={t('Rien ici pour le moment')}>{t('Les livraisons des commandes payées apparaissent ici, avec le bouton de l’étape suivante.')}</Empty> : (
                <div className="list">
                  {shown.map((d) => <Row1 key={d.id} d={d} action={action} reload={list.reload} courierAllowed={manager && (settings.data?.courier_allowed ?? true)} selfAllowed={manager && (settings.data?.self_delivery ?? true)} />)}
                </div>
              )}</Loaded>
            </>
          )}
    </>
  )
}

export function BusinessDeliveries() {
  return <BusinessPage title={t('Livraisons')} lede={t('Prépare, envoie et remets les commandes de tes clients.')}>{(b) => <Deliveries {...b} />}</BusinessPage>
}
