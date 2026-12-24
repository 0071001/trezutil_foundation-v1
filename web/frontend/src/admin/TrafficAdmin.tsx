import { useState } from 'react'
import { trafficApi, TRAFFIC_PERIODS, type TrafficPeriod, type TrafficRow } from '@/api/traffic'
import { t, tn, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { day, Empty, Failed, Loading, Metric, n, Notice, PageHead, Panel, Tabs } from '@/admin/ui'

/*
 * The audience of the site and the app: how many people come, from where, on what, what they open and look for, and
 * how far they go. Measured by Trezutil itself, without cookies and without keeping addresses (lib/traffic.ts).
 */

const CHANNEL: Record<string, string> = {
  direct: tx('Accès direct'), search: tx('Moteurs de recherche'), social: tx('Réseaux sociaux'), email: tx('E-mail'),
  messaging: tx('Messageries'), campaign: tx('Campagnes'), referral: tx('Autres sites'), internal: tx('Navigation interne'),
}
const DEVICE: Record<string, string> = { desktop: tx('Ordinateur'), mobile: tx('Téléphone'), tablet: tx('Tablette') }
const STEP: Record<string, string> = {
  visit: tx('Ont visité'), search: tx('Ont cherché'), offer_view: tx('Ont ouvert une offre'),
  cart_or_negotiate: tx('Ont ajouté au panier ou négocié'), checkout: tx('Ont lancé une commande'),
}
const EVENT: Record<string, string> = {
  search: tx('Recherches'), offer_view: tx('Offres ouvertes'), cart_add: tx('Ajouts au panier'), negotiate: tx('Négociations lancées'),
  checkout: tx('Commandes lancées'), signup: tx('Inscriptions'), whatsapp_click: tx('Clics WhatsApp'),
}
const VERTICAL: Record<string, string> = {
  products: tx('Produits'), restaurant: tx('Restauration'), hotel: tx('Hôtels'), service: tx('Services'), vehicle: tx('Véhicules'),
  event: tx('Événements'), real_estate: tx('Immobilier'), food: tx('Restauration'),
}

const named = (map: Record<string, string>) => (key: string) => (map[key] ? t(map[key]) : key.replace(/_/g, ' '))
const percent = (v: number) => `${Math.round(v * 100)} %`

/** Change from the previous window, said in words ("+12 %"), never invented when there was nothing before. */
function change(now: number, before: number): string {
  if (!before) return now ? t('nouveau') : t('inchangé')
  const d = Math.round(((now - before) / before) * 100)
  return d === 0 ? t('inchangé') : `${d > 0 ? '+' : ''}${d} %`
}

function Bars({ rows, label, empty }: { rows: TrafficRow[]; label?: (key: string) => string; empty?: string }) {
  const top = rows.filter((r) => r.count > 0)
  const total = top.reduce((sum, r) => sum + r.count, 0)
  const max = Math.max(1, ...top.map((r) => r.count))
  if (!top.length) return <p className="cc-muted cc-quiet">{empty ?? t('Rien à afficher sur la période.')}</p>
  return (
    <div className="cc-bars cc-bars-plain">
      {top.map((r) => (
        <div key={`${r.group}|${r.label}`}>
          <span title={r.label}>{label ? label(r.label) : r.label || t('Inconnu')}{r.group ? <small className="cc-muted"> · {label ? r.group : (CHANNEL[r.group] ? t(CHANNEL[r.group]!) : r.group)}</small> : null}</span>
          <strong>{n(r.count)} <small className="cc-muted">{Math.round((r.count / total) * 100)} %</small></strong>
          <i><b style={{ width: `${Math.max(2, (r.count / max) * 100)}%` }} /></i>
        </div>
      ))}
    </div>
  )
}

function Series({ points }: { points: { date: string; visitors: number; views: number }[] }) {
  const max = Math.max(1, ...points.map((p) => p.views))
  return (
    <figure className="cc-daybars" aria-label={t('Visiteurs et pages vues, jour par jour')}>
      <figcaption><b>{t('Pages vues')}</b><span>{n(points.reduce((s, p) => s + p.views, 0))}</span></figcaption>
      <div aria-hidden="true">
        {points.map((p) => <i key={p.date} title={t('{date} : {visitors} visiteurs, {views} pages vues', { date: day(p.date), visitors: n(p.visitors), views: n(p.views) })} style={{ height: `${Math.max(p.views ? 4 : 1, Math.round((p.views / max) * 100))}%` }} />)}
      </div>
      {points.length > 0 && <div className="cc-daybars-axis" aria-hidden="true"><span>{day(points[0]!.date)}</span><span>{day(points[points.length - 1]!.date)}</span></div>}
    </figure>
  )
}

function Hours({ hours }: { hours: number[] }) {
  const max = Math.max(1, ...hours)
  return (
    <figure className="cc-daybars" aria-label={t('Pages vues par heure')}>
      <div aria-hidden="true">
        {hours.map((v, h) => <i key={h} title={t('{hour} h : {views} pages vues', { hour: h, views: n(v) })} style={{ height: `${Math.max(v ? 4 : 1, Math.round((v / max) * 100))}%` }} />)}
      </div>
      <div className="cc-daybars-axis" aria-hidden="true"><span>0 h</span><span>12 h</span><span>23 h</span></div>
    </figure>
  )
}

export function TrafficAdmin() {
  const [period, setPeriod] = useState<TrafficPeriod>(30)
  const report = useAsync(() => trafficApi.report(period), [period])
  const r = report.data
  return (
    <>
      <PageHead eyebrow={t('Plateforme / Trafic')} title={t('Trafic')} description={t('Qui visite Trezutil, d’où viennent les visites et ce qui les intéresse.')}>
        <Tabs value={String(period)} onChange={(v) => setPeriod(Number(v) as TrafficPeriod)} options={TRAFFIC_PERIODS.map((p) => ({ id: String(p), label: tn(p, '{n} jour', '{n} jours') }))} />
      </PageHead>
      {report.loading && !r ? <Loading /> : report.error ? <Failed error={report.error} onRetry={report.reload} /> : r && (
        <>
          <p className="cc-muted">{t('Du {from} au {to} (heure de Kinshasa), comparé aux {n} jours précédents.', { from: day(r.from), to: day(r.to), n: r.days })}</p>
          <Notice title={t('Comment lire ces chiffres')} tone="mint">
            {t('Un visiteur est compté une fois par jour : son identifiant change chaque jour et n’est pas conservé, donc quelqu’un qui revient trois jours compte trois fois. Aucun cookie, aucune adresse IP et aucun texte libre n’est enregistré. Les visiteurs qui refusent le suivi (Ne pas me suivre) ne sont pas comptés.')}
          </Notice>
          <div className="cc-metric-grid">
            <Metric label={t('Visiteurs (par jour)')} value={n(r.current.visitors)} note={change(r.current.visitors, r.previous.visitors)} icon="users" />
            <Metric label={t('Pages vues')} value={n(r.current.views)} note={change(r.current.views, r.previous.views)} icon="layers" />
            <Metric label={t('Visites')} value={n(r.current.sessions)} note={t('{n} pages par visite', { n: r.current.viewsPerSession.toFixed(1) })} icon="message" />
            <Metric label={t('Rebond')} value={percent(r.current.bounceRate)} note={t('Une seule page, sans action')} icon="chart" />
            <Metric label={t('Actions d’intérêt')} value={n(r.current.events)} note={change(r.current.events, r.previous.events)} icon="cart" />
            <Metric label={t('Connectés')} value={n(r.current.signedIn)} note={t('visiteurs avec un compte')} icon="lock" />
          </div>
          <div className="cc-dashboard-grid">
            <div className="cc-stack cc-full">
              <Panel wide title={t('Jour par jour')}>
                {r.current.views === 0 ? <Empty icon="chart" title={t('Aucune visite sur la période.')} /> : <Series points={r.series} />}
              </Panel>
              <Panel wide title={t('Parcours des visiteurs')} sub={t('Combien de visiteurs-jours atteignent chaque étape')}>
                {r.funnel.every((s) => !s.count) ? <Empty icon="chart" title={t('Aucune visite sur la période.')} /> : (
                  <Bars rows={r.funnel.map((s) => ({ label: s.name, group: '', count: s.count, extra: 0 }))} label={named(STEP)} />
                )}
              </Panel>
              <Panel wide title={t('Pages les plus vues')}>
                {!r.topPages.length ? <Empty icon="box" title={t('Aucune visite sur la période.')} /> : (
                  <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Page')}</th><th>{t('Pages vues')}</th><th>{t('Visiteurs')}</th></tr></thead><tbody>
                    {r.topPages.map((p) => <tr key={p.label}><td><code>{p.label}</code></td><td>{n(p.count)}</td><td>{n(p.extra)}</td></tr>)}
                  </tbody></table></div>
                )}
              </Panel>
            </div>
            <Panel title={t('D’où viennent les visites')}><Bars rows={r.channels} label={named(CHANNEL)} /></Panel>
            <Panel title={t('Sources précises')} sub={t('Site ou application d’origine')}><Bars rows={r.sources} /></Panel>
            <Panel title={t('Campagnes')} sub={t('Liens avec utm_campaign')}><Bars rows={r.campaigns} empty={t('Aucune campagne sur la période.')} /></Panel>
            <Panel title={t('Pages d’arrivée')}><Bars rows={r.entryPages} /></Panel>
            <Panel title={t('Secteurs qui intéressent')}><Bars rows={r.verticals} label={named(VERTICAL)} empty={t('Aucune recherche ni offre ouverte sur la période.')} /></Panel>
            <Panel title={t('Catégories')}><Bars rows={r.categories} empty={t('Aucune catégorie sur la période.')} /></Panel>
            <Panel title={t('Ce que les gens cherchent')} sub={t('Termes courts, sans chiffres ni adresses')}><Bars rows={r.terms} empty={t('Aucune recherche sur la période.')} /></Panel>
            <Panel title={t('Actions')}><Bars rows={r.events} label={named(EVENT)} empty={t('Aucune action sur la période.')} /></Panel>
            <Panel title={t('Appareils')}><Bars rows={r.devices} label={named(DEVICE)} /></Panel>
            <Panel title={t('Navigateurs')}><Bars rows={r.browsers} /></Panel>
            <Panel title={t('Systèmes')}><Bars rows={r.systems} /></Panel>
            <Panel title={t('Langues')}><Bars rows={r.languages} /></Panel>
            <Panel title={t('Pays')} sub={t('Seulement si le proxy du site le fournit')}><Bars rows={r.countries.map((c) => ({ ...c, label: c.label || '' }))} label={(k) => k || t('Inconnu')} empty={t('Le pays n’est pas fourni par le proxy du site.')} /></Panel>
            <Panel title={t('Heures de la journée')} sub={t('Heure de Kinshasa')}><Hours hours={r.byHour} /></Panel>
          </div>
        </>
      )}
    </>
  )
}
