import { useEffect } from 'react'
import { Link, useParams } from 'react-router'
import { procurementApi, type ProcCompany, type ProcView } from '@/api/procurement'
import { formatMinor } from '@/lib/format'
import { t, tx } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { Loaded } from '@/business/ui'
import { Empty } from '@/ui/kit'
import { Comparison } from '@/procurement/Compare'
import { dateOnly, dateTime, quantity } from '@/procurement/common'
import '@/styles/business.css'
import '@/styles/procurement.css'

/*
 * The minutes of a consultation, printed or saved as PDF from the browser: who was consulted, what each answered, what
 * was chosen, why and by whom. It stands alone, outside the application frame, so that every page prints.
 */

const EVENTS: Record<string, string> = {
  launched: tx('Consultation lancée'), extended: tx('Délai prolongé'), invited: tx('Fournisseur ajouté'), quote_received: tx('Offre reçue'),
  declined: tx('Fournisseur ayant décliné'), opened: tx('Offres ouvertes'), awarded: tx('Offre choisie'), approved: tx('Choix approuvé'),
  returned: tx('Choix renvoyé'), cancelled: tx('Consultation annulée'),
}

function Minutes({ view, company }: { view: ProcView; company?: ProcCompany }) {
  const p = company?.profile
  const winner = view.responses.find((r) => r.invitation_id === view.awarded_invitation)
  const money = (v: number) => formatMinor(v, view.currency)
  return (
    <article className="pv">
      <header>
        <h1>{view.status === 'awarded' ? t('Procès-verbal de consultation') : t('Procès-verbal provisoire')}</h1>
        <p><b>{p?.legal_name}</b>{p?.address && `, ${p.address}`}</p>
        <p>{[p?.rccm && `RCCM ${p.rccm}`, p?.id_nat && `Id. Nat. ${p.id_nat}`, p?.nif && `NIF ${p.nif}`].filter(Boolean).join(' · ')}</p>
        <p>{t('Demande {number} : {title}', { number: view.number, title: view.title })}</p>
      </header>

      <section>
        <h2>{t('Déroulement')}</h2>
        <dl>
          <dt>{t('Lancée le')}</dt><dd>{dateTime(view.created_at)} · {view.created_by_name}</dd>
          <dt>{t('Date limite')}</dt><dd>{dateTime(view.deadline)}</dd>
          <dt>{t('Offres ouvertes le')}</dt><dd>{dateTime(view.opened_at)} · {view.opened_by_name}</dd>
          <dt>{t('Règles appliquées')}</dt><dd>{t('{min} offres au minimum', { min: view.min_quotes })}{view.second_approval ? ` · ${t('seconde approbation')}` : ''}</dd>
          {view.derogation && <><dt>{t('Dérogation')}</dt><dd>{view.derogation}</dd></>}
        </dl>
      </section>

      <section>
        <h2>{t('Besoin exprimé')}</h2>
        <ol>{view.lines.map((l) => <li key={l.id}>{quantity(l.quantity_x100)} {l.unit} · {l.designation}{l.specs && ` (${l.specs})`}</li>)}</ol>
        <p>{[view.delivery_place, view.delivery_date && dateOnly(view.delivery_date), view.budget_minor > 0 && t('budget {amount}', { amount: money(view.budget_minor) })].filter(Boolean).join(' · ')}</p>
        {view.conditions && <p>{view.conditions}</p>}
      </section>

      <section>
        <h2>{t('Fournisseurs consultés')}</h2>
        <table className="proc-table">
          <thead><tr><th scope="col">{t('Nom')}</th><th scope="col">{t('Numéro')}</th><th scope="col">{t('Consulté le')}</th><th scope="col">{t('Réponse')}</th></tr></thead>
          <tbody>
            {view.responses.map((r) => (
              <tr key={r.invitation_id}>
                <th scope="row">{r.name}</th><td>+{r.phone}</td><td>{dateTime(r.invited_at)}</td>
                <td>{r.answered ? t('offre reçue le {date}', { date: dateTime(r.answered_at) }) : r.declined_at ? t('a décliné {reason}', { reason: r.decline_reason }) : t('aucune réponse')}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section>
        <h2>{t('Comparaison des offres')}</h2>
        <Comparison lines={view.lines} responses={view.responses} currency={view.currency} cheapest={view.cheapest} chosen={view.awarded_invitation} />
        <ul>
          {view.responses.filter((r) => r.quote).map((r) => (
            <li key={r.invitation_id}>
              <b>{r.quote!.supplier_name}</b> · {[r.quote!.rccm && `RCCM ${r.quote!.rccm}`, r.quote!.id_nat && `Id. Nat. ${r.quote!.id_nat}`, r.quote!.nif && `NIF ${r.quote!.nif}`].filter(Boolean).join(' · ') || t('identifiants non fournis')}
              {` · ${t('version {n} du {date}', { n: r.quote!.revision, date: dateTime(r.quote!.submitted_at) })}`}
              {r.quote!.note && <> · {r.quote!.note}</>}
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2>{t('Décision')}</h2>
        {view.status === 'cancelled' ? <p>{t('Annulée : {reason}', { reason: view.cancel_reason })}</p> : winner?.quote ? (
          <dl>
            <dt>{t('Offre retenue')}</dt><dd>{winner.quote.supplier_name} · {money(winner.quote.total_minor)}</dd>
            <dt>{t('Justification')}</dt><dd>{view.justification || t('Offre complète la moins chère.')}</dd>
            <dt>{t('Choisie par')}</dt><dd>{view.awarded_by_name} · {dateTime(view.awarded_at)} · {t('déclare n’avoir aucun intérêt dans ce fournisseur')}</dd>
            {view.second_approval || view.derogation ? <><dt>{t('Approuvée par')}</dt><dd>{view.approved_at ? `${view.approved_by_name} · ${dateTime(view.approved_at)}` : t('en attente')}</dd></> : null}
          </dl>
        ) : <p>{t('Aucune offre retenue à ce jour.')}</p>}
      </section>

      <section>
        <h2>{t('Journal')}</h2>
        <ul>{view.events.map((e, i) => <li key={i}>{dateTime(e.at)} · {EVENTS[e.kind] ? t(EVENTS[e.kind]!) : e.kind}{e.detail && ` · ${e.detail}`}</li>)}</ul>
      </section>

      <section className="pv-signatures">
        <div><p>{t('Pour la personne qui a choisi')}</p></div>
        <div><p>{t('Pour la personne qui approuve')}</p></div>
      </section>
      <footer>{t('Document établi par Trezutil à partir des offres déposées par les fournisseurs. Il ne constitue pas une attestation de conformité aux règles de passation des marchés.')}</footer>
    </article>
  )
}

export function ProcurementMinutes() {
  const { id = '' } = useParams()
  const { signedIn, user } = useSession()
  const data = useAsync(async () => {
    const [view, companies] = await Promise.all([procurementApi.request(id), procurementApi.companies()])
    return { view, company: companies.find((c) => c.organization_id === view.organization_id) }
  }, [id, signedIn], signedIn)
  const number = data.data?.view.number
  // The browser proposes the page title as the name of the PDF file.
  useEffect(() => { if (number) document.title = `PV-${number}` }, [number])
  return (
    <div className="pv-page">
      <div className="pv-tools">
        <Link className="secondary-btn" to={`/procurement/${id}`}>{t('Retour')}</Link>
        {data.data?.view.opened_at && <button type="button" className="primary-btn" onClick={() => window.print()}>{t('Imprimer ou enregistrer en PDF')}</button>}
      </div>
      {user === null ? <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to={`/login?returnTo=${encodeURIComponent(`/procurement/${id}/pv`)}`}>{t('Se connecter')}</Link>} /> : (
        <Loaded state={data}>{({ view, company }) => view.opened_at ? <Minutes view={view} company={company} />
          : <Empty icon="lock" title={t('Les offres ne sont pas encore ouvertes')} />}</Loaded>
      )}
    </div>
  )
}
