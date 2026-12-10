import type { ReactNode } from 'react'
import type { ProcStatus } from '@/api/procurement'
import { t, tx } from '@/lib/i18n'
import { Icon, type IconName } from '@/ui/Icon'

/* The cards of the procurement screens: who, how far along, and what is left to do. */

export function Avatar({ name, strong = false }: { name: string; strong?: boolean }) {
  const initials = name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => w[0]!.toUpperCase()).join('') || '?'
  return <span className={`pc-avatar${strong ? ' strong' : ''}`} aria-hidden="true">{initials}</span>
}

export function Chip({ icon, children, tone }: { icon?: IconName; children: ReactNode; tone?: 'green' | 'amber' }) {
  return <span className={`pc-chip${tone ? ` ${tone}` : ''}`}>{icon && <Icon name={icon} size={14} />}{children}</span>
}

/** How much of the answer time is left, in words. */
export function timeLeft(deadline: string, now = Date.now()): { label: string; urgent: boolean } {
  const left = new Date(deadline).getTime() - now
  if (!(left > 0)) return { label: t('Date limite passée'), urgent: false }
  const hours = Math.floor(left / 3_600_000)
  if (hours >= 48) return { label: t('Reste {n} jours', { n: Math.floor(hours / 24) }), urgent: false }
  return { label: hours >= 1 ? t('Reste {n} h', { n: hours }) : t('Moins d’une heure'), urgent: true }
}

/** Quotes received against the quotes wanted. */
export function Meter({ received, wanted, total }: { received: number; wanted: number; total: number }) {
  const goal = Math.max(wanted, 1)
  const label = t('{received} offre(s) reçue(s) sur {total} consulté(s)', { received, total })
  return (
    <div className="pc-meter">
      <div className={`pc-bar${received >= wanted ? ' done' : ''}`} role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={goal} aria-valuenow={Math.min(received, goal)}>
        <span style={{ width: `${Math.min(100, (received / goal) * 100)}%` }} />
      </div>
      <small>{label}</small>
    </div>
  )
}

const STEPS = [tx('Consultation'), tx('Ouverture'), tx('Choix'), tx('Approbation')]
const AT: Record<ProcStatus, number> = { consulting: 0, opened: 2, awaiting_approval: 3, awarded: 4, cancelled: -1 }

export function Steps({ status, approval }: { status: ProcStatus; approval: boolean }) {
  const at = AT[status]
  if (at < 0) return null
  const steps = approval ? STEPS : STEPS.slice(0, 3)
  return (
    <ol className="pc-steps" aria-label={t('Avancement')}>
      {steps.map((s, i) => (
        <li key={s} className={i < at ? 'done' : i === at ? 'now' : ''} aria-current={i === at ? 'step' : undefined}>
          <i aria-hidden="true">{i < at ? <Icon name="check" size={13} /> : i + 1}</i><span>{t(s)}</span>
        </li>
      ))}
    </ol>
  )
}

export function Facts({ items }: { items: ({ icon: IconName; label: string; value: ReactNode } | false | '' | 0)[] }) {
  return (
    <dl className="pc-facts">
      {items.map((f) => f && (
        <div key={f.label}><span aria-hidden="true"><Icon name={f.icon} size={16} /></span><dt>{f.label}</dt><dd>{f.value}</dd></div>
      ))}
    </dl>
  )
}

export function Card({ title, action, children, tone }: { title?: string; action?: ReactNode; children: ReactNode; tone?: 'win' }) {
  return (
    <section className={`pc-card${tone ? ` ${tone}` : ''}`}>
      {(title || action) && <div className="pc-card-head">{title && <h2>{title}</h2>}{action}</div>}
      {children}
    </section>
  )
}
