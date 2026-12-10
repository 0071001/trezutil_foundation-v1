import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { procurementApi, type ProcCompany, type ProcProfile, type ProcRequest } from '@/api/procurement'
import { t, tn } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { Loaded, useAction } from '@/business/ui'
import { profileStore, refreshOrganizations } from '@/shell/profile'
import { BUYER_ROLES } from '@/business/nav'
import { CompanyGate } from '@/procurement/account'
import { Icon } from '@/ui/Icon'
import { Empty } from '@/ui/kit'
import { Avatar, Card, Chip, Meter, timeLeft } from '@/procurement/cards'
import { dateTime, ProcPage, Refusal, StatusBadge } from '@/procurement/common'

/* A company that buys: its identity and rules, then its consultations. */

function ProfileForm({ company, onSaved }: { company?: ProcCompany; onSaved: (p: ProcProfile) => void }) {
  const p = company?.profile
  const action = useAction()
  const [form, setForm] = useState({
    legal_name: p?.legal_name ?? company?.name ?? '', rccm: p?.rccm ?? '', id_nat: p?.id_nat ?? '', nif: p?.nif ?? '', address: p?.address ?? '',
    min_quotes: p?.min_quotes ?? 3, min_response_hours: p?.min_response_hours ?? 72, second_approval: p?.second_approval ?? true,
  })
  const text = (field: 'legal_name' | 'rccm' | 'id_nat' | 'nif' | 'address', label: string, required = false) => (
    <label className={field === 'legal_name' || field === 'address' ? 'full' : ''}>{label}
      <input value={form[field]} required={required} onChange={(e) => setForm({ ...form, [field]: e.target.value })} />
    </label>
  )
  const number = (field: 'min_quotes' | 'min_response_hours', label: string, max: number) => (
    <label>{label}<input type="number" min={1} max={max} value={form[field]} onChange={(e) => setForm({ ...form, [field]: Number(e.target.value) })} /></label>
  )
  const save = (e: FormEvent) => {
    e.preventDefault()
    let saved: ProcProfile | undefined
    void action.run('save', async () => { saved = await procurementApi.saveProfile({ ...form, organization_id: company?.organization_id }) }, () => saved && onSaved(saved))
  }
  return (
    <form className="form-grid biz-form" onSubmit={save}>
      {text('legal_name', t('Raison sociale'), true)}
      {text('rccm', 'RCCM')}
      {text('id_nat', 'Id. Nat.')}
      {text('nif', 'NIF')}
      {text('address', t('Adresse'))}
      {number('min_quotes', t('Offres minimum par demande'), 10)}
      {number('min_response_hours', t('Délai minimum de réponse (heures)'), 720)}
      <label className="full proc-check"><input type="checkbox" checked={form.second_approval} onChange={(e) => setForm({ ...form, second_approval: e.target.checked })} />
        <span>{t('Une seconde personne approuve chaque attribution')}</span></label>
      <p className="full nego-help">{t('Ces règles sont les tiennes : adapte-les à ta procédure d’achat ou à celle de ton bailleur. Trezutil ne certifie pas la conformité légale.')}</p>
      <div className="full"><Refusal error={action.error} /></div>
      <div className="full form-actions"><button type="submit" className="primary-btn" disabled={!!action.busy}>{company?.profile ? t('Enregistrer') : t('Activer les achats')}</button></div>
    </form>
  )
}

function RequestCard({ r }: { r: ProcRequest }) {
  const left = timeLeft(r.deadline)
  return (
    <Link className="pc-card pc-request" to={`/procurement/${r.id}`}>
      <div className="pc-card-head"><span className="pc-ref">{r.number}</span><StatusBadge status={r.status} /></div>
      <h3>{r.title}</h3>
      {r.status === 'consulting' && <Meter received={r.answered ?? 0} wanted={r.min_quotes} total={r.invited ?? 0} />}
      <div className="pc-chips">
        <Chip icon="calendar">{dateTime(r.deadline)}</Chip>
        {r.status === 'consulting' && <Chip icon="clock" tone={left.urgent ? 'amber' : undefined}>{left.label}</Chip>}
        {r.status !== 'consulting' && <Chip icon="building">{t('{n} fournisseurs', { n: r.invited ?? 0 })}</Chip>}
        <Chip icon="wallet">{r.currency}</Chip>
      </div>
    </Link>
  )
}

function Requests({ company }: { company: ProcCompany }) {
  const list = useAsync(() => procurementApi.requests(company.organization_id), [company.organization_id])
  return (
    <Loaded state={list}>{(data) => data.length === 0 ? (
      <Card><Empty icon="orders" title={t('Aucune demande pour l’instant')}>{t('Décris ton besoin, choisis tes fournisseurs : leurs pro forma arrivent scellées jusqu’à la date limite.')}</Empty></Card>
    ) : (
      <>
        <div className="pc-kpis">
          <div><strong>{data.filter((r) => r.status === 'consulting').length}</strong><span>{t('En consultation')}</span></div>
          <div className="amber"><strong>{data.filter((r) => r.status === 'opened' || r.status === 'awaiting_approval').length}</strong><span>{t('À traiter')}</span></div>
          <div className="green"><strong>{data.filter((r) => r.status === 'awarded').length}</strong><span>{t('Attribuées')}</span></div>
        </div>
        <div className="pc-grid">{data.map((r) => <RequestCard key={r.id} r={r} />)}</div>
      </>
    )}</Loaded>
  )
}

