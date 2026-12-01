import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { consoleApi, INVITABLE_ROLES, type BusinessDetails, type StoreDetails } from '@/api/console'
import { locale, t, tn } from '@/lib/i18n'
import { roleLabel } from '@/business/nav'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty, ErrorNote } from '@/ui/kit'
import { BusinessPage, Loaded, Row, Section, Stats, useAction, type Business } from '@/business/ui'

/* The business itself: who works in it, what buyers read about it, and its credits and connections. */

const day = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })
}

function Team({ org }: Business) {
  const id = org.organization_id
  const team = useAsync(() => consoleApi.team(id), [id])
  const action = useAction()
  const [phone, setPhone] = useState('')
  const [role, setRole] = useState<string>('staff')
  const invite = (e: FormEvent) => {
    e.preventDefault()
    if (!phone.trim()) return
    void action.run('invite', () => consoleApi.invite(id, phone.trim(), role), () => { setPhone(''); team.reload() })
  }
  return (
    <Loaded state={team}>{(data) => (
      <>
        {action.error && <ErrorNote error={action.error} />}
        <Section title={t('Membres')}>
          <div className="list">
            {data.members.map((m) => (
              <Row key={m.userId} icon="user" title={`${m.displayName || m.phone}${m.you ? ` (${t('toi')})` : ''}`} detail={[m.phone, t('depuis le {date}', { date: day(m.joinedAt) })].filter(Boolean).join(' · ')}
                side={data.canManage && !m.you && m.role !== 'owner' ? (
                  <select aria-label={t('Rôle de {name}', { name: m.displayName || m.phone })} value={m.role} disabled={!!action.busy}
                    onChange={(e) => void action.run(m.userId, () => consoleApi.changeRole(id, m.userId, e.target.value), team.reload)}>
                    {INVITABLE_ROLES.map((r) => <option key={r} value={r}>{roleLabel(r)}</option>)}
                  </select>
                ) : <Badge>{roleLabel(m.role)}</Badge>}>
                {data.canManage && !m.you && m.role !== 'owner' && (
                  <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
                    onClick={() => { if (window.confirm(t('Retirer cette personne de l’entreprise ?'))) void action.run(m.userId, () => consoleApi.removeMember(id, m.userId), team.reload) }}>{t('Retirer')}</button>
                )}
              </Row>
            ))}
          </div>
        </Section>
        {data.invitations.length > 0 && (
          <Section title={t('Invitations en attente')}>
            <div className="list">
              {data.invitations.map((i) => (
                <Row key={i.id} icon="send" title={i.phone} detail={t('{role} · expire le {date}', { role: roleLabel(i.role), date: day(i.expiresAt) })}>
                  {data.canManage && <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => void action.run(i.id, () => consoleApi.revokeInvitation(id, i.id), team.reload)}>{t('Annuler')}</button>}
                </Row>
              ))}
            </div>
          </Section>
        )}
        {data.canManage ? (
          <Section title={t('Inviter une personne')}>
            <form className="form-grid biz-form" onSubmit={invite}>
              <label>{t('Numéro de téléphone')}<input type="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+243…" required /></label>
              <label>{t('Rôle')}<select value={role} onChange={(e) => setRole(e.target.value)}>{INVITABLE_ROLES.map((r) => <option key={r} value={r}>{roleLabel(r)}</option>)}</select></label>
              <div className="full form-actions"><button type="submit" className="primary-btn" disabled={!!action.busy || !phone.trim()}>{t('Inviter')}</button></div>
            </form>
            <p className="nego-help">{t('La personne rejoint l’entreprise en se connectant avec ce numéro.')}</p>
          </Section>
        ) : <p className="nego-help">{t('Seuls le propriétaire et un administrateur gèrent l’équipe.')}</p>}
      </>
    )}</Loaded>
  )
}

export function BusinessTeam() {
  return <BusinessPage title={t('Équipe')} lede={t('Les personnes qui gèrent ton entreprise avec toi, et leur rôle.')}>{(b) => <Team {...b} />}</BusinessPage>
}

type Field<K> = [key: K, label: string, kind?: 'area' | 'email' | 'tel']

/** A form over a record: only what the person changed is sent. */
function RecordForm<T extends object>({ name, initial, fields, canEdit, save }: { name: string; initial: T; fields: Field<keyof T & string>[]; canEdit: boolean; save: (changes: Partial<T>) => Promise<unknown> }) {
  const [saved, setSaved] = useState<T>(initial)
  const [value, setValue] = useState<T>(initial)
  const [done, setDone] = useState(false)
  const action = useAction()
  const changes = Object.fromEntries(fields.filter(([k]) => value[k] !== saved[k]).map(([k]) => [k, String(value[k] ?? '').trim()])) as Partial<T>
  const dirty = Object.keys(changes).length > 0
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!dirty) return
    void action.run('save', () => save(changes), () => { setSaved(value); setDone(true) })
  }
  return (
    <form className="form-grid biz-form" onSubmit={submit} aria-label={name}>
      {fields.map(([key, label, kind]) => (
        <label key={key} className={kind === 'area' ? 'full' : ''}>{label}
          {kind === 'area'
            ? <textarea rows={3} value={String(value[key] ?? '')} disabled={!canEdit} onChange={(e) => { setDone(false); setValue({ ...value, [key]: e.target.value }) }} />
            : <input type={kind ?? 'text'} value={String(value[key] ?? '')} disabled={!canEdit} onChange={(e) => { setDone(false); setValue({ ...value, [key]: e.target.value }) }} />}
        </label>
      ))}
      {canEdit && (
        <div className="full form-actions">
          {action.error && <ErrorNote error={action.error} />}
          {done && <span className="form-ok" role="status">{t('Enregistré')}</span>}
          <button type="submit" className="primary-btn" disabled={!dirty || !!action.busy} aria-busy={!!action.busy}>{t('Enregistrer')}</button>
        </div>
      )}
    </form>
  )
}

