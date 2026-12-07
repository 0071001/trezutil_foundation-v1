import { Trezy, type TrezyPose } from '@/ui/Trezy'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { toApiError, type ApiError } from '@/api/client'
import { ordersApi, reservationsApi } from '@/api/commerce'
import { formatDate, formatDateTime, formatMinor, timeAgo } from '@/lib/format'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { openConfirmation, useConversations } from '@/conversation/store'
import { offersOf, TRUST_LEVELS, trustLabel } from '@/commerce/offers'
import { PaymentPanel } from '@/commerce/PaymentPanel'
import { DeliveryPanel } from '@/commerce/DeliveryPanel'
import { memoryStore, removeMemory, rememberSupplier } from '@/memory/memory'
import { negotiationsApi } from '@/api/negotiations'
import { Avatar, Cell, DataTable, Panel, Pill, ProPage, StatStrip, Toolbar, TrustMeter } from '@/ui/pro'
import { OPERATION_STATUS } from '@/operations/operations'
import { useWorkspace } from '@/shell/workspace'
import { Icon } from '@/ui/Icon'
import { Badge, Empty, ErrorNote, Loading } from '@/ui/kit'
import { t, tn } from '@/lib/i18n'

/* The lists of the commercial space: operations, purchases and bookings, suppliers, and the overview. */

function Page({ eyebrow, title, lede, action, children }: { eyebrow?: string; title: string; lede?: string; action?: ReactNode; children: ReactNode }) {
  useEffect(() => { document.title = `${title} — Trezutil` }, [title])
  return (
    <div className="settings-page">
      <div className="settings-header page-head">
        <div>{eyebrow && <p className="eyebrow">{eyebrow}</p>}<h1>{title}</h1>{lede && <p>{lede}</p>}</div>
        {action}
      </div>
      <div className="page-body">{children}</div>
    </div>
  )
}

function SignInFirst({ what }: { what: string }) {
  const { pathname, search } = window.location
  return (
    <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to={`/login?returnTo=${encodeURIComponent(pathname + search)}`}>{t('Se connecter')}</Link>}>
      {what}
    </Empty>
  )
}

const ORDER_STATUS: Record<string, { label: string; tone: 'green' | 'amber' | 'neutral' | 'blue' | 'red' }> = {
  pending: { label: t('En attente'), tone: 'amber' }, pending_payment: { label: t('Paiement attendu'), tone: 'amber' }, confirmed: { label: t('Confirmée'), tone: 'blue' },
  paid: { label: t('Payée'), tone: 'blue' }, processing: { label: t('En préparation'), tone: 'blue' }, shipped: { label: t('Expédiée'), tone: 'blue' },
  delivered: { label: t('Livrée'), tone: 'green' }, completed: { label: t('Terminée'), tone: 'green' }, cancelled: { label: t('Annulée'), tone: 'red' }, refunded: { label: t('Remboursée'), tone: 'neutral' },
}
const statusOf = (s: string) => ORDER_STATUS[s] ?? { label: s || '—', tone: 'neutral' as const }

const dateOf = (iso: string) => (iso ? Date.parse(iso) / 1000 : 0)

/** Sums by currency, written "1 250 USD · 42 000 CDF". */
function totals(rows: { total_minor: number; currency: string }[]): string {
  const sums = new Map<string, number>()
  for (const r of rows) sums.set(r.currency, (sums.get(r.currency) ?? 0) + r.total_minor)
  return [...sums].map(([c, v]) => formatMinor(v, c)).join(' · ') || '—'
}

type OpFilter = 'all' | 'active' | 'paused' | 'done'
const OP_FILTER: Record<OpFilter, (s: string) => boolean> = {
  all: () => true, active: (s) => s === 'active' || s === 'draft', paused: (s) => s === 'paused', done: (s) => s === 'completed' || s === 'cancelled',
}

