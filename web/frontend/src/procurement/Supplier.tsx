import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { procurementApi, type ProcInvited } from '@/api/procurement'
import { formatMinor } from '@/lib/format'
import { t, tn } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { Loaded, Section, useAction } from '@/business/ui'
import { Badge, Empty } from '@/ui/kit'
import { Avatar, Card, Chip, Facts, timeLeft } from '@/procurement/cards'
import { dateOnly, dateTime, hundredths, ProcPage, quantity, Refusal } from '@/procurement/common'

/* The supplier's side: the consultations addressed to their number, and their sealed pro forma. */

function state(v: ProcInvited): [string, 'green' | 'amber' | 'neutral' | 'red' | 'blue'] {
  if (v.result === 'selected') return [t('Ton offre est retenue'), 'green']
  if (v.result === 'not_selected') return [t('Non retenue'), 'neutral']
  if (v.result === 'cancelled') return [t('Annulée'), 'red']
  if (v.declined) return [t('Déclinée'), 'neutral']
  if (v.quote) return [t('Offre envoyée'), 'blue']
  return v.open ? [t('À répondre'), 'amber'] : [t('Date passée'), 'neutral']
}

export function ProFormaList() {
  const { signedIn } = useSession()
  const list = useAsync(() => procurementApi.received(), [signedIn], signedIn)
  return (
    <ProcPage title={t('Pro forma demandées')} eyebrow={t('ESPACE FOURNISSEUR')} lede={t('Les demandes adressées à ton numéro.')}>
      <Loaded state={list}>{(data) => data.length === 0 ? (
        <Empty icon="orders" title={t('Aucune demande pour ton numéro')}>{t('Une entreprise qui consulte ton numéro apparaît ici.')}</Empty>
      ) : (
        <div className="pc-grid">
          {data.map((v) => {
            const [label, tone] = state(v)
            const left = timeLeft(v.deadline)
            return (
              <Link key={v.invitation_id} className={`pc-card pc-request${v.result === 'selected' ? ' win' : ''}`} to={`/proforma/${v.invitation_id}`}>
                <div className="pc-card-head"><span className="pc-ref">{v.number}</span><Badge tone={tone}>{label}</Badge></div>
                <h3>{v.title}</h3>
                <div className="pc-who"><Avatar name={v.buyer} /><div><p className="pc-strong">{v.buyer}</p></div></div>
                <div className="pc-chips">
                  <Chip icon="calendar">{dateTime(v.deadline)}</Chip>
                  {v.open && <Chip icon="clock" tone={left.urgent ? 'amber' : undefined}>{left.label}</Chip>}
                  <Chip icon="layers">{tn(v.lines.length, '{n} ligne', '{n} lignes')}</Chip>
                </div>
              </Link>
            )
          })}
        </div>
      )}</Loaded>
    </ProcPage>
  )
}

interface Answer { price: string; supplied: boolean; note: string }

const money = (minor: number) => (minor / 100).toFixed(2).replace(/\.00$/, '')

