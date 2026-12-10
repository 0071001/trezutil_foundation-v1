import type { IconName } from '@/ui/Icon'
import { t, tx } from '@/lib/i18n'

/*
 * The menu of a company account, shown instead of the personal one while the person acts as it. What it offers follows
 * what the company does: sell, buy, or both. One list for the sidebar of a computer, the drawer of a phone and the
 * page titles.
 */

export interface BusinessEntry { to: string; label: string; icon: IconName }
export interface BusinessGroup { group: string; items: BusinessEntry[] }

const SELLING: BusinessGroup[] = [
  { group: tx('Pilotage'), items: [
    { to: '/business', label: tx('Tableau de bord'), icon: 'target' },
    { to: '/business/analytics', label: tx('Statistiques'), icon: 'trending' },
  ] },
  { group: tx('Ventes'), items: [
    { to: '/business/orders', label: tx('Commandes clients'), icon: 'orders' },
    { to: '/supplier/requests', label: tx('Demandes de prix'), icon: 'handshake' },
    { to: '/proforma', label: tx('Pro forma demandées'), icon: 'layers' },
    { to: '/business/bookings', label: tx('Réservations reçues'), icon: 'calendar' },
    { to: '/business/deliveries', label: tx('Livraisons'), icon: 'truck' },
  ] },
  { group: tx('Catalogue'), items: [
    { to: '/business/restaurant', label: tx('Restaurant et menu'), icon: 'cart' },
    { to: '/business/offers', label: tx('Offres et prix'), icon: 'layers' },
    { to: '/business/stock', label: tx('Stock'), icon: 'archive' },
  ] },
  { group: tx('Clients et argent'), items: [
    { to: '/business/customers', label: tx('Clients'), icon: 'user' },
    { to: '/business/finance', label: tx('Finances'), icon: 'wallet' },
  ] },
]

const REQUESTS: BusinessEntry = { to: '/procurement', label: tx('Demandes de pro forma'), icon: 'orders' }
const NEW_REQUEST: BusinessEntry = { to: '/procurement/new', label: tx('Nouvelle demande'), icon: 'plus' }
const RULES: BusinessEntry = { to: '/procurement/company', label: tx('Fiche et règles d’achat'), icon: 'shield' }
const TEAM: BusinessEntry = { to: '/business/team', label: tx('Équipe'), icon: 'building' }
const SHOP: BusinessEntry = { to: '/business/settings', label: tx('Fiche et boutique'), icon: 'settings' }
const USAGE: BusinessEntry = { to: '/business/usage', label: tx('Crédits et connexions'), icon: 'refresh' }

/** Roles that may launch a consultation; the server checks it again. */
export const BUYER_ROLES = new Set(['owner', 'admin', 'manager', 'operations'])

export function businessMenu(account: { buys: boolean; sells: boolean; role: string }): BusinessGroup[] {
  const buying: BusinessGroup[] = account.buys ? [{ group: tx('Achats'), items: BUYER_ROLES.has(account.role) ? [REQUESTS, NEW_REQUEST] : [REQUESTS] }] : []
  const own = [TEAM, ...(account.sells ? [SHOP] : []), ...(account.buys ? [RULES] : []), USAGE]
  return [...(account.sells ? SELLING : []), ...buying, { group: tx('Mon entreprise'), items: own }]
}

/** Every entry any company account can have: the page titles. */
export const BUSINESS_ENTRIES = businessMenu({ buys: true, sells: true, role: 'owner' }).flatMap((g) => g.items)

const ROLE_LABELS: Record<string, string> = {
  owner: tx('Propriétaire'), admin: tx('Administrateur'), manager: tx('Responsable'), staff: tx('Employé'), accountant: tx('Comptable'), sales: tx('Ventes'), operations: tx('Opérations'),
}
/** A member's role in a business, in the person's language. */
export const roleLabel = (role: string) => (ROLE_LABELS[role] ? t(ROLE_LABELS[role]) : role || t('membre'))

/** Whether an entry is the page being shown: the dashboard only on its own address, the others with what is under them. */
export function isBusinessEntry(to: string, pathname: string): boolean {
  if (to === '/business') return pathname === to
  // A consultation belongs to the list of requests; the pages with their own entry do not.
  if (to === '/procurement' && BUYING_PAGES.includes(pathname)) return false
  return pathname === to || pathname.startsWith(`${to}/`)
}
const BUYING_PAGES = ['/procurement/new', '/procurement/company', '/procurement/register']
