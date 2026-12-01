import { useState, type FormEvent } from 'react'
import { consoleApi } from '@/api/console'
import { sellerApi } from '@/api/seller'
import { formatMoney } from '@/lib/format'
import { listingSale } from '@/lib/promo'
import { useAsync } from '@/lib/useAsync'
import { Badge, Empty, ErrorNote } from '@/ui/kit'
import { NewOffer } from '@/supplier/MyOffers'
import { BusinessPage, Loaded, Row, Section, statusLabel, useAction, type Business, type StatusMap } from '@/business/ui'
import type { ListingDetail } from '@/types'
import { t, tx } from '@/lib/i18n'

/* What a business offers: its published offers and prices, its sales, and its stock. */

const LISTING_STATUSES: StatusMap = {
  published: [tx('Publiée'), 'green'], draft: [tx('Brouillon'), 'amber'], paused: [tx('En pause'), 'neutral'], pending_review: [tx('En revue'), 'amber'],
  rejected: [tx('Refusée'), 'red'], suspended: [tx('Suspendue'), 'red'], closed: [tx('Retirée'), 'neutral'], archived: [tx('Archivée'), 'neutral'],
}

function EditOffer({ listing, onDone, onCancel }: { listing: ListingDetail; onDone: () => void; onCancel: () => void }) {
  const [title, setTitle] = useState(listing.title)
  const [price, setPrice] = useState(String(listing.price_amount))
  const [description, setDescription] = useState(listing.description ?? '')
  const action = useAction()
  const value = Number(price.replace(',', '.'))
  const save = (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim() || !(value > 0)) return
    void action.run('save', () => sellerApi.updateListing(listing.id, { title: title.trim(), description: description.trim(), price_amount: value }), onDone)
  }
  return (
    <form className="form-grid biz-form" onSubmit={save} aria-label={t('Modifier {title}', { title: listing.title })}>
      <label className="full">{t('Titre')}<input value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} required /></label>
      <label>{t('Prix par unité ({currency})', { currency: listing.price_currency })}<input inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} required /></label>
      <label className="full">{t('Description')}<textarea value={description} rows={3} maxLength={4000} onChange={(e) => setDescription(e.target.value)} /></label>
      <div className="full form-actions">
        {action.error && <ErrorNote error={action.error} />}
        <button type="button" className="secondary-btn" onClick={onCancel}>{t('Annuler')}</button>
        <button type="submit" className="primary-btn" disabled={!!action.busy || !title.trim() || !(value > 0)}>{t('Enregistrer')}</button>
      </div>
    </form>
  )
}