export function OperationsList() {
  const { signedIn } = useSession()
  const { missions } = useWorkspace()
  const { conversations } = useConversations()
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<OpFilter>('all')
  const all = missions.data ?? []
  const q = query.trim().toLowerCase()
  const rows = all.filter((m) => OP_FILTER[filter](m.status) && (!q || `${m.title} ${m.objective} ${m.location}`.toLowerCase().includes(q)))
  const count = (f: OpFilter) => all.filter((m) => OP_FILTER[f](m.status)).length
  return (
    <ProPage eyebrow={t('ESPACE COMMERCIAL')} title={t('Opérations')} lede={t('Chaque opération garde le but, les fournisseurs, les étapes et tes décisions au même endroit.')}
      actions={<Link className="primary-btn" to="/"><Icon name="plus" size={15} />{t('Nouvelle conversation')}</Link>}>
      {!signedIn ? <SignInFirst what={t('Les opérations sont liées à ton compte.')} />
        : missions.loading && !missions.data ? <Loading />
          : missions.error ? <ErrorNote error={missions.error} onRetry={missions.reload} />
            : !all.length ? (
              <Empty trezy="accueil" icon="flow" title={t('Aucune opération')} action={<Link className="primary-btn" to="/">{t('Nouvelle conversation')}</Link>}>
                {t('Dans une conversation, après une recherche, choisis « Suivre en opération » : Trezutil garde le but, les fournisseurs, les étapes et tes décisions au même endroit.')}
              </Empty>
            ) : (
              <>
                <StatStrip stats={[
                  { icon: 'flow', label: t('Opérations'), value: all.length },
                  { icon: 'clock', label: t('En cours'), value: all.filter((m) => m.status === 'active').length, tone: 'blue' },
                  { icon: 'edit', label: t('En préparation'), value: all.filter((m) => m.status === 'draft').length },
                  { icon: 'check', label: t('Terminées'), value: all.filter((m) => m.status === 'completed').length, tone: 'green' },
                ]} />
                <Toolbar search={query} onSearch={setQuery} placeholder={t('Rechercher une opération')} active={filter} onFilter={(id) => setFilter(id as OpFilter)}
                  filters={[{ id: 'all', label: t('Toutes'), count: count('all') }, { id: 'active', label: t('Actives'), count: count('active') }, { id: 'paused', label: t('En pause'), count: count('paused') }, { id: 'done', label: t('Closes'), count: count('done') }]}
                  count={tn(rows.length, '{n} opération', '{n} opérations')} />
                {!rows.length ? <p className="pro-none">{t('Aucune opération ne correspond.')}</p> : (
                  <DataTable caption={t('Opérations')} template="minmax(0,2.6fr) minmax(0,1fr) minmax(0,1.3fr) minmax(0,1fr) 128px 104px"
                    columns={[{ key: 'op', label: t('Opération') }, { key: 'where', label: t('Lieu') }, { key: 'when', label: t('Dates') }, { key: 'budget', label: t('Budget'), align: 'end' }, { key: 'status', label: t('Statut') }, { key: 'upd', label: t('Mise à jour'), align: 'end' }]}>
                    {rows.map((m) => {
                      const st = OPERATION_STATUS[m.status] ?? { label: m.status, tone: 'neutral' as const }
                      const conv = conversations.find((c) => c.operationId === m.id)
                      return (
                        <Link key={m.id} role="row" className="pro-row" to={`/operations/${m.id}`}>
                          <Cell label={t('Opération')} className="primary"><Avatar name={m.title || m.objective || 'Op'} icon="flow" /><span className="pro-main"><b>{m.title || m.objective}</b><small>{conv ? t('Liée à une conversation') : m.objective}</small></span></Cell>
                          <Cell label={t('Lieu')}>{m.location || '—'}</Cell>
                          <Cell label={t('Dates')}>{m.startDate ? `${formatDate(dateOf(m.startDate))}${m.endDate && m.endDate !== m.startDate ? ` → ${formatDate(dateOf(m.endDate))}` : ''}` : '—'}</Cell>
                          <Cell label={t('Budget')} align="end">{m.budgetMinor > 0 ? formatMinor(m.budgetMinor, m.currency) : '—'}</Cell>
                          <Cell label={t('Statut')}><Pill tone={st.tone}>{st.label}</Pill></Cell>
                          <Cell label={t('Mise à jour')} align="end" className="muted">{timeAgo(dateOf(m.updatedAt))}</Cell>
                        </Link>
                      )
                    })}
                  </DataTable>
                )}
              </>
            )}
    </ProPage>
  )
}

