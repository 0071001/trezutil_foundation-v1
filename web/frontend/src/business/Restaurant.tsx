import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { foodApi, type Dish, type Management } from '@/api/food'
import { toApiError, type ApiError } from '@/api/client'
import { searchApi } from '@/api/search'
import { sellerApi } from '@/api/seller'
import { uploadPhoto } from '@/supplier/photoUpload'
import { emptyDay, emptyGroup, toDays, toDrafts, toGroups, toWindows, type DayServices, type GroupDraft } from '@/food/menuModel'
import { formatMinor } from '@/lib/format'
import { t, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty, ErrorNote, Loading } from '@/ui/kit'
import { BusinessPage, Section, Tabs, useAction, type Business } from '@/business/ui'
import { RestaurantOrders } from '@/business/RestaurantOrders'

/*
 * The restaurant console: the restaurant's card, its opening hours, its menu with photos and options, the sold-out and
 * pause switches, and the request for validation. The server checks every right; these screens only offer.
 */

const DAY_NAMES = [tx('Dimanche'), tx('Lundi'), tx('Mardi'), tx('Mercredi'), tx('Jeudi'), tx('Vendredi'), tx('Samedi')]
const STATUS: Record<string, [string, 'green' | 'amber' | 'blue' | 'red']> = {
  draft: [tx('Brouillon'), 'amber'], pending_review: [tx('En cours de validation'), 'blue'], approved: [tx('En ligne'), 'green'], suspended: [tx('Suspendu'), 'red'],
}

function Profile({ business, storeId, data, saved }: { business: Business; storeId: string; data: Management | null; saved: () => void }) {
  const r = data?.restaurant
  const [cuisines, setCuisines] = useState((r?.cuisines ?? []).join(', '))
  const [prep, setPrep] = useState(String(r?.prep_minutes ?? 25))
  const [minimum, setMinimum] = useState(r ? String(r.min_order_minor / 100) : '0')
  const [currency, setCurrency] = useState(r?.currency ?? 'USD')
  const [pickup, setPickup] = useState(r?.pickup_allowed ?? true)
  const [lat, setLat] = useState(r?.latitude !== undefined ? String(r.latitude) : '')
  const [lng, setLng] = useState(r?.longitude !== undefined ? String(r.longitude) : '')
  const [located, setLocated] = useState('')
  const action = useAction()

  const here = () => {
    setLocated(t('Recherche de ta position…'))
    navigator.geolocation?.getCurrentPosition(
      (p) => { setLat(p.coords.latitude.toFixed(5)); setLng(p.coords.longitude.toFixed(5)); setLocated(t('Position ajoutée. Enregistre la fiche pour la garder.')) },
      () => setLocated(t('Position non disponible : autorise la localisation, ou saisis les coordonnées.')),
      { enableHighAccuracy: true, timeout: 15_000 },
    )
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const position = lat.trim() && lng.trim() ? { latitude: Number(lat), longitude: Number(lng) } : { latitude: null, longitude: null }
    void action.run('profile', () => foodApi.saveProfile(storeId, {
      organization_id: business.org.organization_id, cuisines: cuisines.split(',').map((c) => c.trim()).filter(Boolean),
      prep_minutes: Number(prep), min_order_minor: Math.round(Number(minimum || '0') * 100), currency, pickup_allowed: pickup,
      accepting: r?.accepting ?? true, ...position,
    }), saved)
  }
  return (
    <form className="food-form" onSubmit={submit}>
      <label>{t('Types de cuisine (séparés par des virgules)')}<input value={cuisines} onChange={(e) => setCuisines(e.target.value)} placeholder="congolaise, grillades" /></label>
      <label>{t('Temps de préparation habituel (minutes)')}<input type="number" min={1} max={240} value={prep} onChange={(e) => setPrep(e.target.value)} required /></label>
      <label>{t('Commande minimum')}<input type="number" min={0} step="0.01" value={minimum} onChange={(e) => setMinimum(e.target.value)} /></label>
      <label>{t('Devise des prix')}<select value={currency} onChange={(e) => setCurrency(e.target.value)}><option>USD</option><option>CDF</option></select></label>
      <label className="food-check"><input type="checkbox" checked={pickup} onChange={(e) => setPickup(e.target.checked)} /> {t('Le client peut venir retirer sa commande')}</label>
      <fieldset>
        <legend>{t('Où se trouve le restaurant (pour « près de moi »)')}</legend>
        <button type="button" className="secondary-btn" onClick={here}>{t('Utiliser ma position actuelle')}</button>
        {located && <p role="status">{located}</p>}
        <label>{t('Latitude')}<input inputMode="decimal" value={lat} onChange={(e) => setLat(e.target.value)} /></label>
        <label>{t('Longitude')}<input inputMode="decimal" value={lng} onChange={(e) => setLng(e.target.value)} /></label>
      </fieldset>
      {action.error && <ErrorNote error={action.error} />}
      <button type="submit" className="primary-btn" disabled={!!action.busy}>{action.busy ? t('Enregistrement…') : t('Enregistrer la fiche')}</button>
    </form>
  )
}

