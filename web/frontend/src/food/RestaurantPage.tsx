import { Link, useParams } from 'react-router'
import { foodApi, type Dish } from '@/api/food'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { ErrorNote, Loading } from '@/ui/kit'
import { stateLabel } from './NearbyPage'

function DishRow({ dish }: { dish: Dish }) {
  return (
    <li className={dish.sold_out ? 'food-dish is-closed' : 'food-dish'}>
      {dish.image_url && <img src={dish.image_url} alt="" loading="lazy" width={72} height={72} />}
      <div>
        <strong>{dish.title}</strong>
        {dish.description && <p>{dish.description}</p>}
        <span className="food-meta">
          <span>{formatMinor(dish.price_minor, dish.currency)}</span>
          {dish.sold_out && <span>{t('Épuisé')}</span>}
          {!!dish.allergens?.length && <span>{t('Allergènes : {list}', { list: dish.allergens.join(', ') })}</span>}
        </span>
        {dish.option_groups.map((g) => (
          <span key={g.id} className="food-tags">{g.name} : {g.options.filter((o) => o.available).map((o) => (o.price_delta_minor ? `${o.name} (+${formatMinor(o.price_delta_minor, dish.currency)})` : o.name)).join(', ')}</span>
        ))}
      </div>
    </li>
  )
}

export function RestaurantPage() {
  const { storeId = '' } = useParams()
  const { data, error, loading, reload } = useAsync(() => foodApi.menu(storeId), [storeId])
  if (loading) return <div className="page"><Loading /></div>
  if (error || !data) return <div className="page">{error && <ErrorNote error={error} onRetry={reload} />}<Link to="/food">{t('Retour aux restaurants')}</Link></div>
  const { restaurant, sections, dishes } = data
  const groups = [...sections.map((s) => ({ ...s, items: dishes.filter((d) => d.section_id === s.id) })), { id: '', name: t('Autres'), items: dishes.filter((d) => !sections.some((s) => s.id === d.section_id)) }]
  return (
    <div className="page food-page">
      <header className="page-head">
        <Link to="/food">{t('Retour aux restaurants')}</Link>
        <h1>{restaurant.name}</h1>
        <p>{[restaurant.address, stateLabel(restaurant), t('prêt en {n} min', { n: restaurant.prep_minutes })].filter(Boolean).join(' · ')}</p>
        <p>{t('La commande en ligne arrive bientôt : pour l’instant, consulte la carte.')}</p>
      </header>
      {groups.filter((g) => g.items.length > 0).map((g) => (
        <section key={g.id || 'other'}>
          <h2>{g.name}</h2>
          <ul className="food-list">{g.items.map((d) => <DishRow key={d.listing_id} dish={d} />)}</ul>
        </section>
      ))}
    </div>
  )
}