export function Purchases() {
  const { signedIn } = useSession()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'bookings' ? 'bookings' : 'orders'
  const { orders } = useWorkspace()
  const bookings = useAsync(() => reservationsApi.list(), [signedIn], signedIn && tab === 'bookings')
  const now = Date.now() / 1000
  const [cancelling, setCancelling] = useState('')
  const [cancelError, setCancelError] = useState<ApiError | null>(null)
  const [query, setQuery] = useState('')
  const cancelBooking = async (id: string) => {
    if (cancelling || !window.confirm(t('Annuler cette réservation ? Le prestataire en sera informé ; les conditions d’annulation du backend s’appliquent.'))) return
    setCancelling(id)
    setCancelError(null)
    try { await reservationsApi.cancel(id); bookings.reload() } catch (err) { setCancelError(toApiError(err)) } finally { setCancelling('') }
  }
  const all = orders.data ?? []
  const q = query.trim().toLowerCase()
  const rows = all.filter((o) => !q || `${o.title} ${o.id}`.toLowerCase().includes(q))
  const toPay = all.filter((o) => o.status === 'pending_payment')
  const inProgress = all.filter((o) => ['paid', 'confirmed', 'processing', 'shipped', 'fulfilled', 'ready_for_fulfillment'].includes(o.status))
  const tabs = [{ id: 'orders', label: t('Commandes') }, { id: 'bookings', label: t('Réservations') }]
  return (
    <ProPage eyebrow={t('ESPACE COMMERCIAL')} title={t('Achats et réservations')} lede={t('Ce que tu as commandé ou réservé avec Trezutil, du paiement à la livraison.')}>
      {!signedIn ? <SignInFirst what={t('Tes commandes et réservations sont liées à ton compte.')} />
        : tab === 'orders' ? (
          orders.loading && !orders.data ? <Loading />
            : orders.error ? <ErrorNote error={orders.error} onRetry={orders.reload} />
              : !all.length ? (
                <>
                  <Toolbar filters={tabs} active={tab} onFilter={(id) => setParams(id === 'bookings' ? { tab: 'bookings' } : {})} />
                  <Empty trezy="accueil" icon="orders" title={t('Aucune commande')}>{t('Quand tu confirmes une commande dans une conversation, elle apparaît ici.')}</Empty>
                </>
              ) : (
                <>
                  <StatStrip stats={[
                    { icon: 'orders', label: t('Commandes'), value: all.length },
                    { icon: 'wallet', label: t('À payer'), value: toPay.length, hint: toPay.length ? totals(toPay) : undefined, tone: toPay.length ? 'amber' : undefined },
                    { icon: 'truck', label: t('En cours'), value: inProgress.length, tone: 'blue' },
                    { icon: 'check', label: t('Total commandé'), value: <span className="pro-money">{totals(all.filter((o) => o.status !== 'cancelled' && o.status !== 'refunded'))}</span> },
                  ]} />
                  <Toolbar filters={tabs} active={tab} onFilter={(id) => setParams(id === 'bookings' ? { tab: 'bookings' } : {})} search={query} onSearch={setQuery} placeholder={t('Rechercher une commande')} count={tn(rows.length, '{n} commande', '{n} commandes')} />
                  {!rows.length ? <p className="pro-none">{t('Aucune commande ne correspond.')}</p> : (
                    <DataTable caption={t('Commandes')} template="minmax(0,2.4fr) minmax(0,1.1fr) minmax(0,1fr) minmax(0,1fr) minmax(0,1fr) 140px"
                      columns={[{ key: 'o', label: t('Commande') }, { key: 'd', label: t('Date') }, { key: 'a', label: t('Montant'), align: 'end' }, { key: 'p', label: t('Paiement') }, { key: 'l', label: t('Livraison') }, { key: 's', label: t('Statut') }]}>
                      {rows.map((o) => {
                        const st = statusOf(o.status)
                        const title = o.title || t('Commande')
                        return (
                          <Link key={o.id} role="row" className="pro-row" to={`/purchases/${o.id}`}>
                            <Cell label={t('Commande')} className="primary"><Avatar name={title} icon="orders" /><span className="pro-main"><b>{title}{o.items.length > 1 ? ' ' + tn(o.items.length - 1, 'et {n} autre', 'et {n} autres') : ''}</b><small>{t('Réf.')} {o.id.slice(0, 8).toUpperCase()}</small></span></Cell>
                            <Cell label={t('Date')}>{formatDateTime(o.created_at)}</Cell>
                            <Cell label={t('Montant')} align="end" className="amount">{formatMinor(o.total_minor, o.currency)}</Cell>
                            <Cell label={t('Paiement')}>{o.payment_status ? o.payment_status.replace(/_/g, ' ') : '—'}</Cell>
                            <Cell label={t('Livraison')}>{o.delivery_status && o.delivery_status !== 'unassigned' ? o.delivery_status.replace(/_/g, ' ') : '—'}</Cell>
                            <Cell label={t('Statut')}><Pill tone={st.tone}>{st.label}</Pill></Cell>
                          </Link>
                        )
                      })}
                    </DataTable>
                  )}
                </>
              )
        ) : (
          <>
            <Toolbar filters={tabs} active={tab} onFilter={(id) => setParams(id === 'bookings' ? { tab: 'bookings' } : {})} count={bookings.data ? tn(bookings.data.length, '{n} réservation', '{n} réservations') : undefined} />
            {bookings.loading ? <Loading />
              : bookings.error ? <ErrorNote error={bookings.error} onRetry={bookings.reload} />
                : !bookings.data?.length ? <Empty trezy="accueil" icon="calendar" title={t('Aucune réservation')}>{t('Les réservations confirmées dans tes conversations apparaissent ici.')}</Empty>
                  : (
                    <>
                      <DataTable caption={t('Réservations')} template="minmax(0,2.2fr) minmax(0,1fr) minmax(0,1fr) 130px 120px"
                        columns={[{ key: 'r', label: t('Réservation') }, { key: 'g', label: t('Personnes') }, { key: 'a', label: t('Montant'), align: 'end' }, { key: 's', label: t('Statut') }, { key: 'x', label: '', align: 'end' }]}>
                        {bookings.data.map((r) => {
                          const upcoming = r.status !== 'cancelled' && r.start_at > now
                          const dates = `${formatDate(r.start_at)}${r.end_at && r.end_at !== r.start_at ? ` → ${formatDate(r.end_at)}` : ''}`
                          return (
                            <div key={r.id} role="row" className="pro-row static">
                              <Cell label={t('Réservation')} className="primary"><Avatar name={dates} icon="calendar" /><span className="pro-main"><b>{dates}</b><small>{t('Réf.')} {r.id.slice(0, 8).toUpperCase()}</small></span></Cell>
                              <Cell label={t('Personnes')}>{r.party_size || '—'}</Cell>
                              <Cell label={t('Montant')} align="end" className="amount">{formatMinor(r.total_minor, r.currency)}</Cell>
                              <Cell label={t('Statut')}><Pill tone={r.status === 'cancelled' ? 'red' : upcoming ? 'blue' : 'neutral'}>{r.status === 'cancelled' ? t('Annulée') : upcoming ? t('À venir') : t('Passée')}</Pill></Cell>
                              <Cell label="" align="end">{upcoming && <button type="button" className="secondary-btn small-btn" disabled={cancelling === r.id} onClick={() => void cancelBooking(r.id)}>{cancelling === r.id ? 'Annulation…' : t('Annuler')}</button>}</Cell>
                            </div>
                          )
                        })}
                      </DataTable>
                      {cancelError && <ErrorNote error={cancelError} />}
                    </>
                  )}
          </>
        )}
    </ProPage>
  )
}

