import { useEffect, useMemo, useRef, useState } from 'react'
import { useParams } from 'react-router'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import '@/styles/delivery.css'
import { http, toApiError } from '@/api/client'
import { t } from '@/lib/i18n'
import { str } from '@/api/json'

/*
 * The live map of one delivery, for the buyer or for whoever carries it. The link (sent on WhatsApp) belongs to one
 * side of one delivery and stops working when the delivery is over, so no sign-in is asked. Each side sees the other
 * on the map, and may share its own position.
 */

interface Point { lat: number; lng: number; accuracy_m: number; at: number }
interface Live {
  status: string
  label: string
  you: 'buyer' | 'courier'
  other: Point | null
  mine: Point | null
  stale: boolean
  address: string
  other_name: string
  other_phone: string
}

const POLL_MS = 5000
const SHARE_EVERY_MS = 5000
const KINSHASA: [number, number] = [-4.325, 15.322]

function dot(kind: 'me' | 'other') {
  return L.divIcon({ className: '', html: `<div class="track-dot ${kind}"></div>`, iconSize: [18, 18], iconAnchor: [9, 9] })
}

export function TrackPage() {
  const { token = '' } = useParams()
  const [live, setLive] = useState<Live | null>(null)
  const [gone, setGone] = useState(false)
  const [sharing, setSharing] = useState(false)
  const [shareError, setShareError] = useState('')
  const mapEl = useRef<HTMLDivElement | null>(null)
  const map = useRef<L.Map | null>(null)
  const markers = useRef<{ me?: L.Marker; other?: L.Marker }>({})
  const fitted = useRef(false)
  const base = useMemo(() => `/delivery/track/${encodeURIComponent(token)}`, [token])

  // The other side's position, every few seconds, until the link stops working.
  useEffect(() => {
    let alive = true
    const load = async () => {
      try {
        const data = await http.get<Live>(base)
        if (alive) setLive({ ...data, address: str(data.address), other_name: str(data.other_name), other_phone: str(data.other_phone) })
      } catch (err) {
        if (alive && toApiError(err).status === 404) setGone(true)
      }
    }
    void load()
    const timer = window.setInterval(() => { if (document.visibilityState === 'visible') void load() }, POLL_MS)
    return () => { alive = false; window.clearInterval(timer) }
  }, [base])

  // Sharing my position: the phone's GPS, sent every few seconds while the page stays open.
  useEffect(() => {
    if (!sharing) return
    if (!('geolocation' in navigator)) { setShareError(t('Ce téléphone ne partage pas sa position.')); setSharing(false); return }
    let last = 0
    const id = navigator.geolocation.watchPosition(
      (pos) => {
        setShareError('')
        const now = Date.now()
        if (now - last < SHARE_EVERY_MS) return
        last = now
        void http.post(base, { lat: pos.coords.latitude, lng: pos.coords.longitude, accuracy_m: Math.round(pos.coords.accuracy || 0) }).catch(() => undefined)
      },
      () => { setShareError(t('Position refusée ou indisponible : autorise la localisation pour cette page.')); setSharing(false) },
      { enableHighAccuracy: true, maximumAge: 4000, timeout: 20000 },
    )
    return () => navigator.geolocation.clearWatch(id)
  }, [sharing, base])

  // The map.
  useEffect(() => {
    if (!mapEl.current || map.current) return
    map.current = L.map(mapEl.current, { zoomControl: true, attributionControl: true }).setView(KINSHASA, 12)
    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: '© OpenStreetMap' }).addTo(map.current)
    return () => { map.current?.remove(); map.current = null; markers.current = {}; fitted.current = false }
  }, [gone])

  useEffect(() => {
    const m = map.current
    if (!m || !live) return
    const place = (key: 'me' | 'other', p: Point | null) => {
      const current = markers.current[key]
      if (!p) { current?.remove(); markers.current[key] = undefined; return }
      if (current) current.setLatLng([p.lat, p.lng])
      else markers.current[key] = L.marker([p.lat, p.lng], { icon: dot(key) }).addTo(m)
    }
    place('me', live.mine)
    place('other', live.other)
    const points = [live.mine, live.other].filter((p): p is Point => !!p).map((p) => [p.lat, p.lng] as [number, number])
    if (points.length === 0) return
    if (!fitted.current || points.length > 1) {
      if (points.length > 1) m.fitBounds(points, { padding: [48, 48], maxZoom: 17 })
      else m.setView(points[0], 15)
      fitted.current = true
    }
  }, [live])

  if (gone) {
    return (
      <main className="track-gone">
        <h1>{t('Ce lien n’est plus valable')}</h1>
        <p>{t('La livraison est terminée ou annulée. Merci d’avoir utilisé Trezutil.')}</p>
      </main>
    )
  }

  const isCourier = live?.you === 'courier'
  const waiting = live && !live.other
  return (
    <main className="track">
      <header className="track-head">
        <h1>{live ? live.label : t('Livraison')}</h1>
        <p>{isCourier ? t('Ta position et celle de l’acheteur, en direct.') : t('Ta position et celle du livreur, en direct.')}</p>
      </header>
      <div ref={mapEl} className="track-map" role="img" aria-label={t('Carte de la livraison')} />
      <footer className="track-foot">
        {live?.stale && live.other && <div className="track-warn">{t('La dernière position date de plus de 2 minutes.')}</div>}
        {waiting && <div className="track-note">{isCourier ? t('L’acheteur n’a pas encore partagé sa position.') : t('Le livreur n’a pas encore partagé sa position.')}</div>}
        {live && (live.other_name || live.other_phone) && (
          <div className="track-who">
            <div>
              <b>{live.other_name}</b>
              <small>{isCourier ? t('Destinataire') : t('Livreur')}{live.other_phone ? ` · ${live.other_phone}` : ''}</small>
            </div>
            {live.other_phone && <a className="btn" href={`tel:${live.other_phone}`}>{t('Appeler')}</a>}
          </div>
        )}
        {isCourier && live?.address && <div className="track-note">{t('Adresse')} : {live.address}</div>}
        {shareError && <div className="track-warn">{shareError}</div>}
        <div className="track-actions">
          <button type="button" className={sharing ? 'btn' : 'btn primary'} onClick={() => setSharing((v) => !v)}>
            {sharing ? t('Arrêter le partage') : t('Partager ma position')}
          </button>
        </div>
        <div className="track-note">{sharing ? t('Ta position est partagée tant que cette page reste ouverte. Elle est effacée à la fin de la livraison.') : t('Ta position n’est partagée que si tu le demandes, uniquement avec l’autre personne de cette livraison.')}</div>
      </footer>
    </main>
  )
}
