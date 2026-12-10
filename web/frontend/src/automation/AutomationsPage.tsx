import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { automationsApi, type Automation } from '@/api/automations'
import { toApiError, type ApiError } from '@/api/client'
import { MANAGER_ROLES } from '@/api/seller'
import { formatDateTime, formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { useOrganizations } from '@/shell/profile'
import { Empty, ErrorNote, Loading } from '@/ui/kit'
import '@/styles/food.css'

/*
 * Automations: rules Trezutil runs for you. None of them spends money; each can be paused or deleted at any time, and
 * what they have to say arrives on WhatsApp.
 */

export function describe(a: Automation): string {
  if (a.kind === 'price_alert') return t('Me prévenir quand « {query} » est à moins de {amount}', { query: a.params.query ?? '', amount: formatMinor(a.params.max_minor ?? 0, a.params.currency ?? 'USD') })
  if (a.kind === 'stock_alert') return t('Me prévenir quand un stock tombe à {n} ou moins', { n: a.params.threshold ?? 0 })
  return t('Remettre le menu en vente chaque jour à {hour} h', { hour: a.params.hour ?? 0 })
}

function useCreate(done: () => void) {
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const run = async (create: () => Promise<unknown>) => {
    setBusy(true); setError(null)
    try { await create(); done() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return { error, busy, run }
}

function PriceAlertForm({ done }: { done: () => void }) {
  const [query, setQuery] = useState('')
  const [max, setMax] = useState('')
  const [currency, setCurrency] = useState('USD')
  const { error, busy, run } = useCreate(() => { setQuery(''); setMax(''); done() })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void run(() => automationsApi.create({ kind: 'price_alert', params: { query: query.trim(), max_minor: Math.round(Number(max) * 100), currency } }))
  }
  return (
    <form className="food-form" onSubmit={submit}>
      <h2>{t('Alerte de prix')}</h2>
      <label>{t('Ce que je cherche')}<input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('ciment, riz 25 kg…')} required minLength={2} maxLength={60} /></label>
      <label>{t('Prix maximum')}<input type="number" min="0.01" step="0.01" value={max} onChange={(e) => setMax(e.target.value)} required /></label>
      <label>{t('Devise')}<select value={currency} onChange={(e) => setCurrency(e.target.value)}><option>USD</option><option>CDF</option></select></label>
      {error && <ErrorNote error={error} />}
      <button type="submit" className="primary-btn" disabled={busy}>{t('Créer l’alerte')}</button>
    </form>
  )
}

function BusinessRules({ organizationId, storeId, done }: { organizationId: string; storeId?: string; done: () => void }) {
  const [threshold, setThreshold] = useState('5')
  const [hour, setHour] = useState('6')
  const { error, busy, run } = useCreate(done)
  return (
    <>
      <form className="food-form" onSubmit={(e) => { e.preventDefault(); void run(() => automationsApi.create({ kind: 'stock_alert', organization_id: organizationId, params: { threshold: Number(threshold) } })) }}>
        <h2>{t('Stock bas (mon entreprise)')}</h2>
        <label>{t('Me prévenir à partir de')}<input type="number" min="0" value={threshold} onChange={(e) => setThreshold(e.target.value)} required /></label>
        <p>{t('Un plat dont le stock tombe à zéro est marqué « épuisé » tout seul.')}</p>
        <button type="submit" className="secondary-btn" disabled={busy}>{t('Activer')}</button>
      </form>
      {storeId && (
        <form className="food-form" onSubmit={(e) => { e.preventDefault(); void run(() => automationsApi.create({ kind: 'menu_reset', params: { store_id: storeId, hour: Number(hour) } })) }}>
          <h2>{t('Menu du jour (restaurant)')}</h2>
          <label>{t('Remettre tous les plats en vente à (heure)')}<input type="number" min="0" max="23" value={hour} onChange={(e) => setHour(e.target.value)} required /></label>
          <button type="submit" className="secondary-btn" disabled={busy}>{t('Activer')}</button>
        </form>
      )}
      {error && <ErrorNote error={error} />}
    </>
  )
}

function Rules() {
  const { signedIn } = useSession()
  const { orgs } = useOrganizations(signedIn)
  const list = useAsync(() => automationsApi.list(), [])
  const [error, setError] = useState<ApiError | null>(null)
  const act = async (change: () => Promise<unknown>) => {
    setError(null)
    try { await change(); list.reload() } catch (err) { setError(toApiError(err)) }
  }
  const business = orgs.find((o) => MANAGER_ROLES.has(o.role))
  return (
    <>
      {list.error ? <ErrorNote error={list.error} onRetry={list.reload} /> : !list.data ? <Loading /> : list.data.automations.length === 0 ? (
        <Empty icon="refresh" title={t('Aucune automatisation')}>{t('Crée une alerte ci-dessous : Trezutil surveille pour toi.')}</Empty>
      ) : (
        <ul className="food-list">
          {list.data.automations.map((a) => (
            <li key={a.id} className={a.active ? 'food-ticket' : 'food-ticket is-closed'}>
              <strong>{describe(a)}</strong>
              <span className="food-meta">
                <span>{a.active ? t('Active') : t('En pause')}</span>
                {a.last_fired_at && <span>{t('Dernier message : {date}', { date: formatDateTime(Math.floor(Date.parse(a.last_fired_at) / 1000)) })}</span>}
              </span>
              <span className="food-filters">
                <button type="button" className="secondary-btn small-btn" onClick={() => void act(() => automationsApi.setActive(a.id, !a.active))}>{a.active ? t('Mettre en pause') : t('Reprendre')}</button>
                <button type="button" className="secondary-btn small-btn" onClick={() => { if (window.confirm(t('Supprimer cette automatisation ?'))) void act(() => automationsApi.remove(a.id)) }}>{t('Supprimer')}</button>
              </span>
            </li>
          ))}
        </ul>
      )}
      {error && <ErrorNote error={error} />}
      <PriceAlertForm done={list.reload} />
      {business && <BusinessRules organizationId={business.organization_id} storeId={business.stores[0]?.id} done={list.reload} />}
    </>
  )
}

export function AutomationsPage() {
  const { signedIn } = useSession()
  return (
    <div className="page food-page">
      <header className="page-head">
        <h1>{t('Automatisations')}</h1>
        <p>{t('Les messages arrivent sur WhatsApp. Aucune automatisation ne dépense ton argent.')}</p>
      </header>
      {signedIn ? <Rules /> : <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to="/login?returnTo=%2Fautomations">{t('Se connecter')}</Link>}>{t('Tes automatisations sont liées à ton compte.')}</Empty>}
    </div>
  )
}
