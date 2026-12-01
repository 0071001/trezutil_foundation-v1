import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { toApiError, type ApiError } from '@/api/client'
import { MANAGER_ROLES, type SellerOrganization } from '@/api/seller'
import { formatMinor } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { AsyncState } from '@/lib/useAsync'
import { profileStore, useOrganizations } from '@/shell/profile'
import { Icon } from '@/ui/Icon'
import { Empty, ErrorNote, Loading } from '@/ui/kit'
import { t, tx } from '@/lib/i18n'
import '@/styles/business.css'

/*
 * What every screen of the business space shares. The server authorises each call from the person's role in the
 * business; these screens only decide what to offer.
 */

export interface Business {
  org: SellerOrganization
  /** Owner, admin or manager: may change offers, orders and the business. The server checks it on every call. */
  manager: boolean
  reload: () => void
}

/** Renders a business screen for the active business, after making one active. */
export function BusinessPage({ title, lede, actions, children }: { title: string; lede?: string; actions?: (b: Business) => ReactNode; children: (b: Business) => ReactNode }) {
  const { signedIn, user } = useSession()
  const { orgs, loaded, failed, reload } = useOrganizations(signedIn)
  const profile = profileStore.use()
  const org = orgs.find((o) => o.organization_id === profile.organizationId) ?? orgs[0]
  useEffect(() => { document.title = `${title} — Trezutil` }, [title])
  // Opening a business screen means acting as that business: the menu follows.
  useEffect(() => {
    if (org && (profile.kind !== 'company' || profile.organizationId !== org.organization_id)) profileStore.set({ kind: 'company', organizationId: org.organization_id, chosen: true })
  }, [org, profile.kind, profile.organizationId])
  const business = org ? { org, manager: MANAGER_ROLES.has(org.role), reload } : undefined
  return (
    <div className="settings-page biz-page">
      <div className="settings-header page-head">
        <div><p className="eyebrow">{org ? org.display_name : t('ESPACE ENTREPRISE')}</p><h1>{title}</h1>{lede && <p>{lede}</p>}</div>
        {business && actions?.(business)}
      </div>
      <div className="page-body">
        {user === null ? (
          <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to="/login?returnTo=%2Fbusiness">{t('Se connecter')}</Link>}>{t('L’espace entreprise est lié à ton compte.')}</Empty>
        ) : !user || (!loaded && !org) ? <Loading />
          : failed ? <ErrorNote error={toApiError(new Error(t('Les organisations n’ont pas pu être lues.')))} onRetry={reload} />
            : !business ? (
              <Empty icon="building" title={t('Tu n’as pas encore d’entreprise')} action={<Link className="primary-btn" to="/supplier">{t('Inscrire mon entreprise')}</Link>}>
                {t('Inscris ton entreprise pour publier tes offres, recevoir des commandes et gérer tes ventes.')}
              </Empty>
            ) : <div key={business.org.organization_id}>{children(business)}</div>}
      </div>
    </div>
  )
}

/** The states of one thing being loaded; a refusal for the person's role is said plainly. */
export function Loaded<T>({ state, children }: { state: AsyncState<T>; children: (data: T) => ReactNode }) {
  if (state.error) {
    return state.error.status === 403
      ? <Empty icon="lock" title={t('Ton rôle ne donne pas accès à ces données')}>{t('Demande au propriétaire de l’entreprise de te donner le rôle nécessaire.')}</Empty>
      : <ErrorNote error={state.error} onRetry={state.reload} />
  }
  if (state.data === undefined) return <Loading />
  return <>{children(state.data)}</>
}

/** One change at a time, with what failed. */
export function useAction() {
  const [busy, setBusy] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const run = async (id: string, change: () => Promise<unknown>, after?: () => void) => {
    if (busy) return
    setBusy(id)
    setError(null)
    try { await change(); after?.() } catch (err) { setError(toApiError(err)) } finally { setBusy('') }
  }
  return { busy, error, run }
}

