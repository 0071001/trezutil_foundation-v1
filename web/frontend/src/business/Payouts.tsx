import { payoutsApi } from '@/api/payouts'
import { formatMinor } from '@/lib/format'
import { locale, t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Empty } from '@/ui/kit'
import { Loaded, Row, Section, Stats, type Business } from '@/business/ui'

/** What Trezutil owes the business, and what it has already sent: the figures the seller is paid on. */
export function MyPayouts({ org }: Business) {
  const state = useAsync(() => payoutsApi.mine(org.organization_id), [org.organization_id])
  return (
    <Section title={t('Mes reversements Trezutil')}>
      <Loaded state={state}>
        {(data) => (
          <>
            {data.balances.length === 0 ? <Empty icon="wallet" title={t('Aucune vente payée en ligne pour le moment')} /> : data.balances.map((b) => (
              <Stats key={b.currency} items={[
                { label: t('À recevoir ({currency})', { currency: b.currency }), value: formatMinor(b.owed_minor, b.currency), note: t('commandes remises au client') },
                { label: t('En attente de remise'), value: formatMinor(b.pending_minor, b.currency) },
                { label: t('Déjà reçu'), value: formatMinor(b.paid_minor, b.currency) },
              ]} />
            ))}
            <p>{data.commission_bps > 0 ? t('Commission Trezutil actuelle : {percent} % sur les articles.', { percent: (data.commission_bps / 100).toLocaleString(locale()) }) : t('Aucune commission Trezutil pour le moment.')}</p>
            {data.payouts.slice(0, 20).map((p) => (
              <Row key={p.id} icon="wallet" title={formatMinor(p.amount_minor, p.currency)}
                detail={[new Date(p.created_at).toLocaleDateString(locale()), p.reference || p.note].filter(Boolean).join(' · ')} />
            ))}
          </>
        )}
      </Loaded>
    </Section>
  )
}