function Hours({ storeId, data, saved }: { storeId: string; data: Management; saved: () => void }) {
  const [days, setDays] = useState<DayServices[]>(() => (data.hours.length ? toDays(data.hours) : Array.from({ length: 7 }, emptyDay)))
  const [closures, setClosures] = useState((data.closures ?? []).join(', '))
  const [problem, setProblem] = useState('')
  const action = useAction()
  const set = (i: number, patch: Partial<DayServices>) => setDays((list) => list.map((d, j) => (j === i ? { ...d, ...patch } : d)))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const windows = toWindows(days)
    if (!windows) { setProblem(t('Un service est incomplet : indique l’ouverture et la fermeture.')); return }
    setProblem('')
    void action.run('hours', async () => {
      await foodApi.setHours(storeId, windows)
      await foodApi.setClosures(storeId, closures.split(',').map((d) => d.trim()).filter(Boolean))
    }, saved)
  }
  return (
    <form className="food-form" onSubmit={submit}>
      <p>{t('Deux services possibles par jour. Une fermeture plus tôt que l’ouverture passe minuit (18:00 → 02:00).')}</p>
      {days.map((d, i) => (
        <fieldset key={DAY_NAMES[i]} className="food-day">
          <legend>{t(DAY_NAMES[i])}</legend>
          <input type="time" aria-label={`${t(DAY_NAMES[i])} ${t('ouverture')}`} value={d.open1} onChange={(e) => set(i, { open1: e.target.value })} />
          <input type="time" aria-label={`${t(DAY_NAMES[i])} ${t('fermeture')}`} value={d.close1} onChange={(e) => set(i, { close1: e.target.value })} />
          <input type="time" aria-label={`${t(DAY_NAMES[i])} ${t('seconde ouverture')}`} value={d.open2} onChange={(e) => set(i, { open2: e.target.value })} />
          <input type="time" aria-label={`${t(DAY_NAMES[i])} ${t('seconde fermeture')}`} value={d.close2} onChange={(e) => set(i, { close2: e.target.value })} />
        </fieldset>
      ))}
      <button type="button" className="secondary-btn" onClick={() => setDays((list) => list.map(() => ({ ...list[1] })))}>{t('Copier le lundi sur toute la semaine')}</button>
      <label>{t('Jours de fermeture exceptionnelle (AAAA-MM-JJ, séparés par des virgules)')}<input value={closures} onChange={(e) => setClosures(e.target.value)} placeholder="2026-12-25" /></label>
      {problem && <p className="form-error" role="alert">{problem}</p>}
      {action.error && <ErrorNote error={action.error} />}
      <button type="submit" className="primary-btn" disabled={!!action.busy}>{action.busy ? t('Enregistrement…') : t('Enregistrer les horaires')}</button>
    </form>
  )
}

