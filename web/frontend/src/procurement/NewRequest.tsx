import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { procurementApi, type ProcCompany } from '@/api/procurement'
import { t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { Loaded, Section, useAction } from '@/business/ui'
import { Empty } from '@/ui/kit'
import { hundredths, ProcPage, Refusal } from '@/procurement/common'

/* The need, the suppliers and the date until which their quotes stay sealed. */

interface LineDraft { designation: string; quantity: string; unit: string; specs: string }
interface SupplierDraft { name: string; phone: string }

const emptyLine = (): LineDraft => ({ designation: '', quantity: '1', unit: '', specs: '' })

/** The local time of a date, as a datetime-local field wants it. */
const localInput = (d: Date) => new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)

function Form({ company }: { company: ProcCompany }) {
  const rules = company.profile!
  const navigate = useNavigate()
  const action = useAction()
  const [title, setTitle] = useState('')
  const [currency, setCurrency] = useState('USD')
  const [place, setPlace] = useState('')
  const [date, setDate] = useState('')
  const [budget, setBudget] = useState('')
  const [conditions, setConditions] = useState('')
  const [deadline, setDeadline] = useState(() => localInput(new Date(Date.now() + (rules.min_response_hours + 24) * 3_600_000)))
  const [lines, setLines] = useState<LineDraft[]>([emptyLine()])
  const [suppliers, setSuppliers] = useState<SupplierDraft[]>(() => Array.from({ length: rules.min_quotes }, () => ({ name: '', phone: '' })))
  const [problem, setProblem] = useState('')

  const line = (i: number, change: Partial<LineDraft>) => setLines(lines.map((l, k) => (k === i ? { ...l, ...change } : l)))
  const supplier = (i: number, change: Partial<SupplierDraft>) => setSuppliers(suppliers.map((s, k) => (k === i ? { ...s, ...change } : s)))

  const launch = (e: FormEvent) => {
    e.preventDefault()
    const amounts = lines.map((l) => hundredths(l.quantity))
    const cap = budget.trim() ? hundredths(budget) : 0
    if (amounts.some((q) => !(q > 0))) return setProblem(t('Chaque ligne demande une quantité, avec au plus deux décimales.'))
    if (Number.isNaN(cap)) return setProblem(t('Le budget doit être un montant positif.'))
    const consulted = suppliers.filter((s) => s.name.trim() || s.phone.trim())
    if (consulted.length < rules.min_quotes) return setProblem(t('Tes règles demandent au moins {n} fournisseurs.', { n: rules.min_quotes }))
    setProblem('')
    let id = ''
    void action.run('launch', async () => {
      id = (await procurementApi.launch({
        organization_id: company.organization_id, title, currency, delivery_place: place, delivery_date: date, budget_minor: cap, conditions,
        deadline: new Date(deadline).toISOString(),
        lines: lines.map((l, i) => ({ designation: l.designation, quantity_x100: amounts[i]!, unit: l.unit, specs: l.specs })),
        suppliers: consulted,
      })).id
    }, () => navigate(`/procurement/${id}`))
  }

  return (
    <form onSubmit={launch}>
      <Section title={t('Le besoin')}>
        <div className="form-grid biz-form">
          <label className="full">{t('Objet de la demande')}<input value={title} onChange={(e) => setTitle(e.target.value)} placeholder={t('Ex. : fournitures de bureau, trimestre 1')} required /></label>
          <label>{t('Monnaie des offres')}<select value={currency} onChange={(e) => setCurrency(e.target.value)}><option>USD</option><option>CDF</option></select></label>
          <label>{t('Budget estimé (jamais montré aux fournisseurs)')}<input inputMode="decimal" value={budget} onChange={(e) => setBudget(e.target.value)} /></label>
          <label>{t('Lieu de livraison')}<input value={place} onChange={(e) => setPlace(e.target.value)} /></label>
          <label>{t('Livraison souhaitée le')}<input type="date" value={date} onChange={(e) => setDate(e.target.value)} /></label>
          <label className="full">{t('Conditions (garantie, paiement, documents demandés…)')}<textarea value={conditions} onChange={(e) => setConditions(e.target.value)} /></label>
        </div>
      </Section>
      <Section title={t('Articles ou services')}>
        {lines.map((l, i) => (
          <fieldset key={i} className="form-grid biz-form proc-line">
            <legend>{t('Ligne {n}', { n: i + 1 })}</legend>
            <label className="full">{t('Désignation')}<input value={l.designation} onChange={(e) => line(i, { designation: e.target.value })} required /></label>
            <label>{t('Quantité')}<input inputMode="decimal" value={l.quantity} onChange={(e) => line(i, { quantity: e.target.value })} required /></label>
            <label>{t('Unité')}<input value={l.unit} onChange={(e) => line(i, { unit: e.target.value })} placeholder={t('pièce, sac, jour…')} /></label>
            <label className="full">{t('Spécifications')}<input value={l.specs} onChange={(e) => line(i, { specs: e.target.value })} /></label>
            {lines.length > 1 && <div className="full form-actions"><button type="button" className="secondary-btn small-btn" onClick={() => setLines(lines.filter((_, k) => k !== i))}>{t('Retirer la ligne')}</button></div>}
          </fieldset>
        ))}
        {lines.length < 50 && <button type="button" className="secondary-btn" onClick={() => setLines([...lines, emptyLine()])}>{t('Ajouter une ligne')}</button>}
      </Section>
      <Section title={t('Fournisseurs consultés')}>
        <p className="nego-help">{t('Chaque fournisseur dépose son offre en se connectant avec le numéro que tu indiques. Il ne voit ni les autres, ni ton budget.')}</p>
        {suppliers.map((s, i) => (
          <fieldset key={i} className="form-grid biz-form proc-line">
            <legend>{t('Fournisseur {n}', { n: i + 1 })}</legend>
            <label>{t('Nom')}<input value={s.name} onChange={(e) => supplier(i, { name: e.target.value })} /></label>
            <label>{t('Numéro WhatsApp')}<input type="tel" value={s.phone} onChange={(e) => supplier(i, { phone: e.target.value })} placeholder="+243…" /></label>
          </fieldset>
        ))}
        {suppliers.length < 20 && <button type="button" className="secondary-btn" onClick={() => setSuppliers([...suppliers, { name: '', phone: '' }])}>{t('Ajouter un fournisseur')}</button>}
      </Section>
      <Section title={t('Date limite')}>
        <div className="form-grid biz-form">
          <label>{t('Les offres sont reçues jusqu’au')}<input type="datetime-local" value={deadline} onChange={(e) => setDeadline(e.target.value)} required /></label>
          <p className="full nego-help">{t('Au moins {n} heures selon tes règles. Personne ne voit les montants avant cette date.', { n: rules.min_response_hours })}</p>
        </div>
      </Section>
      {problem && <div className="state-error" role="alert"><span>{problem}</span></div>}
      <Refusal error={action.error} />
      <div className="form-actions proc-submit"><button type="submit" className="primary-btn" disabled={!!action.busy}>{t('Lancer la consultation')}</button></div>
    </form>
  )
}

function Chooser() {
  const { signedIn } = useSession()
  const [params] = useSearchParams()
  const companies = useAsync(() => procurementApi.companies(), [signedIn], signedIn)
  return (
    <Loaded state={companies}>{(list) => {
      const wanted = params.get('entreprise')
      const company = list.find((c) => c.profile && c.organization_id === wanted) ?? list.find((c) => c.profile)
      if (!company) return <Empty icon="building" title={t('Active d’abord les achats de ton entreprise')} action={<Link className="primary-btn" to="/procurement">{t('Continuer')}</Link>} />
      return <><p className="nego-help">{company.profile!.legal_name}</p><Form key={company.organization_id} company={company} /></>
    }}</Loaded>
  )
}

export function NewProcurement() {
  return (
    <ProcPage title={t('Nouvelle demande')}>
      <Chooser />
    </ProcPage>
  )
}
