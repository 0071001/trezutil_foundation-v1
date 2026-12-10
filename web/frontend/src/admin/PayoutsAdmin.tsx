import { useState, type FormEvent } from 'react'
import { payoutsApi, type Balance, type Payout, type PayoutMethod } from '@/api/payouts'
import { toApiError, type ApiError } from '@/api/client'
import { formatMinor } from '@/lib/format'
import { locale, t, tx } from '@/lib/i18n'
import { useAsync } from '@/lib/useAsync'
import { Empty, Failed, Loading, PageHead, Panel, Status, Tabs } from '@/admin/ui'

/*
 * Reversements : ce que Trezutil doit aux vendeurs et aux livreurs, et l'enregistrement de chaque paiement fait à la
 * main. Rien n'est envoyé d'ici : on paie par mobile money ou en espèces, puis on note la référence.
 */

const METHODS: Record<PayoutMethod, string> = { mobile_money: tx('Mobile money'), cash: tx('Espèces'), bank: tx('Virement'), correction: tx('Correction') }
const day = (iso: string) => new Date(iso).toLocaleDateString(locale(), { day: '2-digit', month: 'short', year: 'numeric' })

function PayForm({ balance, done, cancel }: { balance: Balance; done: () => void; cancel: () => void }) {
  const [amount, setAmount] = useState(String(balance.owed_minor / 100))
  const [method, setMethod] = useState<PayoutMethod>('mobile_money')
  const [reference, setReference] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  // One key per opening of this form: pressing twice records one payment.
  const [key] = useState(() => crypto.randomUUID())
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true); setError(null)
    try {
      await payoutsApi.record({ payee_type: balance.payee_type, payee_id: balance.payee_id, amount_minor: Math.round(Number(amount.replace(',', '.')) * 100), currency: balance.currency, method, reference: reference.trim(), note: note.trim() }, key)
      done()
    } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <Panel title={t('Enregistrer un paiement à {name}', { name: balance.name })} sub={t('Envoie d’abord l’argent ({phone}), puis note-le ici.', { phone: balance.phone || '—' })} wide>
      <form className="cc-form" onSubmit={(e) => void submit(e)}>
        <label>{t('Montant ({currency})', { currency: balance.currency })}<input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} required /></label>
        <label>{t('Moyen')}
          <select value={method} onChange={(e) => setMethod(e.target.value as PayoutMethod)}>
            {(['mobile_money', 'cash', 'bank'] as PayoutMethod[]).map((m) => <option key={m} value={m}>{t(METHODS[m])}</option>)}
          </select>
        </label>
        <label>{t('Référence de la transaction')}<input value={reference} onChange={(e) => setReference(e.target.value)} required={method === 'mobile_money'} maxLength={80} /></label>
        <label>{t('Note (facultatif)')}<input value={note} onChange={(e) => setNote(e.target.value)} maxLength={300} /></label>
        {error && <Failed error={error} />}
        <div>
          <button type="submit" className="cc-btn" disabled={busy}>{t('Enregistrer le paiement')}</button>{' '}
          <button type="button" className="cc-btn" onClick={cancel}>{t('Annuler')}</button>
        </div>
      </form>
    </Panel>
  )
}

function Commission({ bps, done }: { bps: number; done: () => void }) {
  const [percent, setPercent] = useState(String(bps / 100))
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const next = Math.round(Number(percent.replace(',', '.')) * 100)
    if (!window.confirm(t('Appliquer {percent} % aux paiements reçus à partir de maintenant ?', { percent }))) return
    setBusy(true); setError(null)
    try { await payoutsApi.setCommission(next); done() } catch (err) { setError(toApiError(err)) } finally { setBusy(false) }
  }
  return (
    <Panel title={t('Commission')} sub={t('Sur les articles, pas sur les frais d’un livreur Trezutil. Les commandes déjà payées gardent leur taux.')}>
      <form className="cc-form" onSubmit={(e) => void submit(e)}>
        <label>{t('Taux (%)')}<input inputMode="decimal" value={percent} onChange={(e) => setPercent(e.target.value)} required /></label>
        {error && <Failed error={error} />}
        <div><button type="submit" className="cc-btn" disabled={busy}>{t('Changer le taux')}</button></div>
      </form>
    </Panel>
  )
}

type Tab = 'seller' | 'courier' | 'history'

