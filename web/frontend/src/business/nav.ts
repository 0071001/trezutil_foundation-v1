import type { IconName } from '@/ui/Icon'
import { t, tx } from '@/lib/i18n'

/*
 * The menu of the business space, shown instead of the personal one while the person acts as one of their businesses.
 * One list for the sidebar of a computer, the drawer of a phone and the page titles.
 */

export interface BusinessEntry { to: string; label: string; icon: IconName }

export const BUSINESS_MENU: { group: string; items: BusinessEntry[] }[] = [
  { group: tx('Pilotage'), items: [
    { to: '/business', label: tx('Tableau de bord'), icon: 'target' },
    { to: '/business/analytics', label: tx('Statistiques'), icon: 'trending' },
  ] },
  { group: tx('Ventes'), items: [
    { to: '/business/orders', label: tx('Commandes clients'), icon: 'orders' },
    { to: '/supplier/requests', label: tx('Demandes de prix'), icon: 'handshake' },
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
  { group: tx('Achats'), items: [
    { to: '/procurement', label: tx('Demandes de pro forma'), icon: 'orders' },
  ] },
  { group: tx('Ventes aux entreprises'), items: [
    { to: '/proforma', label: tx('Pro forma demandées'), icon: 'layers' },
  ] },
  { group: tx('Mon entreprise'), items: [
    { to: '/business/team', label: tx('Équipe'), icon: 'building' },
    { to: '/business/settings', label: tx('Fiche et boutique'), icon: 'settings' },
    { to: '/business/usage', label: tx('Crédits et connexions'), icon: 'refresh' },
  ] },
]

export const BUSINESS_ENTRIES = BUSINESS_MENU.flatMap((g) => g.items)

const ROLE_LABELS: Record<string, string> = {
  owner: tx('Propriétaire'), admin: tx('Administrateur'), manager: tx('Responsable'), staff: tx('Employé'), accountant: tx('Comptable'), sales: tx('Ventes'), operations: tx('Opérations'),
}
/** A member's role in a business, in the person's language. */
export const roleLabel = (role: string) => (ROLE_LABELS[role] ? t(ROLE_LABELS[role]) : role || t('membre'))

/** Whether an entry is the page being shown: the dashboard only on its own address, the others with what is under them. */
export function isBusinessEntry(to: string, pathname: string): boolean {
  return to === '/business' ? pathname === '/business' : pathname === to || pathname.startsWith(`${to}/`)
}
