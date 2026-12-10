import { useState } from 'react'
import { foodApi, type OwnedRestaurant } from '@/api/food'
import { toApiError, type ApiError } from '@/api/client'
import { t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Empty, Failed, Loading, PageHead, Panel } from '@/admin/ui'

/* Validation of restaurants: nothing is public until a person of the team has approved it. */
export function RestaurantsAdmin() {
  const list = useAsync(() => foodApi.pending(), [])
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState('')
  const decide = async (r: OwnedRestaurant, decision: 'approve' | 'refuse') => {
    const note = decision === 'refuse' ? window.prompt(t('Que doit corriger le restaurant ?'))?.trim() : ''
    if (decision === 'refuse' && !note) return
    setBusy(r.store_id)
    setError(null)
    try { await foodApi.decide(r.store_id, decision, note); list.reload() } catch (err) { setError(toApiError(err)) } finally { setBusy('') }
  }
  const rows = list.data?.restaurants ?? []
  return (
    <>
      <PageHead eyebrow={t('Commerce')} title={t('Restaurants')} description={t('Valide les restaurants avant qu’ils soient visibles par les clients.')} />
      {list.loading ? <Loading /> : list.error ? <Failed error={list.error} onRetry={list.reload} /> : (
        <Panel title={t('En attente de validation')} wide>
          {error && <Failed error={error} />}
          {!rows.length ? <Empty icon="users" title={t('Aucun restaurant en attente')} /> : (
            <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Restaurant')}</th><th>{t('Adresse')}</th><th>{t('Cuisines')}</th><th>{t('Position')}</th><th /></tr></thead><tbody>
              {rows.map((r) => (
                <tr key={r.store_id}>
                  <td>{r.name}</td>
                  <td>{r.address || '—'}</td>
                  <td>{r.cuisines.join(', ') || '—'}</td>
                  <td>{r.latitude !== undefined ? <a href={`https://www.openstreetmap.org/?mlat=${r.latitude}&mlon=${r.longitude}#map=17/${r.latitude}/${r.longitude}`} target="_blank" rel="noopener noreferrer">{t('Voir sur la carte')}</a> : '—'}</td>
                  <td>
                    <button type="button" className="cc-btn" disabled={busy === r.store_id} onClick={() => void decide(r, 'approve')}>{t('Approuver')}</button>{' '}
                    <button type="button" className="cc-btn" disabled={busy === r.store_id} onClick={() => void decide(r, 'refuse')}>{t('Refuser')}</button>
                  </td>
                </tr>
              ))}
            </tbody></table></div>
          )}
        </Panel>
      )}
    </>
  )
}