function CompanyForm({ org, manager }: Business) {
  const details = useAsync(() => consoleApi.business(org.organization_id), [org.organization_id])
  const fields: Field<keyof BusinessDetails>[] = [
    ['displayName', t('Nom commercial')], ['legalName', t('Raison sociale')], ['phone', t('Téléphone'), 'tel'], ['email', t('E-mail'), 'email'],
    ['city', t('Ville')], ['province', t('Province')], ['address', t('Adresse')], ['description', t('Présentation'), 'area'],
  ]
  return <Loaded state={details}>{(d) => <RecordForm name={t('Fiche de l’entreprise')} initial={d} fields={fields} canEdit={manager} save={(c) => consoleApi.updateBusiness(org.organization_id, c)} />}</Loaded>
}

function StoreForm({ storeId, manager }: { storeId: string; manager: boolean }) {
  const details = useAsync(() => consoleApi.store(storeId), [storeId])
  const fields: Field<keyof StoreDetails>[] = [
    ['name', t('Nom de la boutique')], ['phone', t('Téléphone'), 'tel'], ['email', t('E-mail'), 'email'], ['city', t('Ville')], ['province', t('Province')], ['address', t('Adresse')], ['description', t('Présentation'), 'area'],
  ]
  return <Loaded state={details}>{(d) => <RecordForm name={t('Boutique')} initial={d} fields={fields} canEdit={manager} save={(c) => consoleApi.updateStore(storeId, c)} />}</Loaded>
}

function SettingsScreen(b: Business) {
  const { org, manager } = b
  const verified = org.verification_status === 'verified'
  return (
    <>
      <div className="nego-callout">
        <span>{verified ? t('Ton entreprise est vérifiée par Trezutil.') : t('Ton entreprise n’est pas encore vérifiée. Envoie ses documents pour que les acheteurs le sachent.')}</span>
        {!verified && <Link className="secondary-btn small-btn" to="/supplier">{t('Vérification')}</Link>}
      </div>
      <Section title={t('Fiche de l’entreprise')}><CompanyForm {...b} /></Section>
      {org.stores.map((s) => <Section key={s.id} title={t('Boutique « {name} »', { name: s.name })}><StoreForm storeId={s.id} manager={manager} /></Section>)}
      {!org.stores.length && <p className="nego-help">{t('Aucune boutique ouverte.')} <Link to="/business/offers">{t('Ouvrir ma boutique')}</Link></p>}
    </>
  )
}

export function BusinessSettings() {
  return <BusinessPage title={t('Fiche et boutique')} lede={t('Ce que les acheteurs lisent sur ton entreprise.')}>{(b) => <SettingsScreen {...b} />}</BusinessPage>
}

function Usage({ org }: Business) {
  const id = org.organization_id
  const usage = useAsync(() => consoleApi.usage(id), [id])
  const links = useAsync(() => consoleApi.integrations(id), [id])
  return (
    <>
      <Section title={t('Crédits')}>
        <Loaded state={usage}>{(u) => !u.accounts.length ? <Empty icon="wallet" title={t('Aucun compte de crédits')}>{t('Les crédits de ton entreprise apparaîtront ici.')}</Empty> : (
          <>
            {u.accounts.map((a) => <Stats key={a.accountId} items={[{ label: t('Solde'), value: a.balance }, { label: t('Accordés'), value: a.granted }, { label: t('Consommés'), value: a.consumed }, { label: t('Réservés'), value: a.reserved }]} />)}
            {u.subscription && <p className="nego-help">{t('Formule : {name}', { name: u.subscription.plan.name })}</p>}
            {u.ledger.length > 0 && (
              <div className="list">{u.ledger.slice(0, 20).map((e) => <Row key={e.id} icon="history" title={e.actionType || e.kind} detail={`${day(e.createdAt)} · ${t('solde {n}', { n: e.balanceAfter })}`} side={<b className="biz-amount">{e.amount}</b>} />)}</div>
            )}
          </>
        )}</Loaded>
      </Section>
      <Section title={t('Connexions')}>
        <Loaded state={links}>{(c) => !c.providers.length && !c.channels.length ? <p className="nego-help">{t('Aucune connexion propre à ton entreprise : les services de Trezutil s’appliquent.')}</p> : (
          <div className="list">
            {c.channels.map((x) => <Row key={x.id} icon="message" title={x.channel} detail={x.externalId} side={<Badge tone={x.status === 'active' ? 'green' : 'neutral'}>{x.status}</Badge>} />)}
            {c.providers.map((p) => <Row key={p.id} icon="link" title={p.name} detail={`${p.type} · ${tn(p.capabilities.length, '{n} fonction', '{n} fonctions')}`} side={<Badge tone={p.status.toLowerCase() === 'active' ? 'green' : 'neutral'}>{p.status}</Badge>} />)}
          </div>
        )}</Loaded>
      </Section>
    </>
  )
}

export function BusinessUsage() {
  return <BusinessPage title={t('Crédits et connexions')} lede={t('Les crédits de ton entreprise et les services qui lui sont reliés.')}>{(b) => <Usage {...b} />}</BusinessPage>
}