function GroupsEditor({ groups, setGroups }: { groups: GroupDraft[]; setGroups: (g: GroupDraft[]) => void }) {
  const set = (i: number, patch: Partial<GroupDraft>) => setGroups(groups.map((g, j) => (j === i ? { ...g, ...patch } : g)))
  return (
    <fieldset>
      <legend>{t('Choix proposés au client (taille, accompagnement, suppléments)')}</legend>
      {groups.map((g, i) => (
        <div className="food-group" key={i}>
          <label>{t('Nom du choix')}<input value={g.name} onChange={(e) => set(i, { name: e.target.value })} placeholder={t('Accompagnement')} /></label>
          <label>{t('Réponses (séparées par « ; », supplément avec +)')}<input value={g.options} onChange={(e) => set(i, { options: e.target.value })} placeholder="Frites; Banane plantain +1" /></label>
          <label className="food-check"><input type="checkbox" checked={g.required} onChange={(e) => set(i, { required: e.target.checked })} /> {t('Obligatoire')}</label>
          <label className="food-check"><input type="checkbox" checked={g.multiple} onChange={(e) => set(i, { multiple: e.target.checked })} /> {t('Plusieurs réponses possibles')}</label>
          <button type="button" className="secondary-btn small-btn" onClick={() => setGroups(groups.filter((_, j) => j !== i))}>{t('Retirer ce choix')}</button>
        </div>
      ))}
      <button type="button" className="secondary-btn small-btn" onClick={() => setGroups([...groups, emptyGroup()])}>{t('Ajouter un choix')}</button>
    </fieldset>
  )
}

const FOOD_WORDS = /restaur|aliment|repas|food|cuisine|nourriture/i

/** Adds a dish (a food offer with its photo, put on sale, then on the menu) or edits a dish's section and choices. */
function DishForm({ business, storeId, data, dish, done }: { business: Business; storeId: string; data: Management; dish?: Dish; done: () => void }) {
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [price, setPrice] = useState('')
  const [section, setSection] = useState(dish?.section_id ?? data.sections[0]?.id ?? '')
  const [allergens, setAllergens] = useState((dish?.allergens ?? []).join(', '))
  const [groups, setGroups] = useState<GroupDraft[]>(() => (dish ? toDrafts(dish) : []))
  const [photo, setPhoto] = useState<File | null>(null)
  const [preview, setPreview] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  // The offer is created once: a retry after a later failure reuses it instead of making a second dish.
  const [created, setCreated] = useState(dish?.listing_id ?? '')

  const choose = (file: File | undefined) => {
    if (!file) return
    setPhoto(file)
    setPreview(typeof URL.createObjectURL === 'function' ? URL.createObjectURL(file) : '')
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true); setError(null)
    try {
      let listingId = created
      if (!listingId) {
        const categories = await searchApi.categories()
        const category = categories.find((c) => FOOD_WORDS.test(`${c.name} ${c.slug}`)) ?? categories[0]
        if (!category) throw new Error(t('Aucune catégorie n’est disponible.'))
        const seller = business.org.seller_profiles.find((p) => p.mine) ?? business.org.seller_profiles[0]
        if (!seller) throw new Error(t('Complète d’abord l’inscription de ton entreprise (profil vendeur).'))
        const url = photo ? await uploadPhoto(photo) : ''
        const listing = await sellerApi.createListing({
          store_id: storeId, seller_id: seller.id, category_id: category.id, title: title.trim(), description: description.trim(),
          listing_type: 'food', vertical: 'RESTAURANT', pricing_model: 'fixed', price_amount: Number(price),
          price_currency: data.restaurant.currency, image_urls: url ? [url] : [], availability: 'available',
        }, crypto.randomUUID())
        listingId = listing.id
        setCreated(listingId)
      }
      if (!dish || dish.published === false) await sellerApi.setListingState(listingId, 'publish')
      await foodApi.saveDish(storeId, listingId, {
        section_id: section, available: dish ? !dish.sold_out : true,
        allergens: allergens.split(',').map((a) => a.trim()).filter(Boolean), option_groups: toGroups(groups),
      })
      done()
    } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <form className="food-form" onSubmit={(e) => void submit(e)}>
      {!dish && (
        <>
          <label>{t('Photo du plat')}<input type="file" accept="image/jpeg,image/png,image/webp" onChange={(e) => choose(e.target.files?.[0])} /></label>
          {preview && <img className="food-preview" src={preview} alt={t('Aperçu de la photo')} />}
          <label>{t('Nom du plat')}<input value={title} onChange={(e) => setTitle(e.target.value)} required maxLength={120} /></label>
          <label>{t('Description')}<textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} rows={2} /></label>
          <label>{t('Prix ({currency})', { currency: data.restaurant.currency })}<input type="number" min="0.01" step="0.01" value={price} onChange={(e) => setPrice(e.target.value)} required /></label>
        </>
      )}
      <label>{t('Section du menu')}
        <select value={section} onChange={(e) => setSection(e.target.value)}>
          <option value="">{t('Sans section')}</option>
          {data.sections.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </select>
      </label>
      <label>{t('Allergènes (séparés par des virgules)')}<input value={allergens} onChange={(e) => setAllergens(e.target.value)} placeholder={t('arachide, œuf')} /></label>
      <GroupsEditor groups={groups} setGroups={setGroups} />
      {error && <ErrorNote error={error} />}
      <button type="submit" className="primary-btn" disabled={busy}>{busy ? t('Enregistrement…') : dish ? t('Enregistrer') : t('Ajouter au menu')}</button>
    </form>
  )
}

