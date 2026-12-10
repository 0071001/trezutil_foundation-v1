import { useEffect, useState, useSyncExternalStore } from 'react'
import { procurementApi } from '@/api/procurement'
import { sellerApi, type SellerOrganization } from '@/api/seller'
import { createLocalStore } from '@/lib/localStore'
import { tx } from '@/lib/i18n'

/*
 * Who the person acts as: themselves, or one of the company accounts they belong to (GET /sellers/me). The choice is
 * kept on this device; the backend still derives identity from the access token only.
 */

export interface Profile {
  kind: 'personal' | 'company'
  organizationId: string
  /** True once the person (or opening a business screen) has chosen; until then a member of a business acts as it. */
  chosen?: boolean
}

export const profileStore = createLocalStore<Profile>('profile', { kind: 'personal', organizationId: '' })

/** A company account and what it is used for: its menu follows. */
export interface Account extends SellerOrganization {
  /** Registered to buy: it consults suppliers for pro forma quotes. */
  buys: boolean
  /** Sells: it has a shop or a seller profile, or has not said it buys. */
  sells: boolean
}

export const usageLabel = (a: Pick<Account, 'buys' | 'sells'>) => (a.buys && a.sells ? tx('Boutique et achats') : a.buys ? tx('Achats') : tx('Boutique'))

/** The first screen of a company account. */
export const homeOf = (a: Pick<Account, 'sells'>) => (a.sells ? '/business' : '/procurement')

// Every menu reads the accounts: one counter makes them all read again after a company is registered.
let version = 0
const listeners = new Set<() => void>()
export function refreshOrganizations() { version += 1; listeners.forEach((l) => l()) }
const subscribe = (l: () => void) => { listeners.add(l); return () => { listeners.delete(l) } }

export function useOrganizations(signedIn: boolean): { orgs: Account[]; loaded: boolean; failed: boolean; reload: () => void } {
  const [orgs, setOrgs] = useState<Account[]>([])
  const [loaded, setLoaded] = useState(false)
  const [failed, setFailed] = useState(false)
  const nonce = useSyncExternalStore(subscribe, () => version)
  useEffect(() => {
    if (!signedIn) { setOrgs([]); setLoaded(true); return }
    let alive = true
    setLoaded(false)
    // Without an answer about buying, accounts keep the selling menu they always had.
    Promise.all([sellerApi.context(), procurementApi.companies().catch(() => [])])
      .then(([list, companies]) => {
        if (!alive) return
        setOrgs(list.map((o) => {
          const buys = companies.some((c) => c.organization_id === o.organization_id && !!c.profile)
          return { ...o, buys, sells: !buys || o.stores.length > 0 || o.seller_profiles.length > 0 }
        }))
        setFailed(false)
      })
      .catch(() => { if (alive) { setOrgs([]); setFailed(true) } })
      .finally(() => { if (alive) setLoaded(true) })
    return () => { alive = false }
  }, [signedIn, nonce])
  return { orgs, loaded, failed, reload: refreshOrganizations }
}