function Offers({ org, manager, reload }: Business) {
  const id = org.organization_id
  const listings = useAsync(() => sellerApi.listings(id), [id])
  const action = useAction()
  const [editing, setEditing] = useState('')
  const seller = org.seller_profiles.find((s) => s.mine) ?? org.seller_profiles[0]
  const store = org.stores[0]
  const change = (key: string, run: () => Promise<unknown>) => void action.run(key, run, listings.reload)
  if (!seller) return <Empty icon="building" title={t('Profil vendeur manquant')}>{t('Termine l’inscription fournisseur de ton entreprise.')}</Empty>
  if (!store) {
    return (
      <>
        {action.error && <ErrorNote error={action.error} />}
        <div className="nego-callout">
          <span>{t('Ouvre la boutique de ton entreprise pour y publier tes offres.')}</span>
          {manager && <button type="button" className="primary-btn small-btn" disabled={!!action.busy} onClick={() => void action.run('store', () => sellerApi.createStore(id, org.display_name, ''), reload)}>{t('Ouvrir ma boutique')}</button>}
        </div>
      </>
    )
  }
  return (
    <>
      {action.error && <ErrorNote error={action.error} />}
      <Section title={t('Mes offres')}>
        <Loaded state={listings}>{(list) => !list.length ? <p className="nego-help">{t('Aucune offre pour l’instant.')}</p> : (
          <div className="list">
            {list.map((l) => {
              const [label, tone] = statusLabel(LISTING_STATUSES, l.status)
              const sale = listingSale(l)
              const editable = l.status === 'draft' || l.status === 'paused'
              return (
                <div key={l.id}>
                  <Row icon="layers" title={l.title} side={<Badge tone={tone}>{label}</Badge>}
                    detail={sale ? t('{price} en promotion (au lieu de {before})', { price: formatMoney(l.price_amount, l.price_currency), before: formatMoney(sale.compareAt, l.price_currency) }) : formatMoney(l.price_amount, l.price_currency)}>
                    {manager && l.status === 'draft' && <button type="button" className="primary-btn small-btn" disabled={!!action.busy} onClick={() => change(l.id, () => sellerApi.setListingState(l.id, 'publish'))}>{t('Publier')}</button>}
                    {manager && l.status === 'published' && <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => change(l.id, () => sellerApi.setListingState(l.id, 'pause'))}>{t('Mettre en pause')}</button>}
                    {manager && l.status === 'paused' && <button type="button" className="primary-btn small-btn" disabled={!!action.busy} onClick={() => change(l.id, () => sellerApi.setListingState(l.id, 'resume'))}>{t('Remettre en ligne')}</button>}
                    {manager && editable && <button type="button" className="secondary-btn small-btn" aria-expanded={editing === l.id} onClick={() => setEditing(editing === l.id ? '' : l.id)}>{t('Modifier')}</button>}
                    {manager && l.status === 'published' && !sale && (
                      <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
                        onClick={() => { const typed = window.prompt(t('Prix de promotion en {currency} (prix actuel : {price})', { currency: l.price_currency, price: l.price_amount })); const v = Number((typed ?? '').replace(',', '.')); if (v > 0) change(l.id, () => sellerApi.setPromotion(l.id, v)) }}>{t('Promotion')}</button>
                    )}
                    {manager && sale && <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => change(l.id, () => sellerApi.endPromotion(l.id))}>{t('Fin de promotion')}</button>}
                    {manager && l.status !== 'closed' && (
                      <button type="button" className="secondary-btn small-btn" disabled={!!action.busy}
                        onClick={() => { if (window.confirm(t('Retirer définitivement cette offre de la vente ?'))) change(l.id, () => consoleApi.closeListing(l.id)) }}>{t('Retirer')}</button>
                    )}
                  </Row>
                  {editing === l.id && editable && <EditOffer listing={l} onCancel={() => setEditing('')} onDone={() => { setEditing(''); listings.reload() }} />}
                </div>
              )
            })}
          </div>
        )}</Loaded>
        <p className="nego-help">{t('Pour changer le titre ou le prix d’une offre publiée, mets-la d’abord en pause.')}</p>
      </Section>
      {manager && <NewOffer org={org} storeId={store.id} sellerId={seller.id} onDone={() => listings.reload()} />}
    </>
  )
}

export function BusinessOffers() {
  return <BusinessPage title={t('Offres et prix')} lede={t('Publie ce que tu vends, change tes prix et lance des promotions.')}>{(b) => <Offers {...b} />}</BusinessPage>
}

function StockList({ org, manager }: Business) {
  const id = org.organization_id
  const stock = useAsync(async () => {
    const [items, listings] = await Promise.all([sellerApi.inventory(id), sellerApi.listings(id)])
    const titles = new Map(listings.map((l) => [l.id, l.title]))
    return items.map((i) => ({ ...i, title: titles.get(i.listing_id) ?? i.listing_id.slice(0, 8) }))
  }, [id])
  const action = useAction()
  const adjust = (listingId: string) => {
    const typed = window.prompt(t('Quantité à ajouter (ou à retirer avec un signe moins)'))
    const delta = Number((typed ?? '').trim())
    if (!typed || !Number.isInteger(delta) || delta === 0) return
    const reason = window.prompt(t('Raison (réapprovisionnement, perte, inventaire…)'))
    if (!reason?.trim()) return
    void action.run(listingId, () => consoleApi.adjustStock(id, listingId, delta, reason.trim()), stock.reload)
  }
  return (
    <Loaded state={stock}>{(items) => !items.length ? (
      <Empty icon="archive" title={t('Aucun stock suivi')}>{t('Les quantités apparaissent ici pour les offres dont le stock est suivi.')}</Empty>
    ) : (
      <>
        {action.error && <ErrorNote error={action.error} />}
        <div className="list">
          {items.map((i) => (
            <Row key={i.id} icon="archive" title={i.title} detail={t('total {total} · réservé {reserved} · vendu {sold}', { total: i.total, reserved: i.reserved, sold: i.consumed })}
              side={<Badge tone={i.available > 0 ? 'green' : 'red'}>{t('{n} disponibles', { n: i.available })}</Badge>}>
              {manager && <button type="button" className="secondary-btn small-btn" disabled={!!action.busy} onClick={() => adjust(i.listing_id)}>{t('Ajuster')}</button>}
            </Row>
          ))}
        </div>
      </>
    )}</Loaded>
  )
}

export function BusinessStock() {
  return <BusinessPage title={t('Stock')} lede={t('Les quantités disponibles de tes offres, avec la raison de chaque ajustement.')}>{(b) => <StockList {...b} />}</BusinessPage>
}
