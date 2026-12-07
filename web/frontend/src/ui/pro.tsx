import { useEffect, type ReactNode } from 'react'
import { Icon, type IconName } from '@/ui/Icon'
import { initials } from '@/ui/kit'

/*
 * The building blocks of the commercial pages (suppliers, purchases, operations, overview, negotiations): a page
 * header with its actions, a strip of key figures, a toolbar (search and filters), a data table that becomes a list of
 * cards on a phone, avatars, status pills and a trust meter. They show what the backend knows and nothing else.
 */

export function ProPage({ eyebrow, title, lede, actions, children }: { eyebrow?: string; title: string; lede?: string; actions?: ReactNode; children: ReactNode }) {
  useEffect(() => { document.title = `${title} — Trezutil` }, [title])
  return (
    <div className="settings-page pro-page">
      <header className="settings-header pro-head">
        <div className="pro-head-copy">
          {eyebrow && <p className="eyebrow">{eyebrow}</p>}
          <h1>{title}</h1>
          {lede && <p>{lede}</p>}
        </div>
        {actions && <div className="pro-actions">{actions}</div>}
      </header>
      <div className="page-body pro-body">{children}</div>
    </div>
  )
}

export interface Stat { icon: IconName; label: string; value: ReactNode; hint?: string; tone?: 'amber' | 'green' | 'blue' }

/** Key figures, each with what it counts. */
export function StatStrip({ stats }: { stats: Stat[] }) {
  return (
    <div className="pro-stats" role="list">
      {stats.map((s) => (
        <div key={s.label} className={`pro-stat${s.tone ? ` ${s.tone}` : ''}`} role="listitem">
          <span className="pro-stat-icon"><Icon name={s.icon} size={17} /></span>
          <span className="pro-stat-copy"><small>{s.label}</small><b>{s.value}</b>{s.hint && <em>{s.hint}</em>}</span>
        </div>
      ))}
    </div>
  )
}

export function Toolbar({ search, onSearch, placeholder, filters, active, onFilter, count, extra }: {
  search?: string; onSearch?: (v: string) => void; placeholder?: string
  filters?: { id: string; label: string; count?: number }[]; active?: string; onFilter?: (id: string) => void
  count?: string; extra?: ReactNode
}) {
  return (
    <div className="pro-toolbar">
      {onSearch && (
        <label className="pro-search">
          <Icon name="search" size={16} />
          <span className="sr-only">{placeholder}</span>
          <input type="search" value={search ?? ''} placeholder={placeholder} onChange={(e) => onSearch(e.target.value)} />
        </label>
      )}
      {filters && (
        <div className="pro-segment" role="group">
          {filters.map((f) => (
            <button type="button" key={f.id} aria-pressed={active === f.id} className={active === f.id ? 'active' : ''} onClick={() => onFilter?.(f.id)}>
              {f.label}{f.count !== undefined && <i>{f.count}</i>}
            </button>
          ))}
        </div>
      )}
      <span className="pro-toolbar-end">{extra}{count && <small className="pro-count">{count}</small>}</span>
    </div>
  )
}

export interface Column { key: string; label: string; align?: 'end' | 'center'; className?: string }

/** A table whose rows are links or plain: header on a computer, labelled cards on a phone. */
export function DataTable({ columns, children, template, caption }: { columns: Column[]; children: ReactNode; template: string; caption: string }) {
  return (
    <div className="pro-table" role="table" aria-label={caption} style={{ ['--cols' as string]: template }}>
      <div className="pro-thead" role="row">
        {columns.map((c) => <span key={c.key} role="columnheader" className={`${c.align ?? ''} ${c.className ?? ''}`}>{c.label}</span>)}
      </div>
      <div className="pro-tbody" role="rowgroup">{children}</div>
    </div>
  )
}

export function Cell({ label, align, className, children }: { label: string; align?: 'end' | 'center'; className?: string; children: ReactNode }) {
  return <span role="cell" data-label={label} className={`pro-cell ${align ?? ''} ${className ?? ''}`}>{children}</span>
}

const HUES = [158, 212, 28, 262, 190, 340, 96, 240]
function hue(name: string): number {
  let h = 0
  for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0
  return HUES[h % HUES.length]!
}

/** Initials on a colour taken from the name, so the same name always looks the same. */
export function Avatar({ name, size = 36, icon }: { name: string; size?: number; icon?: IconName }) {
  const h = hue(name)
  return (
    <span className="pro-avatar" style={{ width: size, height: size, fontSize: size * 0.36, ['--h' as string]: h }} aria-hidden="true">
      {icon ? <Icon name={icon} size={size * 0.5} /> : initials(name)}
    </span>
  )
}

export type Tone = 'green' | 'amber' | 'neutral' | 'blue' | 'red'

export function Pill({ tone = 'neutral', children, icon }: { tone?: Tone; children: ReactNode; icon?: IconName }) {
  return <span className={`pro-pill ${tone}`}>{icon ? <Icon name={icon} size={12} /> : <i />}{children}</span>
}

/** Four steps: how far a supplier is established (0 registered → 3 established). */
export function TrustMeter({ level, label }: { level: number; label: string }) {
  return (
    <span className="pro-trust" title={label}>
      <span className="pro-trust-bars" aria-hidden="true">{[0, 1, 2, 3].map((i) => <i key={i} className={i < level ? 'on' : ''} />)}</span>
      <span className="pro-trust-label">{label}</span>
    </span>
  )
}

/** A titled block (a card) that holds a list or a figure. */
export function Panel({ title, action, children, className }: { title?: string; action?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`pro-panel ${className ?? ''}`}>
      {(title || action) && <header className="pro-panel-head">{title && <h2>{title}</h2>}{action}</header>}
      {children}
    </section>
  )
}
