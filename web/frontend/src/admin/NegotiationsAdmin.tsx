import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { adminNegotiationsApi, type AdminNegotiationDetail } from '@/api/adminNegotiations'
import { t, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Empty, Failed, Loading, money, n, PageHead, Pager, Panel, Person, SearchBox, shortId, Status, Strip, Tabs, when, type Tone } from '@/admin/ui'

/* Negotiations, read only: what buyers asked, who answered, and whether each supplier was told. */

const PAGE = 20

const STATUS: Record<string, [string, Tone]> = {
  soliciting: [tx('Demandes envoyées'), 'info'],
  negotiating: [tx('En discussion'), 'info'],
  awaiting_decision: [tx('Décision du client'), 'warn'],
  accepted: [tx('Acceptée'), 'good'],
  rejected: [tx('Refusée'), 'bad'],
  expired: [tx('Expirée'), 'neutral'],
  cancelled: [tx('Annulée'), 'neutral'],
}
const SUPPLIER: Record<string, [string, Tone]> = {
  invited: [tx('Sans réponse'), 'warn'],
  responded: [tx('A répondu'), 'info'],
  countered: [tx('Contre-offre envoyée'), 'info'],
  declined: [tx('A décliné'), 'bad'],
  accepted: [tx('Retenu'), 'good'],
  rejected: [tx('Écarté'), 'neutral'],
  expired: [tx('Délai passé'), 'neutral'],
}
const DELIVERY: Record<string, [string, Tone]> = {
  pending: [tx('En attente'), 'warn'],
  sent: [tx('Envoyé'), 'good'],
  delivered: [tx('Reçu'), 'good'],
  failed: [tx('Échec'), 'bad'],
  skipped: [tx('Non envoyé'), 'neutral'],
}
const EVENT: Record<string, string> = {
  'negotiation.started': tx('Négociation lancée'),
  'request.sent': tx('Demande envoyée au fournisseur'),
  'supplier.offer': tx('Offre du fournisseur'),
  'supplier.accepted_counter': tx('Contre-offre acceptée par le fournisseur'),
  'supplier.declined': tx('Le fournisseur a décliné'),
  'supplier.reminded': tx('Fournisseur relancé'),
  'counter.sent': tx('Contre-offre envoyée'),
  'offer.accepted': tx('Offre acceptée par le client'),
  'offer.rejected': tx('Offre refusée par le client'),
  'negotiation.cancelled': tx('Négociation annulée par le client'),
  'deadline.reached': tx('Date limite atteinte'),
}

function Pill({ of, value }: { of: Record<string, [string, Tone]>; value: string }) {
  const [label, tone] = of[value] ?? [value, 'neutral' as Tone]
  return <Status tone={tone}>{of[value] ? t(label) : label}</Status>
}

export function NegotiationsAdmin() {
  const [q, setQ] = useState('')
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(1)
  const list = useAsync(() => adminNegotiationsApi.list({ q: q.trim(), status: status || undefined, page, pageSize: PAGE }), [q, status, page])
  return (
    <>
      <PageHead eyebrow={t('Opérations / Négociations')} title={t('Négociations')} description={t('Suivi en lecture seule : ce que les clients demandent, qui répond, et ce qui aboutit.')} />
      <section className="cc-panel cc-table-panel">
        <div className="cc-table-toolbar">
          <Tabs value={status} onChange={(v) => { setStatus(v); setPage(1) }} options={[
            { id: '', label: t('Toutes') }, { id: 'open', label: t('En cours') }, { id: 'awaiting_decision', label: t('Décision du client') },
            { id: 'accepted', label: t('Acceptées') }, { id: 'unsuccessful', label: t('Sans suite') },
          ]} />
          <SearchBox value={q} onChange={(v) => { setQ(v); setPage(1) }} placeholder={t('Objet, client, fournisseur…')} />
        </div>
        {list.loading ? <Loading /> : list.error ? <Failed error={list.error} onRetry={list.reload} /> : !list.data?.items.length ? <Empty icon="message" title={t('Aucune négociation à afficher.')} /> : (
          <>
            <div className="cc-table-wrap">
              <table className="cc-table"><thead><tr><th>{t('Objet')}</th><th>{t('Client')}</th><th>{t('Réponses')}</th><th>{t('Meilleur prix unitaire')}</th><th>{t('État')}</th><th>{t('Date limite')}</th></tr></thead><tbody>
                {list.data.items.map((r) => (
                  <tr key={r.id}>
                    <td><Link to={`/admin/negotiations/${r.id}`}>{r.title}</Link><br /><small className="cc-muted">{shortId(r.id)} · {t('quantité {n}', { n: n(r.quantity) })}</small></td>
                    <td><Person name={r.buyerName} /></td>
                    <td>{t('{a} sur {b}', { a: r.answered, b: r.suppliers })}</td>
                    <td>{r.bestUnitMinor ? money(r.bestUnitMinor, r.currency) : '—'}</td>
                    <td><Pill of={STATUS} value={r.status} /></td>
                    <td>{when(r.deadline)}</td>
                  </tr>
                ))}
              </tbody></table>
            </div>
            <Pager page={page} pageSize={list.data.pageSize || PAGE} total={list.data.total} onPage={setPage} noun={t('négociations')} />
          </>
        )}
      </section>
    </>
  )
}

