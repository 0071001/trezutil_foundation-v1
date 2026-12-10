import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { procurementApi, type ProcCompany, type ProcProfile, type ProcRequest } from '@/api/procurement'
import { t, tn } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { Loaded, Section, useAction } from '@/business/ui'
import { profileStore } from '@/shell/profile'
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

function Companies() {
  const { signedIn } = useSession()
  const companies = useAsync(() => procurementApi.companies(), [signedIn], signedIn)
  const profile = profileStore.use()
  const [params] = useSearchParams()
  const [chosen, setChosen] = useState(params.get('entreprise') ?? '')
  const [editing, setEditing] = useState(false)
  const [adding, setAdding] = useState(false)
  return (
    <Loaded state={companies}>{(list) => {
      const company = list.find((c) => c.organization_id === chosen) ?? list.find((c) => c.organization_id === profile.organizationId) ?? list.find((c) => c.profile) ?? list[0]
      const saved = (p: ProcProfile) => { setEditing(false); setAdding(false); setChosen(p.organization_id); companies.reload() }
      if (!company || adding) {
        return (
          <Section title={t('Inscrire mon entreprise')} action={company && <button type="button" className="secondary-btn small-btn" onClick={() => setAdding(false)}>{t('Annuler')}</button>}>
            <ProfileForm onSaved={saved} />
          </Section>
        )
      }
      const owner = company.role === 'owner' || company.role === 'admin'
      const buyer = owner || company.role === 'manager' || company.role === 'operations'
      return (
        <>
          {list.length > 1 && (
            <div className="proc-bar">
              <label>{t('Entreprise')}
                <select value={company.organization_id} onChange={(e) => { setChosen(e.target.value); setEditing(false) }}>
                  {list.map((c) => <option key={c.organization_id} value={c.organization_id}>{c.profile?.legal_name ?? c.name}</option>)}
                </select>
              </label>
            </div>
          )}
          {!company.profile ? (
            <Card title={t('Activer les achats pour cette entreprise')}>
              <p className="pc-strong">{company.name}</p>
              {owner ? <ProfileForm key={company.organization_id} company={company} onSaved={saved} />
                : <p className="nego-help">{t('Le propriétaire ou un administrateur doit d’abord activer les achats.')}</p>}
              <button type="button" className="secondary-btn small-btn" onClick={() => setAdding(true)}>{t('Autre entreprise')}</button>
            </Card>
          ) : (
            <>
              <section className="pc-card pc-company">
                <div className="pc-who">
                  <Avatar name={company.profile.legal_name} strong />
                  <div>
                    <h2>{company.profile.legal_name}</h2>
                    <p>{[company.profile.rccm && `RCCM ${company.profile.rccm}`, company.profile.nif && `NIF ${company.profile.nif}`, company.profile.address].filter(Boolean).join(' · ') || t('Complète la fiche : elle figure sur les procès-verbaux.')}</p>
                  </div>
                </div>
                <div className="pc-chips">
                  <Chip icon="layers">{tn(company.profile.min_quotes, 'Au moins {n} offre', 'Au moins {n} offres')}</Chip>
                  <Chip icon="clock">{t('{n} h pour répondre', { n: company.profile.min_response_hours })}</Chip>
                  <Chip icon="shield" tone={company.profile.second_approval ? 'green' : undefined}>{company.profile.second_approval ? t('Double validation') : t('Validation simple')}</Chip>
                </div>
                <div className="pc-actions">
                  {buyer && <Link className="primary-btn" to={`/procurement/new?entreprise=${company.organization_id}`}><Icon name="plus" size={16} />{t('Nouvelle demande')}</Link>}
                  <Link className="secondary-btn" to="/business/team" onClick={() => profileStore.set({ kind: 'company', organizationId: company.organization_id, chosen: true })}><Icon name="user" size={16} />{t('Inviter un collègue')}</Link>
                  {owner && <button type="button" className="secondary-btn" aria-expanded={editing} onClick={() => setEditing(!editing)}><Icon name="settings" size={16} />{editing ? t('Fermer') : t('Fiche et règles')}</button>}
                  <button type="button" className="secondary-btn" onClick={() => setAdding(true)}><Icon name="building" size={16} />{t('Autre entreprise')}</button>
                </div>
                {company.profile.second_approval && <p className="nego-help">{t('Pour approuver, il faut un collègue avec le rôle Administrateur.')}</p>}
                {editing && <ProfileForm key={company.organization_id} company={company} onSaved={saved} />}
              </section>
              <h2 className="pc-heading">{t('Demandes de pro forma')}</h2>
              <Requests company={company} />
            </>
          )}
        </>
      )
    }}</Loaded>
  )
}

export function ProcurementHome() {
  return (
    <ProcPage title={t('Demandes de pro forma')} lede={t('Consulte plusieurs fournisseurs, compare leurs offres et garde le procès-verbal.')}>
      <Companies />
    </ProcPage>
  )
}