function MenuTab({ business, storeId, data, reload }: { business: Business; storeId: string; data: Management; reload: () => void }) {
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState('')
  const [section, setSection] = useState('')
  const action = useAction()
  const addSection = (e: FormEvent) => {
    e.preventDefault()
    if (!section.trim()) return
    void action.run('section', () => foodApi.saveSection(storeId, section.trim(), data.sections.length), () => { setSection(''); reload() })
  }
  const groups = [...data.sections, { id: '', name: t('Sans section') }].map((s) => ({
    ...s, dishes: data.dishes.filter((d) => (s.id ? d.section_id === s.id : !data.sections.some((x) => x.id === d.section_id))),
  }))
  return (
    <>
      <form className="food-filters" onSubmit={addSection}>
        <input className="biz-search" aria-label={t('Nouvelle section')} placeholder={t('Nouvelle section : Plats, Boissons…')} value={section} onChange={(e) => setSection(e.target.value)} />
        <button type="submit" className="secondary-btn" disabled={!!action.busy || !section.trim()}>{t('Créer la section')}</button>
        <button type="button" className="primary-btn" onClick={() => { setAdding(!adding); setEditing('') }}>{adding ? t('Fermer') : t('Ajouter un plat')}</button>
      </form>
      {action.error && <ErrorNote error={action.error} />}
      {adding && <DishForm business={business} storeId={storeId} data={data} done={() => { setAdding(false); reload() }} />}
      {data.dishes.length === 0 && !adding && <Empty icon="cart" title={t('Ton menu est vide')}>{t('Ajoute ton premier plat avec sa photo et son prix.')}</Empty>}
      {groups.filter((g) => g.id || g.dishes.length > 0).map((g) => (
        <Section key={g.id || 'none'} title={g.name} action={g.id ? (
          <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => { if (window.confirm(t('Supprimer cette section ? Les plats restent au menu.'))) void action.run(g.id, () => foodApi.deleteSection(storeId, g.id), reload) }}>{t('Supprimer la section')}</button>
        ) : undefined}>
          <ul className="food-list">
            {g.dishes.map((d) => (
              <li key={d.listing_id} className={d.sold_out ? 'food-dish is-closed' : 'food-dish'}>
                {d.image_url ? <img src={d.image_url} alt="" width={72} height={72} loading="lazy" /> : null}
                <div>
                  <strong>{d.title}</strong>
                  <span className="food-meta">
                    <span>{formatMinor(d.price_minor, d.currency)}</span>
                    {d.sold_out && <span>{t('Épuisé')}</span>}
                    {d.published === false && <span>{t('Pas encore en vente')}</span>}
                    {!d.image_url && <span>{t('Sans photo')}</span>}
                  </span>
                  {d.option_groups.map((o) => <span key={o.id} className="food-tags">{o.name} : {o.options.map((x) => x.name).join(', ')}</span>)}
                  <span className="food-filters">
                    <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => void action.run(d.listing_id, () => foodApi.setDishAvailable(storeId, d.listing_id, d.sold_out), reload)}>{d.sold_out ? t('De nouveau disponible') : t('Marquer épuisé')}</button>
                    <button type="button" className="secondary-btn small-btn" onClick={() => { setEditing(editing === d.listing_id ? '' : d.listing_id); setAdding(false) }}>{t('Section et choix')}</button>
                  </span>
                  {editing === d.listing_id && <DishForm business={business} storeId={storeId} data={data} dish={d} done={() => { setEditing(''); reload() }} />}
                </div>
              </li>
            ))}
          </ul>
        </Section>
      ))}
    </>
  )
}

type Tab = 'orders' | 'menu' | 'hours' | 'profile'