function QuoteForm({ view, reload }: { view: ProcInvited; reload: () => void }) {
  const q = view.quote
  const action = useAction()
  const [problem, setProblem] = useState('')
  const [sent, setSent] = useState(false)
  const [identity, setIdentity] = useState({ supplier_name: q?.supplier_name ?? view.name, rccm: q?.rccm ?? '', id_nat: q?.id_nat ?? '', nif: q?.nif ?? '' })
  const [vat, setVat] = useState(q ? String(q.vat_bps / 100) : '0')
  const [delivery, setDelivery] = useState(String(q?.delivery_days ?? 7))
  const [validity, setValidity] = useState(String(q?.validity_days ?? 30))
  const [terms, setTerms] = useState(q?.payment_terms ?? '')
  const [note, setNote] = useState(q?.note ?? '')
  const [answers, setAnswers] = useState<Record<string, Answer>>(() => Object.fromEntries(view.lines.map((l) => {
    const a = q?.lines.find((x) => x.line_id === l.id)
    return [l.id, { price: a?.supplied ? money(a.unit_minor) : '', supplied: a ? a.supplied : true, note: a?.note ?? '' }]
  })))
  const answer = (id: string, change: Partial<Answer>) => { setSent(false); setAnswers({ ...answers, [id]: { ...answers[id]!, ...change } }) }

  // The same rounding as the server, which computes the amounts that count.
  const subtotal = view.lines.reduce((sum, l) => {
    const a = answers[l.id]!
    const unit = hundredths(a.price)
    return a.supplied && unit > 0 ? sum + Math.round((unit * l.quantity_x100) / 100) : sum
  }, 0)
  const rate = hundredths(vat || '0')
  const total = subtotal + (rate >= 0 ? Math.round((subtotal * rate) / 10_000) : 0)

  const send = (e: FormEvent) => {
    e.preventDefault()
    if (view.lines.some((l) => answers[l.id]!.supplied && !(hundredths(answers[l.id]!.price) > 0))) return setProblem(t('Donne un prix à chaque ligne fournie, ou décoche-la.'))
    if (Number.isNaN(rate)) return setProblem(t('La TVA va de 0 à 50 %.'))
    setProblem('')
    void action.run('send', () => procurementApi.quote(view.invitation_id, {
      ...identity, vat_bps: rate, delivery_days: Number(delivery), validity_days: Number(validity), payment_terms: terms, note,
      lines: view.lines.map((l) => ({ line_id: l.id, supplied: answers[l.id]!.supplied, unit_minor: answers[l.id]!.supplied ? hundredths(answers[l.id]!.price) : 0, note: answers[l.id]!.note })),
    }), () => { setSent(true); reload() })
  }

  const decline = () => {
    const reason = window.prompt(t('Pourquoi décliner ? (facultatif)'))
    if (reason !== null) void action.run('decline', () => procurementApi.decline(view.invitation_id, reason), reload)
  }

  return (
    <form onSubmit={send}>
      <Section title={t('Tes prix ({currency}, par unité, hors TVA)', { currency: view.currency })}>
        {view.lines.map((l) => (
          <fieldset key={l.id} className="form-grid biz-form proc-line">
            <legend>{quantity(l.quantity_x100)} {l.unit} · {l.designation}</legend>
            {l.specs && <p className="full nego-help">{l.specs}</p>}
            <label className="full proc-check"><input type="checkbox" checked={answers[l.id]!.supplied} onChange={(e) => answer(l.id, { supplied: e.target.checked })} /><span>{t('Je fournis cette ligne')}</span></label>
            {answers[l.id]!.supplied && <label>{t('Prix unitaire')}<input inputMode="decimal" aria-label={t('Prix unitaire de {name}', { name: l.designation })} value={answers[l.id]!.price} onChange={(e) => answer(l.id, { price: e.target.value })} /></label>}
            <label>{t('Remarque')}<input value={answers[l.id]!.note} onChange={(e) => answer(l.id, { note: e.target.value })} /></label>
          </fieldset>
        ))}
      </Section>
      <Section title={t('Ton entreprise et tes conditions')}>
        <div className="form-grid biz-form">
          <label className="full">{t('Nom de ton entreprise')}<input value={identity.supplier_name} onChange={(e) => setIdentity({ ...identity, supplier_name: e.target.value })} required /></label>
          <label>RCCM<input value={identity.rccm} onChange={(e) => setIdentity({ ...identity, rccm: e.target.value })} /></label>
          <label>Id. Nat.<input value={identity.id_nat} onChange={(e) => setIdentity({ ...identity, id_nat: e.target.value })} /></label>
          <label>NIF<input value={identity.nif} onChange={(e) => setIdentity({ ...identity, nif: e.target.value })} /></label>
          <label>{t('TVA (%)')}<input inputMode="decimal" value={vat} onChange={(e) => setVat(e.target.value)} /></label>
          <label>{t('Délai de livraison (jours)')}<input type="number" min={0} max={730} value={delivery} onChange={(e) => setDelivery(e.target.value)} required /></label>
          <label>{t('Validité de l’offre (jours)')}<input type="number" min={1} max={365} value={validity} onChange={(e) => setValidity(e.target.value)} required /></label>
          <label className="full">{t('Conditions de paiement')}<input value={terms} onChange={(e) => setTerms(e.target.value)} /></label>
          <label className="full">{t('Note')}<textarea value={note} onChange={(e) => setNote(e.target.value)} /></label>
        </div>
      </Section>
      <p className="pc-total" aria-live="polite">{t('Total avec TVA : {amount}', { amount: formatMinor(total, view.currency) })}</p>
      {problem && <div className="state-error" role="alert"><span>{problem}</span></div>}
      <Refusal error={action.error} />
      {sent && <p className="nego-help" role="status">{t('Offre envoyée. Elle reste scellée jusqu’à la date limite ; tu peux la modifier d’ici là.')}</p>}
      <div className="form-actions proc-submit">
        {!q && <button type="button" className="secondary-btn" disabled={!!action.busy} onClick={decline}>{t('Décliner')}</button>}
        <button type="submit" className="primary-btn" disabled={!!action.busy}>{q ? t('Remplacer mon offre') : t('Envoyer mon offre')}</button>
      </div>
      <p className="nego-help">{t('La facture normalisée reste la tienne : cette pro forma ne la remplace pas.')}</p>
    </form>
  )
}