/** A spreadsheet of what is owed, to prepare a round of payments. */
export function toCsv(rows: Balance[]): string {
  const cell = (v: string | number) => `"${String(v).replace(/^([=+\-@])/, "'$1").replace(/"/g, '""')}"`
  return [['nom', 'telephone', 'monnaie', 'a_payer', 'en_attente', 'deja_paye'].join(';'),
    ...rows.map((b) => [cell(b.name), cell(b.phone), b.currency, (b.owed_minor / 100).toFixed(2), (b.pending_minor / 100).toFixed(2), (b.paid_minor / 100).toFixed(2)].join(';'))].join('\n')
}

export function PayoutsAdmin() {
  const state = useAsync(() => payoutsApi.all(), [])
  const [tab, setTab] = useState<Tab>('seller')
  const [paying, setPaying] = useState<Balance | null>(null)
  const data = state.data
  const names = new Map((data?.balances ?? []).map((b) => [`${b.payee_type}:${b.payee_id}`, b.name]))
  const rows = (data?.balances ?? []).filter((b) => b.payee_type === tab)
  const download = () => {
    const url = URL.createObjectURL(new Blob([`﻿${toCsv(rows)}`], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `reversements-${tab}-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }
  return (
    <>
      <PageHead eyebrow={t('Argent')} title={t('Reversements')} description={t('Ce que Trezutil doit, et ce qui a été payé. « À payer » compte les commandes remises au client.')}>
        {rows.length > 0 && tab !== 'history' && <button type="button" className="cc-btn" onClick={download}>{t('Télécharger (CSV)')}</button>}
      </PageHead>
      {state.error ? <Failed error={state.error} onRetry={state.reload} /> : !data ? <Loading /> : (
        <>
          <Tabs<Tab> value={tab} onChange={(v) => { setTab(v); setPaying(null) }} options={[{ id: 'seller', label: t('Vendeurs') }, { id: 'courier', label: t('Livreurs') }, { id: 'history', label: t('Historique') }]} />
          {paying && <PayForm key={`${paying.payee_id}:${paying.currency}`} balance={paying} done={() => { setPaying(null); state.reload() }} cancel={() => setPaying(null)} />}
          {tab !== 'history' ? (
            <Panel title={tab === 'seller' ? t('Vendeurs') : t('Livreurs')} wide>
              {!rows.length ? <Empty icon="users" title={t('Rien à reverser pour le moment')} /> : (
                <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Nom')}</th><th>{t('Téléphone')}</th><th>{t('À payer')}</th><th>{t('En attente de remise')}</th><th>{t('Déjà payé')}</th><th /></tr></thead><tbody>
                  {rows.map((b) => (
                    <tr key={`${b.payee_id}:${b.currency}`}>
                      <td>{b.name || b.payee_id}<small> · {t('{n} commandes', { n: b.orders })}</small></td>
                      <td>{b.phone || '—'}</td>
                      <td><strong>{formatMinor(b.owed_minor, b.currency)}</strong>{b.owed_minor < 0 && <> <Status tone="warn">{t('Trop versé')}</Status></>}</td>
                      <td>{formatMinor(b.pending_minor, b.currency)}</td>
                      <td>{formatMinor(b.paid_minor, b.currency)}</td>
                      <td>{b.owed_minor > 0 && <button type="button" className="cc-btn" onClick={() => setPaying(b)}>{t('Payer')}</button>}</td>
                    </tr>
                  ))}
                </tbody></table></div>
              )}
            </Panel>
          ) : (
            <Panel title={t('Historique')} wide>
              {!data.payouts.length ? <Empty icon="box" title={t('Aucun paiement enregistré')} /> : (
                <div className="cc-table-wrap"><table className="cc-table"><thead><tr><th>{t('Date')}</th><th>{t('Bénéficiaire')}</th><th>{t('Montant')}</th><th>{t('Moyen')}</th><th>{t('Référence')}</th></tr></thead><tbody>
                  {data.payouts.map((p: Payout) => (
                    <tr key={p.id}>
                      <td>{day(p.created_at)}</td><td>{names.get(`${p.payee_type}:${p.payee_id}`) ?? p.payee_id}</td>
                      <td>{formatMinor(p.amount_minor, p.currency)}</td><td>{t(METHODS[p.method] ?? p.method)}</td><td>{p.reference || p.note || '—'}</td>
                    </tr>
                  ))}
                </tbody></table></div>
              )}
            </Panel>
          )}
          <Commission bps={data.commission_bps} done={state.reload} />
        </>
      )}
    </>
  )
}