function Detail({ d }: { d: AdminNegotiationDetail }) {
  const supplier = (id: string) => d.participants.find((p) => p.id === id)?.supplierName ?? ''
  return (
    <>
      <PageHead eyebrow={t('Opérations / Négociations')} title={d.title} description={t('{client} · lancée le {date}', { client: d.buyerName, date: when(d.createdAt) })}>
        <Link className="cc-secondary" to="/admin/negotiations">{t('Retour à la liste')}</Link>
      </PageHead>
      <Strip items={[
        { label: t('État'), value: STATUS[d.status] ? t(STATUS[d.status]![0]) : d.status },
        { label: t('Quantité'), value: n(d.quantity) },
        { label: t('Meilleur prix unitaire'), value: d.bestUnitMinor ? money(d.bestUnitMinor, d.currency) : '—' },
        { label: t('Date limite'), value: when(d.deadline) },
        { label: t('Contre-offres automatiques'), value: d.autoCounter ? t('Oui, {n} tours au plus', { n: d.maxRounds }) : t('Non') },
        ...(d.orderId ? [{ label: t('Commande créée'), value: shortId(d.orderId) }] : []),
      ]} />
      <div className="cc-stack">
      <Panel title={t('Fournisseurs consultés')} wide>
        <div className="cc-table-wrap">
          <table className="cc-table"><thead><tr><th>{t('Fournisseur')}</th><th>{t('Offre demandée')}</th><th>{t('Prix affiché')}</th><th>{t('Réponse')}</th><th>{t('Message au fournisseur')}</th><th>{t('Dernière activité')}</th></tr></thead><tbody>
            {d.participants.map((p) => {
              const last = [...d.messages].reverse().find((m) => m.participantId === p.id)
              return (
                <tr key={p.id}>
                  <td><Person name={p.supplierName} /></td>
                  <td>{p.listingTitle}</td>
                  <td>{money(p.listUnitMinor, d.currency)}</td>
                  <td><Pill of={SUPPLIER} value={p.status} /></td>
                  <td>{last ? <><Pill of={DELIVERY} value={last.state} /> <small className="cc-muted">{last.channel === 'whatsapp' ? 'WhatsApp' : t('Portail')}</small></> : '—'}</td>
                  <td>{when(p.lastActivityAt)}</td>
                </tr>
              )
            })}
          </tbody></table>
        </div>
      </Panel>
      <Panel title={t('Offres et contre-offres')} wide>
        {!d.offers.length ? <Empty icon="message" title={t('Aucune offre pour l’instant.')} /> : (
          <div className="cc-table-wrap">
            <table className="cc-table"><thead><tr><th>{t('Date')}</th><th>{t('Fournisseur')}</th><th>{t('Auteur')}</th><th>{t('Prix unitaire')}</th><th>{t('Livraison')}</th><th>{t('Note')}</th></tr></thead><tbody>
              {d.offers.map((o, i) => (
                <tr key={i}>
                  <td>{when(o.createdAt)}</td>
                  <td>{supplier(o.participantId)}</td>
                  <td>{o.author === 'supplier' ? t('Fournisseur') : o.source === 'strategy' ? t('Trezutil pour le client') : t('Client')}</td>
                  <td>{money(o.unitMinor, d.currency)}</td>
                  <td>{o.deliveryDays === null ? '—' : t('{n} jour(s)', { n: o.deliveryDays })}</td>
                  <td>{o.note || '—'}</td>
                </tr>
              ))}
            </tbody></table>
          </div>
        )}
      </Panel>
      <Panel title={t('Journal')} wide>
        <div className="cc-table-wrap">
          <table className="cc-table"><thead><tr><th>{t('Date')}</th><th>{t('Événement')}</th><th>{t('Fournisseur')}</th></tr></thead><tbody>
            {d.events.map((e, i) => <tr key={i}><td>{when(e.createdAt)}</td><td>{EVENT[e.kind] ? t(EVENT[e.kind]!) : e.kind}</td><td>{supplier(e.participantId) || '—'}</td></tr>)}
          </tbody></table>
        </div>
      </Panel>
      </div>
    </>
  )
}

export function NegotiationAdmin() {
  const { id = '' } = useParams()
  const one = useAsync(() => adminNegotiationsApi.get(id), [id])
  if (one.error) return <Failed error={one.error} onRetry={one.reload} />
  return one.data ? <Detail d={one.data} /> : <Loading />
}