function Invitation({ view, reload }: { view: ProcInvited; reload: () => void }) {
  const [label, tone] = state(view)
  return (
    <>
      <section className="pc-card pc-summary">
        <div className="pc-card-head"><span className="pc-ref">{view.number} · <Link to="/proforma">{t('Toutes mes demandes')}</Link></span><Badge tone={tone}>{label}</Badge></div>
        <h2 className="proc-title">{view.title}</h2>
        <div className="pc-who"><Avatar name={view.buyer} strong /><div><p className="pc-strong">{view.buyer}</p><p>{t('vous demande une facture pro forma')}</p></div></div>
        <Facts items={[
          { icon: 'calendar', label: t('Date limite'), value: <>{dateTime(view.deadline)}{view.open && <small>{timeLeft(view.deadline).label}</small>}</> },
          !!view.delivery_place && { icon: 'pin', label: t('Lieu de livraison'), value: view.delivery_place },
          !!view.delivery_date && { icon: 'truck', label: t('Livraison souhaitée le'), value: dateOnly(view.delivery_date) },
          view.open && { icon: 'lock', label: t('Confidentialité'), value: t('Offre scellée jusqu’à la date limite') },
        ]} />
        {view.conditions && <p className="nego-help">{view.conditions}</p>}
      </section>
      {view.open ? <QuoteForm key={view.invitation_id} view={view} reload={reload} /> : (
        <Card title={t('Ton offre')}>
          {view.quote ? <p>{view.quote.supplier_name} · <b>{formatMinor(view.quote.total_minor, view.currency)}</b></p> : <p className="nego-help">{t('Tu n’as pas envoyé d’offre pour cette demande.')}</p>}
        </Card>
      )}
    </>
  )
}

export function ProFormaInvitation() {
  const { id = '' } = useParams()
  const { signedIn } = useSession()
  const view = useAsync(() => procurementApi.invitation(id), [id, signedIn], signedIn)
  return (
    <ProcPage title={t('Demande de pro forma')} eyebrow={t('ESPACE FOURNISSEUR')}>
      {view.error?.status === 404 ? (
        <Empty icon="lock" title={t('Cette demande n’est pas adressée à ce numéro')}>{t('Connecte-toi avec le numéro sur lequel tu as reçu le message.')}</Empty>
      ) : <Loaded state={view}>{(data) => <Invitation view={data} reload={view.reload} />}</Loaded>}
    </ProcPage>
  )
}