/** What Trezy shows on an order: on its way, or a success; nothing while it waits or after a cancellation. */
export function orderPose(o: { status: string; delivery_status: string }): TrezyPose | null {
  if (['cancelled', 'refunded', 'expired', 'disputed', 'draft', 'pending', 'pending_payment'].includes(o.status)) return null
  // "unassigned" is the value of an order nobody delivers yet.
  const delivery = o.delivery_status.toLowerCase()
  if (o.status === 'completed' || delivery === 'delivered' || delivery === 'completed') return 'commande-reussie'
  const moving = !!delivery && !['unassigned', 'pending', 'cancelled', 'failed'].includes(delivery)
  if (moving || o.status === 'shipped' || o.status === 'fulfilled') return 'en-livraison'
  return ['paid', 'confirmed', 'processing', 'ready_for_fulfillment'].includes(o.status) ? 'commande-reussie' : null
}

export function OrderView() {
  const { orderId = '' } = useParams()
  const { signedIn } = useSession()
  const navigate = useNavigate()
  const { orders } = useWorkspace()
  const order = useAsync(() => ordersApi.get(orderId), [orderId, signedIn], signedIn)
  const [cancelling, setCancelling] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  if (!signedIn) return <Page title={t('Commande')}><SignInFirst what={t('Cette commande est liée à ton compte.')} /></Page>
  if (order.loading) return <Page title={t('Commande')}><Loading /></Page>
  if (order.error || !order.data) return <Page title={t('Commande')}>{order.error ? <ErrorNote error={order.error} onRetry={order.reload} /> : null}</Page>
  const o = order.data
  const st = statusOf(o.status)
  const cancellable = ['pending', 'pending_payment', 'confirmed'].includes(o.status)
  const cancel = async () => {
    if (!window.confirm(t('Annuler cette commande ? Le vendeur en sera informé.'))) return
    setCancelling(true)
    setError(null)
    try { await ordersApi.cancel(o.id); order.reload(); orders.reload() } catch (err) { setError(toApiError(err)) } finally { setCancelling(false) }
  }
  return (
    <Page eyebrow={t('COMMANDE')} title={o.title || t('Commande')} lede={t('Passée le {value}', { value: formatDateTime(o.created_at) })} action={<button type="button" className="secondary-btn" onClick={() => navigate('/purchases')}>{t('Toutes les commandes')}</button>}>
      <div className="stats-row compact">
        <div><small>{t('STATUT')}</small><Badge tone={st.tone}>{st.label}</Badge></div>
        <div><small>{t('TOTAL')}</small><b>{formatMinor(o.total_minor, o.currency)}</b></div>
        <div><small>{t('PAIEMENT')}</small><b>{o.payment_status || '—'}</b></div>
        <div><small>{t('LIVRAISON')}</small><b>{o.delivery_status || '—'}{o.tracking_no ? ` · ${o.tracking_no}` : ''}</b></div>
      </div>
      {orderPose(o) && <div className="trezy-state"><Trezy pose={orderPose(o)!} size={132} /></div>}
      <h3 className="memory-heading">{t('Articles')}</h3>
      <div className="memory-list">
        {o.items.map((it) => (
          <div className="memory-item" key={it.listing_id + it.title}>
            <span><Icon name="orders" /></span>
            <div><b>{it.title}</b><p>{it.quantity} {t('×')} {formatMinor(it.unit_minor, o.currency)}</p></div>
          </div>
        ))}
      </div>
      {error && <ErrorNote error={error} />}
      <DeliveryPanel order={o} onChanged={() => { order.reload(); orders.reload() }} />
      <PaymentPanel order={o} onUpdated={(next) => { order.setData(next); orders.reload() }} />
      {cancellable && <button type="button" className="danger-link" onClick={() => void cancel()} disabled={cancelling}>{cancelling ? 'Annulation…' : t('Annuler la commande')}</button>}
    </Page>
  )
}