export function Stats({ items }: { items: { label: string; value: ReactNode; note?: ReactNode; to?: string }[] }) {
  return (
    <div className="biz-stats">
      {items.map((i) => {
        const body = <><span>{i.label}</span><strong>{i.value}</strong>{i.note !== undefined && <small>{i.note}</small>}</>
        return i.to ? <Link key={i.label} className="biz-stat" to={i.to}>{body}</Link> : <div key={i.label} className="biz-stat">{body}</div>
      })}
    </div>
  )
}

export function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="biz-section">
      <div className="biz-section-head"><h2>{title}</h2>{action}</div>
      {children}
    </section>
  )
}

export function Tabs<T extends string>({ value, options, onChange }: { value: T; options: { id: T; label: string; count?: number }[]; onChange: (v: T) => void }) {
  return (
    <div className="tabbar inline biz-tabs" role="tablist">
      {options.map((o) => (
        <button type="button" role="tab" key={o.id} aria-selected={value === o.id} className={value === o.id ? 'active' : ''} onClick={() => onChange(o.id)}>
          {o.label}{!!o.count && <i>{o.count}</i>}
        </button>
      ))}
    </div>
  )
}

export function Pager({ page, pageSize, total, onPage }: { page: number; pageSize: number; total: number; onPage: (p: number) => void }) {
  if (total <= pageSize && page === 1) return null
  const from = total === 0 ? 0 : (page - 1) * pageSize + 1
  const to = Math.min(total, page * pageSize)
  return (
    <div className="biz-pager">
      <span>{t('{from}–{to} sur {total}', { from, to, total })}</span>
      <div>
        <button type="button" className="secondary-btn small-btn" disabled={page <= 1} onClick={() => onPage(page - 1)}>{t('Précédent')}</button>
        <button type="button" className="secondary-btn small-btn" disabled={to >= total} onClick={() => onPage(page + 1)}>{t('Suivant')}</button>
      </div>
    </div>
  )
}

/** One line of a list: icon, two lines of text, and what can be done. */
export function Row({ icon, title, detail, side, children }: { icon: Parameters<typeof Icon>[0]['name']; title: ReactNode; detail?: ReactNode; side?: ReactNode; children?: ReactNode }) {
  return (
    <div className="list-row biz-row">
      <span className="list-icon"><Icon name={icon} size={17} /></span>
      <span className="list-copy"><b>{title}</b>{detail && <small>{detail}</small>}</span>
      {side}
      {children && <span className="biz-actions">{children}</span>}
    </div>
  )
}

/** Amounts per currency, never added across currencies. */
export function perCurrency(amounts: Record<string, number>): string {
  const parts = Object.entries(amounts).filter(([, v]) => v).map(([c, v]) => formatMinor(v, c))
  // One currency per line (the styles keep the breaks).
  return parts.length ? parts.join('\n') : '0'
}

export type Tone = 'green' | 'amber' | 'neutral' | 'blue' | 'red'
export type StatusMap = Record<string, [label: string, tone: Tone]>

export const ORDER_STATUSES: StatusMap = {
  draft: [tx('Non payée'), 'amber'], pending_payment: [tx('Paiement attendu'), 'amber'], paid: [tx('Payée'), 'blue'], confirmed: [tx('Confirmée'), 'blue'],
  processing: [tx('En préparation'), 'blue'], ready_for_fulfillment: [tx('Prête'), 'blue'], fulfilled: [tx('Livrée'), 'green'], completed: [tx('Terminée'), 'green'],
  cancelled: [tx('Annulée'), 'red'], refunded: [tx('Remboursée'), 'neutral'], disputed: [tx('En litige'), 'red'], expired: [tx('Expirée'), 'neutral'],
}

export function statusLabel(map: StatusMap, status: string): [string, Tone] {
  const found = map[status] ?? map[status.toLowerCase()]
  return found ? [t(found[0]), found[1]] : [status || '—', 'neutral']
}
