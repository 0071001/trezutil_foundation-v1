import { useEffect, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router'
import type { ApiError } from '@/api/client'
import type { ProcStatus } from '@/api/procurement'
import { locale, t, tx } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { Badge, Empty, errorText, Loading, type Tone } from '@/ui/kit'
import { Icon } from '@/ui/Icon'
import '@/styles/business.css'
import '@/styles/procurement.css'

/* What the buying and the supplying sides of a pro forma consultation share. */

const STATUS: Record<ProcStatus, [string, Tone]> = {
  consulting: [tx('Offres attendues'), 'blue'],
  opened: [tx('Offres ouvertes'), 'amber'],
  awaiting_approval: [tx('À approuver'), 'amber'],
  awarded: [tx('Attribuée'), 'green'],
  cancelled: [tx('Annulée'), 'red'],
}

export function StatusBadge({ status }: { status: ProcStatus }) {
  const [label, tone] = STATUS[status] ?? [status, 'neutral' as Tone]
  return <Badge tone={tone}>{t(label)}</Badge>
}

export const dateTime = (iso: string) => {
  const d = new Date(iso)
  return !iso || Number.isNaN(d.getTime()) ? '—' : d.toLocaleString(locale(), { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })
}

/** A date typed as YYYY-MM-DD, said in the person's language without moving it to another day. */
export const dateOnly = (value: string) => {
  const d = new Date(`${value}T12:00:00`)
  return !value || Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString(locale(), { day: 'numeric', month: 'long', year: 'numeric' })
}

/** "12,5" or "1 200.50" in hundredths; NaN when it is not a number with at most two decimals. */
export function hundredths(text: string): number {
  const clean = text.replace(/\s/g, '').replace(',', '.')
  if (!/^\d+(\.\d{0,2})?$/.test(clean)) return NaN
  return Math.round(Number(clean) * 100)
}

export const quantity = (x100: number) => (x100 / 100).toLocaleString(locale(), { maximumFractionDigits: 2 })

const REFUSALS: Record<string, string> = {
  legal_name: tx('Indique la raison sociale de l’entreprise.'),
  min_quotes: tx('Le nombre minimum d’offres va de 1 à 10.'),
  min_response_hours: tx('Le délai de réponse va de 1 à 720 heures.'),
  organization: tx('Ce compte appartient déjà à plusieurs entreprises.'),
  suppliers: tx('Vérifie les fournisseurs : un nom et un numéro complet chacun, sans doublon, aucun membre de ton entreprise, et au moins le minimum de tes règles.'),
  title: tx('Donne un objet à la demande.'),
  currency: tx('Choisis USD ou CDF.'),
  budget: tx('Le budget doit être un montant positif.'),
  deadline: tx('Vérifie la date limite : elle respecte le délai de tes règles et reste sous 90 jours. Les offres restent scellées jusque-là.'),
  lines: tx('Vérifie les lignes : désignation, quantité et prix.'),
  delivery_date: tx('La date de livraison n’est pas valide.'),
  quotes: tx('Aucune offre reçue : prolonge le délai ou annule la demande.'),
  derogation: tx('Le minimum d’offres n’est pas atteint : prolonge le délai, ou écris pourquoi tu ouvres quand même.'),
  no_conflict: tx('Coche la déclaration d’absence d’intérêt.'),
  quote: tx('Choisis une des offres reçues.'),
  justification: tx('Écris pourquoi : ce n’est pas l’offre complète la moins chère, ou le minimum n’a pas été atteint.'),
  approval: tx('Une autre personne doit approuver ton choix.'),
  reason: tx('Indique le motif.'),
  supplier_name: tx('Indique le nom de ton entreprise.'),
  vat: tx('La TVA va de 0 à 50 %.'),
  delivery_days: tx('Le délai de livraison va de 0 à 730 jours.'),
  validity_days: tx('La validité de l’offre va de 1 à 365 jours.'),
}

/** What a refused change says, in the person's language. */
export function refusal(error: ApiError): string {
  const field = error.code?.startsWith('INVALID_') ? error.code.slice('INVALID_'.length) : ''
  if (REFUSALS[field]) return t(REFUSALS[field])
  if (error.code === 'WRONG_STATE') return t('Ce n’est plus possible à ce stade. Recharge la page.')
  return errorText(error)
}

export function Refusal({ error }: { error: ApiError | null }) {
  if (!error) return null
  return <div className="state-error" role="alert"><Icon name="x" size={16} /><span>{refusal(error)}</span></div>
}

/** A page of the procurement screens, for a signed-in person. */
export function ProcPage({ title, eyebrow, lede, actions, children }: { title: string; eyebrow?: string; lede?: string; actions?: ReactNode; children: ReactNode }) {
  const { signedIn, user } = useSession()
  const { pathname } = useLocation()
  useEffect(() => { document.title = `${title} — Trezutil` }, [title])
  return (
    <div className="settings-page biz-page">
      <div className="settings-header page-head">
        <div><p className="eyebrow">{eyebrow ?? t('ACHATS D’ENTREPRISE')}</p><h1>{title}</h1>{lede && <p>{lede}</p>}</div>
        {signedIn && actions}
      </div>
      <div className="page-body pc-wrap">
        {user === null ? (
          <Empty icon="lock" title={t('Connecte-toi pour continuer')} action={<Link className="primary-btn" to={`/login?returnTo=${encodeURIComponent(pathname)}`}>{t('Se connecter')}</Link>}>
            {t('Connecte-toi avec ton numéro de téléphone.')}
          </Empty>
        ) : !user ? <Loading /> : children}
      </div>
    </div>
  )
}