function Console({ business, storeId }: { business: Business; storeId: string }) {
  // A store without a restaurant profile yet answers "not found": that is the first step, not a failure.
  const state = useAsync(() => foodApi.manage(storeId).catch((err: unknown) => { if (toApiError(err).status === 404) return null; throw err }), [storeId])
  // Once online, the orders are what the kitchen looks at first.
  const [chosen, setTab] = useState<Tab | null>(null)
  const action = useAction()
  if (state.error) return <ErrorNote error={state.error} onRetry={state.reload} />
  if (state.data === undefined) return <Loading />
  const data = state.data
  if (!data) {
    return (
      <>
        <p>{t('Étape 1 : présente ton restaurant. Tu ajouteras ensuite tes horaires et ton menu.')}</p>
        <Profile business={business} storeId={storeId} data={null} saved={state.reload} />
      </>
    )
  }
  const r = data.restaurant
  const tab: Tab = chosen ?? (r.status === 'approved' ? 'orders' : 'menu')
  const [label, tone] = STATUS[r.status] ?? STATUS.draft
  return (
    <>
      <div className="food-filters">
        <Badge tone={tone}>{t(label)}</Badge>
        <button type="button" className="secondary-btn" disabled={!!action.busy} onClick={() => void action.run('pause', () => foodApi.setAccepting(storeId, !r.accepting), state.reload)}>
          {r.accepting ? t('Mettre les commandes en pause') : t('Reprendre les commandes')}
        </button>
        {r.status === 'draft' && <button type="button" className="primary-btn" disabled={!!action.busy} onClick={() => void action.run('submit', () => foodApi.submit(storeId), state.reload)}>{t('Envoyer pour validation')}</button>}
        {r.status === 'approved' && <Link className="secondary-btn" to={`/food/${storeId}`}>{t('Voir ma page')}</Link>}
      </div>
      {r.review_note && <p className="form-error" role="status">{t('Message de l’équipe : {note}', { note: r.review_note })}</p>}
      {action.error && <ErrorNote error={action.error} />}
      <Tabs<Tab> value={tab} onChange={setTab} options={[{ id: 'orders', label: t('Commandes') }, { id: 'menu', label: t('Menu'), count: data.dishes.length }, { id: 'hours', label: t('Horaires') }, { id: 'profile', label: t('Fiche') }]} />
      {tab === 'orders' && <RestaurantOrders storeId={storeId} />}
      {tab === 'menu' && <MenuTab business={business} storeId={storeId} data={data} reload={state.reload} />}
      {tab === 'hours' && <Hours storeId={storeId} data={data} saved={state.reload} />}
      {tab === 'profile' && <Profile business={business} storeId={storeId} data={data} saved={state.reload} />}
    </>
  )
}

function Shop({ business }: { business: Business }) {
  const [name, setName] = useState(business.org.display_name)
  const [phone, setPhone] = useState('')
  const action = useAction()
  const store = business.org.stores[0]
  if (!business.manager) return <Empty icon="lock" title={t('Ton rôle ne donne pas accès à ces données')}>{t('Demande au propriétaire de l’entreprise de te donner le rôle nécessaire.')}</Empty>
  if (store) return <Console business={business} storeId={store.id} />
  return (
    <form className="food-form" onSubmit={(e) => { e.preventDefault(); void action.run('store', () => sellerApi.createStore(business.org.organization_id, name.trim(), phone.trim()), business.reload) }}>
      <p>{t('Ouvre d’abord le point de vente de ton restaurant.')}</p>
      <label>{t('Nom du restaurant')}<input value={name} onChange={(e) => setName(e.target.value)} required /></label>
      <label>{t('Téléphone du restaurant')}<input type="tel" value={phone} onChange={(e) => setPhone(e.target.value)} required placeholder="+243…" /></label>
      {action.error && <ErrorNote error={action.error} />}
      <button type="submit" className="primary-btn" disabled={!!action.busy}>{t('Créer le point de vente')}</button>
    </form>
  )
}

export function BusinessRestaurant() {
  return (
    <BusinessPage title={t('Restaurant et menu')} lede={t('Ta carte, tes horaires et tes plats, tels que les clients les voient.')}>
      {(business) => <Shop business={business} />}
    </BusinessPage>
  )
}
