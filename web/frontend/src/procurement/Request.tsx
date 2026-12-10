import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router'
import { procurementApi, type ProcAction, type ProcView } from '@/api/procurement'
import { formatMinor } from '@/lib/format'
import { t, tn } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { CompanyGate } from '@/procurement/account'
import { Loaded, Section, useAction } from '@/business/ui'
import { Icon } from '@/ui/Icon'
import { Badge } from '@/ui/kit'
import { Avatar, Card, Chip, Facts, Meter, Steps, timeLeft } from '@/procurement/cards'
import { Comparison } from '@/procurement/Compare'
import { dateOnly, dateTime, ProcPage, quantity, Refusal, StatusBadge } from '@/procurement/common'

/* One consultation, from sealed quotes to the approved choice. What is offered depends on the stage and the role. */

/** The message a buyer sends from their own WhatsApp: the link only opens for the invited number. */
export function inviteLink(view: Pick<ProcView, 'title' | 'number' | 'deadline'>, supplier: { invitation_id: string; phone: string }, origin: string): string {
  const text = t('Bonjour, nous vous demandons une facture pro forma : {title} ({number}). Répondez avant le {date} sur {link} en vous connectant avec ce numéro.', {
    title: view.title, number: view.number, date: dateTime(view.deadline), link: `${origin}/proforma/${supplier.invitation_id}`,
  })
  return `https://wa.me/${supplier.phone}?text=${encodeURIComponent(text)}`
}

type Run = (action: ProcAction, body?: Record<string, unknown>) => void

function Consulting({ view, run, busy }: { view: ProcView; run: Run; busy: boolean }) {
  const [deadline, setDeadline] = useState('')
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [reason, setReason] = useState('')
  const received = view.responses.filter((r) => r.answered).length
  const due = Date.now() >= new Date(view.deadline).getTime()
  const short = received < view.min_quotes
  return (
    <>
      <Section title={t('Ouverture des offres')}>
        <div className="biz-form form-grid">
          <p className="full">
            {t('{received} offre(s) reçue(s) sur {min} au minimum.', { received, min: view.min_quotes })}{' '}
            {due ? t('La date limite est passée.') : t('Les montants restent scellés jusqu’au {date}.', { date: dateTime(view.deadline) })}
          </p>
          {due && short && received > 0 && (
            <label className="full">{t('Pourquoi ouvrir sous le minimum (une seconde personne devra approuver)')}
              <textarea value={reason} onChange={(e) => setReason(e.target.value)} />
            </label>
          )}
          <div className="full form-actions">
            <button type="button" className="primary-btn" disabled={busy || !due || received === 0} onClick={() => run('open', { reason })}>{t('Ouvrir les offres')}</button>
          </div>
        </div>
      </Section>
      <Section title={t('Prolonger ou ajouter un fournisseur')}>
        <form className="form-grid biz-form" onSubmit={(e: FormEvent) => { e.preventDefault(); if (deadline) run('extend', { deadline: new Date(deadline).toISOString() }) }}>
          <label>{t('Nouvelle date limite')}<input type="datetime-local" value={deadline} onChange={(e) => setDeadline(e.target.value)} required /></label>
          <div className="full form-actions"><button type="submit" className="secondary-btn" disabled={busy}>{t('Prolonger')}</button></div>
        </form>
        <form className="form-grid biz-form" onSubmit={(e: FormEvent) => { e.preventDefault(); run('invite', { name, phone }); setName(''); setPhone('') }}>
          <label>{t('Nom')}<input value={name} onChange={(e) => setName(e.target.value)} required /></label>
          <label>{t('Numéro WhatsApp')}<input type="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+243…" required /></label>
          <div className="full form-actions"><button type="submit" className="secondary-btn" disabled={busy}>{t('Ajouter ce fournisseur')}</button></div>
        </form>
      </Section>
    </>
  )
}

function Award({ view, run, busy }: { view: ProcView; run: Run; busy: boolean }) {
  const [chosen, setChosen] = useState('')
  const [why, setWhy] = useState('')
  const [clear, setClear] = useState(false)
  const needsWhy = !!chosen && (chosen !== view.cheapest || !!view.derogation)
  return (
    <Section title={t('Choisir une offre')}>
      <form className="form-grid biz-form" onSubmit={(e: FormEvent) => { e.preventDefault(); run('award', { invitation_id: chosen, justification: why, no_conflict: clear }) }}>
        <label className="full">{t('Offre retenue')}
          <select value={chosen} onChange={(e) => setChosen(e.target.value)} required>
            <option value="">{t('Choisir…')}</option>
            {view.responses.filter((r) => r.quote).map((r) => <option key={r.invitation_id} value={r.invitation_id}>{r.quote!.supplier_name} · {formatMinor(r.quote!.total_minor, view.currency)}</option>)}
          </select>
        </label>
        <label className="full">{needsWhy ? t('Justification (obligatoire)') : t('Justification (facultative)')}<textarea value={why} onChange={(e) => setWhy(e.target.value)} required={needsWhy} /></label>
        <label className="full proc-check"><input type="checkbox" checked={clear} onChange={(e) => setClear(e.target.checked)} required />
          <span>{t('Je déclare n’avoir aucun intérêt personnel dans ce fournisseur.')}</span></label>
        <div className="full form-actions"><button type="submit" className="primary-btn" disabled={busy || !chosen}>{t('Attribuer')}</button></div>
      </form>
    </Section>
  )
}