function Company({ company }: { company: ProcCompany }) {
  const rules = company.profile!
  const owner = company.role === 'owner' || company.role === 'admin'
  return (
    <>
      <section className="pc-card pc-company">
        <div className="pc-who">
          <Avatar name={rules.legal_name} strong />
          <div>
            <h2>{rules.legal_name}</h2>
            <p>{[rules.rccm && `RCCM ${rules.rccm}`, rules.nif && `NIF ${rules.nif}`, rules.address].filter(Boolean).join(' · ') || t('Complète la fiche : elle figure sur les procès-verbaux.')}</p>
          </div>
        </div>
        <div className="pc-chips">
          <Chip icon="layers">{tn(rules.min_quotes, 'Au moins {n} offre', 'Au moins {n} offres')}</Chip>
          <Chip icon="clock">{t('{n} h pour répondre', { n: rules.min_response_hours })}</Chip>
          <Chip icon="shield" tone={rules.second_approval ? 'green' : undefined}>{rules.second_approval ? t('Double validation') : t('Validation simple')}</Chip>
        </div>
        <div className="pc-actions">
          {BUYER_ROLES.has(company.role) && <Link className="primary-btn" to="/procurement/new"><Icon name="plus" size={16} />{t('Nouvelle demande')}</Link>}
          <Link className="secondary-btn" to="/business/team"><Icon name="user" size={16} />{t('Inviter un collègue')}</Link>
          {owner && <Link className="secondary-btn" to="/procurement/company"><Icon name="settings" size={16} />{t('Fiche et règles')}</Link>}
        </div>
        {rules.second_approval && <p className="nego-help">{t('Pour approuver, il faut un collègue avec le rôle Administrateur.')}</p>}
      </section>
      <h2 className="pc-heading">{t('Demandes de pro forma')}</h2>
      <Requests company={company} />
    </>
  )
}

export function ProcurementHome() {
  return (
    <ProcPage title={t('Demandes de pro forma')} lede={t('Consulte plusieurs fournisseurs, compare leurs offres et garde le procès-verbal.')}>
      <CompanyGate>{(company) => <Company company={company} />}</CompanyGate>
    </ProcPage>
  )
}

function Rules({ company, reload }: { company: ProcCompany; reload: () => void }) {
  const [saved, setSaved] = useState(false)
  if (company.role !== 'owner' && company.role !== 'admin') {
    return <Empty icon="lock" title={t('Ton rôle ne donne pas accès à ces données')}>{t('Le propriétaire ou un administrateur modifie la fiche et les règles.')}</Empty>
  }
  return (
    <Card>
      <ProfileForm company={company} onSaved={() => { setSaved(true); refreshOrganizations(); reload() }} />
      {saved && <p className="form-ok" role="status">{t('Enregistré')}</p>}
    </Card>
  )
}

export function ProcurementCompany() {
  return (
    <ProcPage title={t('Fiche et règles d’achat')} lede={t('L’identité qui figure sur les procès-verbaux, et les règles de tes consultations.')}>
      <CompanyGate>{(company, reload) => <Rules company={company} reload={reload} />}</CompanyGate>
    </ProcPage>
  )
}

/** A new company account, or buying turned on for a company the person already runs. */
function Register() {
  const { signedIn } = useSession()
  const navigate = useNavigate()
  const companies = useAsync(() => procurementApi.companies(), [signedIn], signedIn)
  const profile = profileStore.use()
  const [choice, setChoice] = useState<string | null>(null)
  return (
    <Loaded state={companies}>{(list) => {
      const open = list.filter((c) => !c.profile && (c.role === 'owner' || c.role === 'admin'))
      const chosen = choice ?? (profile.kind === 'company' && open.some((c) => c.organization_id === profile.organizationId) ? profile.organizationId : '')
      const company = open.find((c) => c.organization_id === chosen)
      const saved = (p: ProcProfile) => {
        profileStore.set({ kind: 'company', organizationId: p.organization_id, chosen: true })
        refreshOrganizations()
        navigate('/procurement')
      }
      return (
        <Card title={company ? t('Activer les achats pour cette entreprise') : t('Ton entreprise')}>
          {open.length > 0 && (
            <div className="proc-bar">
              <label>{t('Entreprise')}
                <select value={chosen} onChange={(e) => setChoice(e.target.value)}>
                  <option value="">{t('Nouvelle entreprise')}</option>
                  {open.map((c) => <option key={c.organization_id} value={c.organization_id}>{c.name}</option>)}
                </select>
              </label>
            </div>
          )}
          <ProfileForm key={chosen} company={company} onSaved={saved} />
        </Card>
      )
    }}</Loaded>
  )
}

export function ProcurementRegister() {
  return (
    <ProcPage title={t('Créer un compte entreprise')} lede={t('Un espace propre à ton entreprise, avec son menu et son équipe. Tu passes de ton profil personnel à celui de l’entreprise depuis le menu du compte.')}>
      <Register />
    </ProcPage>
  )
}
