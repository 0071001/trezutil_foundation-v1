import { useState } from 'react'
import { Link } from 'react-router'
import { foodApi, type Restaurant } from '@/api/food'
import { toApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { Empty, errorText, Loading } from '@/ui/kit'

type Position = { lat: number; lng: number }

/** Why a restaurant is not taking orders right now, in words. */
export function stateLabel(r: Pick<Restaurant, 'open' | 'state' | 'next_opening'>): string {
  if (r.open) return t('Ouvert')
  if (r.state === 'paused') return t('En pause')
  if (r.next_opening) {
    const when = new Date(r.next_opening)
    return t('Fermé · ouvre {when}', { when: when.toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' }) })
  }
  return t('Fermé')
}

const POSITION_ERRORS: Record<number, () => string> = {
  1: () => t('Autorise la localisation pour voir les restaurants près de toi.'),
  2: () => t('Ta position n’est pas disponible. Active le GPS puis réessaie.'),
  3: () => t('La position met trop de temps. Réessaie.'),
}

export function NearbyPage() {
  const [position, setPosition] = useState<Position | null>(null)
  const [restaurants, setRestaurants] = useState<Restaurant[] | null>(null)
  const [radius, setRadius] = useState(5)
  const [openOnly, setOpenOnly] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const search = async (at: Position, km: number, onlyOpen: boolean) => {
    setBusy(true); setError('')
    try {
      const found = await foodApi.nearby(at.lat, at.lng, { radiusKm: km, openOnly: onlyOpen })
      setRestaurants(found.restaurants)
    } catch (err) { setError(errorText(toApiError(err))) } finally { setBusy(false) }
  }

  const locate = () => {
    if (!navigator.geolocation) { setError(POSITION_ERRORS[2]()); return }
    setBusy(true); setError('')
    navigator.geolocation.getCurrentPosition(
      (found) => {
        const at = { lat: found.coords.latitude, lng: found.coords.longitude }
        setPosition(at)
        void search(at, radius, openOnly)
      },
      (failure) => { setBusy(false); setError((POSITION_ERRORS[failure.code] ?? POSITION_ERRORS[2])()) },
      { enableHighAccuracy: false, timeout: 15_000, maximumAge: 60_000 },
    )
  }

  const change = (km: number, onlyOpen: boolean) => {
    setRadius(km); setOpenOnly(onlyOpen)
    if (position) void search(position, km, onlyOpen)
  }

  return (
    <div className="page food-page">
      <header className="page-head">
        <h1>{t('Restaurants près de moi')}</h1>
        <p>{t('Ta position sert seulement à cette recherche : elle n’est pas enregistrée.')}</p>
      </header>
      <div className="food-filters">
        <button type="button" className="primary-btn" onClick={locate} disabled={busy}>{busy ? t('Recherche…') : position ? t('Actualiser') : t('Trouver près de moi')}</button>
        <label>{t('Rayon')}
          <select value={radius} onChange={(e) => change(Number(e.target.value), openOnly)}>
            {[2, 5, 10, 20].map((km) => <option key={km} value={km}>{km} km</option>)}
          </select>
        </label>
        <label className="food-check"><input type="checkbox" checked={openOnly} onChange={(e) => change(radius, e.target.checked)} /> {t('Ouverts maintenant')}</label>
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
      {busy && !restaurants && <Loading />}
      {restaurants && restaurants.length === 0 && <Empty icon="search" title={t('Aucun restaurant dans ce rayon')}>{t('Essaie un rayon plus grand.')}</Empty>}
      {restaurants && restaurants.length > 0 && (
        <ul className="food-list">
          {restaurants.map((r) => (
            <li key={r.store_id} className={r.open ? 'food-card' : 'food-card is-closed'}>
              <Link to={`/food/${r.store_id}`}>
                <strong>{r.name}</strong>
                <span className="food-meta">
                  {r.distance_km !== undefined && <span>{t('à environ {km} km', { km: r.distance_km.toLocaleString() })}</span>}
                  <span>{stateLabel(r)}</span>
                  <span>{t('prêt en {n} min', { n: r.prep_minutes })}</span>
                  {r.rating_count > 0 && <span>{r.rating.toLocaleString()} ★ ({r.rating_count})</span>}
                </span>
                {r.cuisines.length > 0 && <span className="food-tags">{r.cuisines.join(' · ')}</span>}
                {r.min_order_minor > 0 && <span className="food-tags">{t('Commande minimum {amount}', { amount: formatMinor(r.min_order_minor, r.currency) })}</span>}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
