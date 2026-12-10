import type { ProcLine, ProcResponse } from '@/api/procurement'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { quantity } from '@/procurement/common'

/* The opened quotes side by side, on screen and in the minutes. */

export function Comparison({ lines, responses, currency, cheapest, chosen }: { lines: ProcLine[]; responses: ProcResponse[]; currency: string; cheapest: string; chosen: string }) {
  const quoted = responses.filter((r) => r.quote)
  const money = (v: number) => formatMinor(v, currency)
  const row = (label: string, value: (r: ProcResponse) => string, strong = false) => (
    <tr className={strong ? 'proc-total' : ''}><th scope="row">{label}</th>{quoted.map((r) => <td key={r.invitation_id}>{value(r)}</td>)}</tr>
  )
  return (
    <div className="proc-table-wrap" tabIndex={0} role="region" aria-label={t('Comparaison des offres')}>
      <table className="proc-table">
        <thead>
          <tr>
            <th scope="col">{t('Article')}</th>
            {quoted.map((r) => (
              <th scope="col" key={r.invitation_id}>
                {r.quote!.supplier_name}
                {r.invitation_id === chosen && <small>{t('Retenue')}</small>}
                {r.invitation_id === cheapest && <small>{t('Moins chère complète')}</small>}
                {!r.quote!.complete && <small>{t('Incomplète')}</small>}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => (
            <tr key={l.id}>
              <th scope="row">{l.designation}<small>{quantity(l.quantity_x100)} {l.unit}</small></th>
              {quoted.map((r) => {
                const a = r.quote!.lines.find((x) => x.line_id === l.id)
                return <td key={r.invitation_id}>{a?.supplied ? money(a.unit_minor) : t('Non fourni')}{a?.note && <small>{a.note}</small>}</td>
              })}
            </tr>
          ))}
          {row(t('Sous-total'), (r) => money(r.quote!.subtotal_minor))}
          {row(t('TVA'), (r) => `${money(r.quote!.vat_minor)} (${r.quote!.vat_bps / 100} %)`)}
          {row(t('Total'), (r) => money(r.quote!.total_minor), true)}
          {row(t('Livraison'), (r) => t('{n} jours', { n: r.quote!.delivery_days }))}
          {row(t('Validité'), (r) => t('{n} jours', { n: r.quote!.validity_days }))}
          {row(t('Paiement'), (r) => r.quote!.payment_terms || '—')}
        </tbody>
      </table>
    </div>
  )
}
