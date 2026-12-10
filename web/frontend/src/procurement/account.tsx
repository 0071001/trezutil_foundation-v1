import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { procurementApi, type ProcCompany } from '@/api/procurement'
import { Loaded } from '@/business/ui'
import { t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { profileStore } from '@/shell/profile'
import { Empty } from '@/ui/kit'

/*
 * The buying screens belong to a company account: they open once a company is registered and the person acts as it.
 * This only organises the screens; the server authorises every call from the person's membership.
 */
export function CompanyGate({ children }: { children: (company: ProcCompany, reload: () => void) => ReactNode }) {
  const { signedIn } = useSession()
  const companies = useAsync(() => procurementApi.companies(), [signedIn], signedIn)
  const profile = profileStore.use()
  return (
    <Loaded state={companies}>{(list) => {
      const buying = list.filter((c) => c.profile)
      const company = profile.kind === 'company' ? buying.find((c) => c.organization_id === profile.organizationId) : undefined
      if (company) return <div key={company.organization_id}>{children(company, companies.reload)}</div>
      if (buying.length > 0) {
        return (
          <Empty icon="building" title={t('Passe au profil de ton entreprise')} action={
            <div className="pc-actions pc-switch">
              {buying.map((c) => (
                <button type="button" key={c.organization_id} className="primary-btn" onClick={() => profileStore.set({ kind: 'company', organizationId: c.organization_id, chosen: true })}>
                  {c.profile!.legal_name}
                </button>
              ))}
            </div>
          }>{t('Les achats se font au nom de l’entreprise. Tu peux revenir à ton profil personnel depuis le menu du compte.')}</Empty>
        )
      }
      return (
        <Empty icon="building" title={t('Les achats sont réservés aux comptes entreprise')} action={<Link className="primary-btn" to="/procurement/register">{t('Créer un compte entreprise')}</Link>}>
          {t('Enregistre ton entreprise pour consulter plusieurs fournisseurs et comparer leurs pro forma.')}
        </Empty>
      )
    }}</Loaded>
  )
}