const KIND: Record<string, string> = {
  RETAIL: t('Produits'), SERVICES: t('Services'), RESTAURANT: t('Restauration'), HOTEL: t('Hôtellerie'), REAL_ESTATE: t('Immobilier'),
  VEHICLE_RENTAL: t('Location de véhicules'), TRANSPORT: t('Transport'), EVENTS: t('Événements'), TRAVEL: t('Voyages'),
}

interface MetSupplier { name: string; level: number; offers: number; products: Set<string>; kinds: Set<string>; places: Set<string>; last: number; conversation: string }

type SupplierFilter = 'all' | 'favourites' | 'verified'

export function Suppliers() {
  const { conversations } = useConversations()
  const memory = memoryStore.use()
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<SupplierFilter>('all')
  const met = useMemo(() => {
    const map = new Map<string, MetSupplier>()
    for (const c of conversations) for (const turn of c.turns) {
      if (!turn.reply) continue
      for (const o of offersOf(turn.reply.result_items)) {
        const s = map.get(o.supplier) ?? { name: o.supplier, level: 0, offers: 0, products: new Set<string>(), kinds: new Set<string>(), places: new Set<string>(), last: 0, conversation: c.id }
        s.level = Math.max(s.level, o.trustLevel)
        s.offers += 1
        s.products.add(o.id)
        if (KIND[o.vertical]) s.kinds.add(KIND[o.vertical]!)
        if (o.place) s.places.add(o.place.split(',')[0]!.trim())
        if (turn.at >= s.last) { s.last = turn.at; s.conversation = c.id }
        map.set(o.supplier, s)
      }
    }
    return map
  }, [conversations])
  const favouriteItems = memory.items.filter((m) => m.kind === 'supplier')
  const favourite = (name: string) => favouriteItems.find((f) => f.text.toLowerCase() === name.toLowerCase())
  // Everyone met, then the favourites no conversation shows.
  const rows: MetSupplier[] = [...met.values()].sort((a, b) => b.last - a.last)
  for (const f of favouriteItems) if (![...met.keys()].some((n) => n.toLowerCase() === f.text.toLowerCase())) rows.push({ name: f.text, level: 0, offers: 0, products: new Set(), kinds: new Set(), places: new Set(), last: 0, conversation: '' })
  const q = query.trim().toLowerCase()
  const shown = rows.filter((s) => (!q || s.name.toLowerCase().includes(q)) && (filter === 'all' || (filter === 'favourites' ? !!favourite(s.name) : s.level > 0)))
  const toggle = (s: MetSupplier) => {
    const f = favourite(s.name)
    if (f) removeMemory(f.id)
    else rememberSupplier(s.name)
  }
  return (
    <ProPage eyebrow={t('ESPACE COMMERCIAL')} title={t('Fournisseurs')} lede={t('Les fournisseurs rencontrés dans tes recherches, leur niveau de confiance et ceux que tu gardes sous la main.')}>
      <StatStrip stats={[
        { icon: 'building', label: t('Fournisseurs'), value: rows.length },
        { icon: 'shield', label: t('Vérifiés'), value: rows.filter((s) => s.level > 0).length, tone: 'green' },
        { icon: 'star', label: t('Favoris'), value: favouriteItems.length, tone: 'amber' },
        { icon: 'layers', label: t('Offres vues'), value: rows.reduce((n, s) => n + s.offers, 0) },
      ]} />
      <div className="pro-split">
        <div className="pro-main-col">
          <Toolbar search={query} onSearch={setQuery} placeholder={t('Rechercher un fournisseur')} active={filter} onFilter={(id) => setFilter(id as SupplierFilter)}
            filters={[{ id: 'all', label: t('Tous'), count: rows.length }, { id: 'favourites', label: t('Favoris'), count: favouriteItems.length }, { id: 'verified', label: t('Vérifiés'), count: rows.filter((s) => s.level > 0).length }]} />
          {!rows.length ? (
            <Empty trezy="clin-d-oeil" icon="building" title={t('Aucun fournisseur pour l’instant')} action={<Link className="primary-btn" to="/">{t('Lancer une recherche')}</Link>}>{t('Les vendeurs renvoyés par tes recherches apparaissent ici, avec leur niveau de confiance.')}</Empty>
          ) : !shown.length ? <p className="pro-none">{t('Aucun fournisseur ne correspond.')}</p> : (
            <DataTable caption={t('Fournisseurs')} template="minmax(0,2.4fr) minmax(0,1.5fr) minmax(0,1.2fr) minmax(0,1fr) 92px"
              columns={[{ key: 's', label: t('Fournisseur') }, { key: 't', label: t('Confiance') }, { key: 'o', label: t('Offres vues') }, { key: 'l', label: t('Dernière activité') }, { key: 'a', label: '', align: 'end' }]}>
              {shown.map((s) => {
                const fav = !!favourite(s.name)
                return (
                  <div key={s.name} role="row" className="pro-row static">
                    <Cell label={t('Fournisseur')} className="primary">
                      <Avatar name={s.name} />
                      <span className="pro-main"><b>{s.name}</b><small>{[...s.kinds].slice(0, 2).join(' · ') || (s.offers ? '' : t('Favori, pas encore rencontré'))}{s.places.size ? `${s.kinds.size ? ' · ' : ''}${[...s.places].slice(0, 2).join(', ')}` : ''}</small></span>
                    </Cell>
                    <Cell label={t('Confiance')}><TrustMeter level={s.level} label={s.level > 0 ? trustLabel(s.level) : t('Inscrit')} /></Cell>
                    <Cell label={t('Offres vues')}>{s.offers ? <span className="pro-main"><b>{tn(s.products.size, '{n} produit', '{n} produits')}</b><small>{tn(s.offers, '{n} apparition', '{n} apparitions')}</small></span> : '—'}</Cell>
                    <Cell label={t('Dernière activité')} className="muted">{s.last ? timeAgo(s.last / 1000) : '—'}</Cell>
                    <Cell label="" align="end">
                      <span className="pro-row-actions">
                        <button type="button" className={`icon-btn star${fav ? ' on' : ''}`} aria-pressed={fav} aria-label={fav ? t('Retirer {name} des favoris', { name: s.name }) : t('Ajouter {name} aux favoris', { name: s.name })} title={fav ? t('Retirer des favoris') : t('Ajouter aux favoris')} onClick={() => toggle(s)}><Icon name="star" size={16} /></button>
                        {s.conversation && <Link className="icon-btn" to={`/c/${s.conversation}`} aria-label={t('Ouvrir la dernière conversation avec {name}', { name: s.name })} title={t('Dernière conversation')}><Icon name="message" size={16} /></Link>}
                      </span>
                    </Cell>
                  </div>
                )
              })}
            </DataTable>
          )}
        </div>
        <aside className="pro-side">
          <Panel title={t('Niveaux de confiance')}>
            <ol className="pro-levels">
              {TRUST_LEVELS.map((l) => <li key={l.level}><TrustMeter level={l.level} label={l.label} /><p>{l.text}</p></li>)}
            </ol>
            <p className="pro-note">{t('Un nouveau fournisseur est « Inscrit » : ce n’est pas un défaut, seulement l’absence d’historique.')}</p>
          </Panel>
        </aside>
      </div>
    </ProPage>
  )
}

