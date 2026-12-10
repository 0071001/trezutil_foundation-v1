import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { foodApi, type Dish } from '@/api/food'
import { foodOrdersApi, type Quote } from '@/api/foodOrders'
import { toApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { t } from '@/lib/i18n'
import { useSession } from '@/lib/session'
import { useAsync } from '@/lib/useAsync'
import { errorText, ErrorNote, Loading } from '@/ui/kit'
import { addLine, forServer, loadCart, missingChoices, saveCart, type StoredLine } from './cart'
import { stateLabel } from './NearbyPage'

function DishRow({ dish, orderable, onAdd }: { dish: Dish; orderable: boolean; onAdd: (picked: Record<string, string[]>, note: string) => void }) {
  const [choosing, setChoosing] = useState(false)
  const [picked, setPicked] = useState<Record<string, string[]>>({})
  const [note, setNote] = useState('')
  const [problem, setProblem] = useState('')
  const needsChoice = dish.option_groups.length > 0
  const toggle = (groupId: string, optionId: string, max: number) => setPicked((p) => {
    const current = p[groupId] ?? []
    if (max === 1) return { ...p, [groupId]: [optionId] }
    return { ...p, [groupId]: current.includes(optionId) ? current.filter((x) => x !== optionId) : current.length < max ? [...current, optionId] : current }
  })
  const add = (e?: FormEvent) => {
    e?.preventDefault()
    const missing = missingChoices(dish, picked)
    if (missing.length) { setProblem(t('Choisis : {list}', { list: missing.join(', ') })); return }
    onAdd(picked, note.trim())
    setChoosing(false); setPicked({}); setNote(''); setProblem('')
  }
  return (
    <li className={dish.sold_out ? 'food-dish is-closed' : 'food-dish'}>
      {dish.image_url && <img src={dish.image_url} alt="" loading="lazy" width={88} height={88} />}
      <div>
        <strong>{dish.title}</strong>
        {dish.description && <p>{dish.description}</p>}
        <span className="food-meta">
          <span>{formatMinor(dish.price_minor, dish.currency)}</span>
          {dish.sold_out && <span>{t('Épuisé')}</span>}
          {!!dish.allergens?.length && <span>{t('Allergènes : {list}', { list: dish.allergens.join(', ') })}</span>}
        </span>
        {orderable && !dish.sold_out && !choosing && (
          <button type="button" className="secondary-btn small-btn" onClick={() => (needsChoice ? setChoosing(true) : add())}>{t('Ajouter')}</button>
        )}
        {choosing && (
          <form className="food-form" onSubmit={add}>
            {dish.option_groups.map((g) => (
              <fieldset key={g.id}>
                <legend>{g.name}{g.min > 0 ? ` · ${t('obligatoire')}` : ''}</legend>
                {g.options.filter((o) => o.available).map((o) => (
                  <label key={o.id} className="food-check">
                    <input type={g.max === 1 ? 'radio' : 'checkbox'} name={g.id} checked={picked[g.id]?.includes(o.id) ?? false} onChange={() => toggle(g.id, o.id, g.max)} />
                    {o.name}{o.price_delta_minor ? ` (+${formatMinor(o.price_delta_minor, dish.currency)})` : ''}
                  </label>
                ))}
              </fieldset>
            ))}
            <label>{t('Une précision pour la cuisine (facultatif)')}<input value={note} onChange={(e) => setNote(e.target.value)} maxLength={140} /></label>
            {problem && <p className="form-error" role="alert">{problem}</p>}
            <button type="submit" className="primary-btn">{t('Mettre au panier')}</button>
          </form>
        )}
      </div>
    </li>
  )
}

function CartPanel({ storeId, lines, setLines, pickupAllowed }: { storeId: string; lines: StoredLine[]; setLines: (l: StoredLine[]) => void; pickupAllowed: boolean }) {
  const { signedIn, user } = useSession()
  const navigate = useNavigate()
  const [mode, setMode] = useState<'delivery' | 'pickup'>('delivery')
  const [zone, setZone] = useState('')
  const [address, setAddress] = useState('')
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [note, setNote] = useState('')
  const [quote, setQuote] = useState<Quote | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  // One key per cart content: pressing twice never makes two orders; a changed cart is a new order.
  const [key, setKey] = useState(() => crypto.randomUUID())
  const signature = JSON.stringify([lines.map((l) => [l.listing_id, l.quantity, l.choices, l.note]), mode, zone])

  useEffect(() => {
    let current = true
    setKey(crypto.randomUUID())
    if (!lines.length) { setQuote(null); return }
    foodOrdersApi.quote({ store_id: storeId, mode, zone_id: zone, lines: forServer(lines) })
      .then((q) => { if (current) { setQuote(q); setError(''); if (mode === 'delivery' && !zone && q.zones.length === 1) setZone(q.zones[0].id) } })
      .catch((err: unknown) => { if (current) { setQuote(null); setError(errorText(toApiError(err))) } })
    return () => { current = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signature, storeId])

  if (!lines.length) return null
  const change = (i: number, by: number) => setLines(lines.map((l, j) => (j === i ? { ...l, quantity: Math.min(20, l.quantity + by) } : l)).filter((l) => l.quantity > 0))
  const order = async (e: FormEvent) => {
    e.preventDefault()
    if (!signedIn) { navigate(`/login?returnTo=${encodeURIComponent(`/food/${storeId}`)}`); return }
    setBusy(true); setError('')
    try {
      const placed = await foodOrdersApi.place({ store_id: storeId, mode, zone_id: zone, lines: forServer(lines), address, receiver_name: name || user?.display_name || '', receiver_phone: phone || user?.phone || '', note }, key)
      setLines([])
      navigate(`/food/orders/${placed.order_id}`)
    } catch (err) { setError(errorText(toApiError(err))) } finally { setBusy(false) }
  }
  return (
    <section className="food-cart" aria-label={t('Mon panier')}>
      <h2>{t('Mon panier')}</h2>
      <ul className="food-list">
        {lines.map((l, i) => (
          <li key={`${l.listing_id}-${i}`} className="food-line">
            <span><strong>{l.quantity} × {l.title}</strong>{l.labels.length > 0 && <small className="food-tags">{l.labels.join(', ')}</small>}{l.note && <small className="food-tags">{l.note}</small>}</span>
            <span className="food-qty">
              <button type="button" className="secondary-btn small-btn" aria-label={t('Enlever un {title}', { title: l.title })} onClick={() => change(i, -1)}>−</button>
              <button type="button" className="secondary-btn small-btn" aria-label={t('Ajouter un {title}', { title: l.title })} onClick={() => change(i, 1)}>+</button>
            </span>
          </li>
        ))}
      </ul>
      <form className="food-form" onSubmit={(e) => void order(e)}>
        <fieldset>
          <legend>{t('Comment la recevoir')}</legend>
          <label className="food-check"><input type="radio" name="mode" checked={mode === 'delivery'} onChange={() => setMode('delivery')} /> {t('Livraison')}</label>
          {pickupAllowed && <label className="food-check"><input type="radio" name="mode" checked={mode === 'pickup'} onChange={() => setMode('pickup')} /> {t('Je viens la chercher')}</label>}
        </fieldset>
        {mode === 'delivery' && (
          <>
            <label>{t('Commune')}
              <select value={zone} onChange={(e) => setZone(e.target.value)} required>
                <option value="">{t('Choisir…')}</option>
                {(quote?.zones ?? []).map((z) => <option key={z.id} value={z.id}>{z.name} — {formatMinor(z.fee_minor, quote!.currency)}</option>)}
              </select>
            </label>
            <label>{t('Adresse et repère')}<input value={address} onChange={(e) => setAddress(e.target.value)} required maxLength={300} placeholder={t('Avenue, numéro, à côté de…')} /></label>
            <label>{t('Nom de la personne qui reçoit')}<input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} /></label>
            <label>{t('Téléphone')}<input type="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder={user?.phone || '+243…'} required={!user?.phone} /></label>
          </>
        )}
        <label>{t('Message pour le restaurant (facultatif)')}<input value={note} onChange={(e) => setNote(e.target.value)} maxLength={300} /></label>
        {quote && (
          <dl className="food-total">
            <div><dt>{t('Plats')}</dt><dd>{formatMinor(quote.subtotal_minor, quote.currency)}</dd></div>
            {mode === 'delivery' && <div><dt>{t('Livraison')}</dt><dd>{zone ? formatMinor(quote.fee_minor, quote.currency) : '—'}</dd></div>}
            <div className="strong"><dt>{t('Total')}</dt><dd>{formatMinor(quote.total_minor, quote.currency)}</dd></div>
          </dl>
        )}
        {error && <p className="form-error" role="alert">{error}</p>}
        <button type="submit" className="primary-btn" disabled={busy || !quote}>{busy ? t('Envoi…') : signedIn ? t('Commander et payer') : t('Se connecter pour commander')}</button>
      </form>
    </section>
  )
}

export function RestaurantPage() {
  const { storeId = '' } = useParams()
  const { data, error, loading, reload } = useAsync(() => foodApi.menu(storeId), [storeId])
  const [lines, setStored] = useState<StoredLine[]>(() => loadCart(storeId))
  const setLines = (next: StoredLine[]) => { setStored(next); saveCart(storeId, next) }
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
        {!restaurant.open && <p role="status">{t('Ce restaurant ne prend pas de commandes en ce moment.')}</p>}
      </header>
      {groups.filter((g) => g.items.length > 0).map((g) => (
        <section key={g.id || 'other'}>
          <h2>{g.name}</h2>
          <ul className="food-list">{g.items.map((d) => <DishRow key={d.listing_id} dish={d} orderable={restaurant.open} onAdd={(picked, note) => setLines(addLine(lines, d, picked, note))} />)}</ul>
        </section>
      ))}
      {restaurant.open && <CartPanel storeId={storeId} lines={lines} setLines={setLines} pickupAllowed={restaurant.pickup_allowed} />}
    </div>
  )
}