function Approval({ view, run, busy }: { view: ProcView; run: Run; busy: boolean }) {
  const [reason, setReason] = useState('')
  const mine = view.awarded_by_me
  if (view.level < 3) return <p className="nego-help">{t('Un administrateur de l’entreprise doit approuver ce choix.')}</p>
  return (
    <Section title={t('Approbation')}>
      <div className="form-grid biz-form">
        {mine && <p className="full">{t('Tu as fait ce choix : une autre personne doit l’approuver.')}</p>}
        <label className="full">{t('Motif du renvoi')}<textarea value={reason} onChange={(e) => setReason(e.target.value)} /></label>
        <div className="full form-actions">
          <button type="button" className="secondary-btn" disabled={busy || !reason.trim()} onClick={() => run('return', { reason })}>{t('Renvoyer')}</button>
          <button type="button" className="primary-btn" disabled={busy || mine} onClick={() => run('approve')}>{t('Approuver')}</button>
        </div>
      </div>
    </Section>
  )
}

function Details({ view, reload }: { view: ProcView; reload: () => void }) {
  const action = useAction()
  const run: Run = (name, body) => void action.run(name, () => procurementApi.act(view.id, name, body), reload)
  const busy = !!action.busy
  const buyer = view.level >= 2
  const winner = view.responses.find((r) => r.invitation_id === view.awarded_invitation)
  const cancel = () => {
    const reason = window.prompt(t('Motif de l’annulation'))
    if (reason?.trim()) run('cancel', { reason })
  }
  return (
    <>
      <Refusal error={action.error} />
      <section className="pc-card pc-summary">
        <div className="pc-card-head">
          <span className="pc-ref">{view.number} · <Link to={`/procurement?entreprise=${view.organization_id}`}>{t('Toutes les demandes')}</Link></span>
          <StatusBadge status={view.status} />
        </div>
        <h2 className="proc-title">{view.title}</h2>
        <Steps status={view.status} approval={view.second_approval || !!view.derogation} />
        <Facts items={[
          { icon: 'calendar', label: t('Date limite'), value: <>{dateTime(view.deadline)}{view.status === 'consulting' && <small>{timeLeft(view.deadline).label}</small>}</> },
          !!view.delivery_place && { icon: 'pin', label: t('Lieu de livraison'), value: view.delivery_place },
          !!view.delivery_date && { icon: 'truck', label: t('Livraison souhaitée le'), value: dateOnly(view.delivery_date) },
          view.budget_minor > 0 && { icon: 'wallet', label: t('Budget estimé'), value: formatMinor(view.budget_minor, view.currency) },
        ]} />
        {view.status === 'consulting' && <Meter received={view.responses.filter((r) => r.answered).length} wanted={view.min_quotes} total={view.responses.length} />}
        {view.status === 'cancelled' && <p className="nego-help">{t('Annulée : {reason}', { reason: view.cancel_reason })}</p>}
        <div className="pc-actions">
          {view.opened_at && <Link className="secondary-btn" to={`/procurement/${view.id}/pv`}><Icon name="file" size={16} />{t('Procès-verbal (PDF)')}</Link>}
          {buyer && view.status !== 'awarded' && view.status !== 'cancelled' && <button type="button" className="secondary-btn pc-quiet" disabled={busy} onClick={cancel}>{t('Annuler la demande')}</button>}
        </div>
      </section>

      {winner && (view.status === 'awarded' || view.status === 'awaiting_approval') && (
        <Card title={t('Offre retenue')} tone="win">
          <div className="pc-who">
            <Avatar name={winner.quote?.supplier_name ?? winner.name} strong />
            <div><h3>{winner.quote?.supplier_name ?? winner.name}</h3><p>{`+${winner.phone}`}</p></div>
            {winner.quote && <strong className="pc-amount">{formatMinor(winner.quote.total_minor, view.currency)}</strong>}
          </div>
          {view.justification && <blockquote className="pc-why">{view.justification}</blockquote>}
          <p className="nego-help">{t('Choisie par {name} le {date}.', { name: view.awarded_by_name || '—', date: dateTime(view.awarded_at) })}</p>
          {view.approved_at && <p className="nego-help">{t('Approuvée par {name} le {date}.', { name: view.approved_by_name || '—', date: dateTime(view.approved_at) })}</p>}
        </Card>
      )}

      {view.opened_at && view.responses.some((r) => r.quote) && (
        <>
          <h2 className="pc-heading">{t('Comparaison des offres')}</h2>
          {view.derogation && <p className="nego-help">{t('Ouverte sous le minimum : {reason}', { reason: view.derogation })}</p>}
          <div className="pc-grid">
            {view.responses.filter((r) => r.quote).sort((a, b) => a.quote!.total_minor - b.quote!.total_minor).map((r) => (
              <article key={r.invitation_id} className={`pc-card pc-offer${r.invitation_id === view.awarded_invitation ? ' win' : ''}`}>
                <div className="pc-who"><Avatar name={r.quote!.supplier_name} /><div><h3>{r.quote!.supplier_name}</h3><p>{tn(r.quote!.lines.filter((l) => l.supplied).length, '{n} ligne fournie', '{n} lignes fournies')}</p></div></div>
                <strong className="pc-amount">{formatMinor(r.quote!.total_minor, view.currency)}</strong>
                <div className="pc-chips">
                  {r.invitation_id === view.awarded_invitation && <Chip icon="check" tone="green">{t('Retenue')}</Chip>}
                  {r.invitation_id === view.cheapest && <Chip icon="star" tone="green">{t('Moins chère complète')}</Chip>}
                  {!r.quote!.complete && <Chip tone="amber">{t('Incomplète')}</Chip>}
                  <Chip icon="truck">{t('{n} jours', { n: r.quote!.delivery_days })}</Chip>
                  <Chip icon="clock">{t('Valable {n} jours', { n: r.quote!.validity_days })}</Chip>
                </div>
              </article>
            ))}
          </div>
          <details className="pc-card pc-details" open={view.status === 'opened'}>
            <summary>{t('Détail ligne par ligne')}</summary>
            <Comparison lines={view.lines} responses={view.responses} currency={view.currency} cheapest={view.cheapest} chosen={view.awarded_invitation} />
          </details>
        </>
      )}

      {buyer && view.status === 'opened' && <Award view={view} run={run} busy={busy} />}
      {view.status === 'awaiting_approval' && <Approval view={view} run={run} busy={busy} />}

      <Card title={t('Le besoin')}>
        <ul className="pc-lines">
          {view.lines.map((l) => <li key={l.id}><b>{quantity(l.quantity_x100)} {l.unit}</b><span>{l.designation}{l.specs && <small>{l.specs}</small>}</span></li>)}
        </ul>
        {view.conditions && <p className="nego-help">{view.conditions}</p>}
      </Card>

      <h2 className="pc-heading">{t('Fournisseurs consultés')}</h2>
      <div className="pc-grid">
        {view.responses.map((r) => (
          <article key={r.invitation_id} className="pc-card pc-supplier">
            <div className="pc-who">
              <Avatar name={r.name} />
              <div><h3>{r.name}</h3><p>{`+${r.phone}`}</p></div>
              <Badge tone={r.answered ? 'green' : r.declined_at ? 'red' : 'neutral'}>{r.answered ? t('Reçue') : r.declined_at ? t('Déclinée') : t('Attendue')}</Badge>
            </div>
            <p className="nego-help">{r.answered ? t('offre reçue le {date}', { date: dateTime(r.answered_at) }) : r.declined_at ? t('a décliné {reason}', { reason: r.decline_reason }) : t('pas encore répondu')}</p>
            {buyer && view.status === 'consulting' && !r.declined_at && !r.answered && (
              <a className="secondary-btn" href={inviteLink(view, r, window.location.origin)} target="_blank" rel="noreferrer"><Icon name="send" size={16} />{t('Envoyer par WhatsApp')}</a>
            )}
          </article>
        ))}
      </div>

      {buyer && view.status === 'consulting' && <Consulting view={view} run={run} busy={busy} />}
    </>
  )
}

function Load({ id }: { id: string }) {
  const { signedIn } = useSession()
  const view = useAsync(() => procurementApi.request(id), [id, signedIn], signedIn)
  return (
    <Loaded state={view}>{(data) => (
      <>
        <Details view={data} reload={view.reload} />
      </>
    )}</Loaded>
  )
}

export function ProcurementRequest() {
  const { id = '' } = useParams()
  return (
    <ProcPage title={t('Consultation')}>
      <CompanyGate>{() => <Load id={id} />}</CompanyGate>
    </ProcPage>
  )
}