export function Overview() {
  const { signedIn } = useSession()
  const { conversations } = useConversations()
  const { missions, orders } = useWorkspace()
  const negotiations = useAsync(() => negotiationsApi.list(), [signedIn], signedIn)
  const waiting = conversations.filter((c) => !c.archived && openConfirmation(c))
  const ops = missions.data ?? []
  const all = orders.data ?? []
  const open = all.filter((o) => !['completed', 'delivered', 'cancelled', 'refunded'].includes(o.status))
  const toPay = all.filter((o) => o.status === 'pending_payment')
  const deciding = (negotiations.data ?? []).filter((n) => n.status === 'awaiting_decision')
  const n = (v: number, loading: boolean) => (!signedIn ? '—' : loading ? '…' : v)
  const attention = waiting.length + toPay.length + deciding.length
  return (
    <ProPage eyebrow={t('ESPACE COMMERCIAL')} title={t('Vue d’ensemble')} lede={t('Ce qui est en cours, et ce qui t’attend.')}
      actions={<Link className="primary-btn" to="/"><Icon name="plus" size={15} />{t('Nouvelle conversation')}</Link>}>
      <StatStrip stats={[
        { icon: 'shield', label: t('Décisions à prendre'), value: n(attention, missions.loading || orders.loading), tone: attention ? 'amber' : undefined, hint: attention ? undefined : t('Rien n’attend de ta part') },
        { icon: 'flow', label: t('Opérations en cours'), value: n(ops.filter((m) => m.status === 'active').length, missions.loading), tone: 'blue' },
        { icon: 'edit', label: t('En préparation'), value: n(ops.filter((m) => m.status === 'draft').length, missions.loading) },
        { icon: 'orders', label: t('Commandes en cours'), value: n(open.length, orders.loading) },
      ]} />
      <div className="pro-grid">
        <Panel title={t('Ce qui t’attend')} action={attention > 0 ? <Pill tone="amber">{attention}</Pill> : undefined}>
          {!attention ? (
            <div className="pro-calm"><span><Icon name="check" size={18} /></span><p><b>{t('Tu es à jour')}</b>{t('Aucune décision n’attend de ta part.')}</p></div>
          ) : (
            <ul className="pro-todo">
              {waiting.map((c) => (
                <li key={c.id}><Link to={`/c/${c.id}`}><span className="amber"><Icon name="shield" size={16} /></span><span className="pro-main"><b>{openConfirmation(c)?.reply?.confirmation?.summary || c.title}</b><small>{t('À approuver')} · {c.title}</small></span><Icon name="chevron" size={15} /></Link></li>
              ))}
              {toPay.map((o) => (
                <li key={o.id}><Link to={`/purchases/${o.id}`}><span className="amber"><Icon name="wallet" size={16} /></span><span className="pro-main"><b>{o.title || t('Commande')}</b><small>{t('À payer')} · {formatMinor(o.total_minor, o.currency)}</small></span><Icon name="chevron" size={15} /></Link></li>
              ))}
              {deciding.map((d) => (
                <li key={d.id}><Link to={`/negotiations/${d.id}`}><span className="blue"><Icon name="handshake" size={16} /></span><span className="pro-main"><b>{d.title}</b><small>{t('Une offre attend ta décision')}</small></span><Icon name="chevron" size={15} /></Link></li>
              ))}
            </ul>
          )}
        </Panel>
        <Panel title={t('Opérations récentes')} action={signedIn && ops.length > 0 ? <Link className="pro-link" to="/operations">{t('Tout voir')}</Link> : undefined}>
          {!signedIn ? <p className="pro-none">{t('Connecte-toi pour voir tes opérations.')}</p> : !ops.length ? <p className="pro-none">{t('Aucune opération pour l’instant.')}</p> : (
            <ul className="pro-todo">
              {ops.slice(0, 5).map((m) => {
                const st = OPERATION_STATUS[m.status] ?? { label: m.status, tone: 'neutral' as const }
                return <li key={m.id}><Link to={`/operations/${m.id}`}><Avatar name={m.title || m.objective || 'Op'} size={32} icon="flow" /><span className="pro-main"><b>{m.title || m.objective}</b><small>{m.location || m.objective}</small></span><Pill tone={st.tone}>{st.label}</Pill></Link></li>
              })}
            </ul>
          )}
        </Panel>
        <Panel title={t('Commandes récentes')} action={signedIn && all.length > 0 ? <Link className="pro-link" to="/purchases">{t('Tout voir')}</Link> : undefined}>
          {!signedIn ? <p className="pro-none">{t('Connecte-toi pour voir tes commandes.')}</p> : !all.length ? <p className="pro-none">{t('Aucune commande pour l’instant.')}</p> : (
            <ul className="pro-todo">
              {all.slice(0, 5).map((o) => {
                const st = statusOf(o.status)
                return <li key={o.id}><Link to={`/purchases/${o.id}`}><Avatar name={o.title || 'Commande'} size={32} icon="orders" /><span className="pro-main"><b>{o.title || t('Commande')}</b><small>{formatMinor(o.total_minor, o.currency)} · {formatDateTime(o.created_at)}</small></span><Pill tone={st.tone}>{st.label}</Pill></Link></li>
              })}
            </ul>
          )}
        </Panel>
      </div>
      {(missions.error || orders.error) && <ErrorNote error={(missions.error ?? orders.error)!} onRetry={() => { missions.reload(); orders.reload() }} />}
    </ProPage>
  )
}
