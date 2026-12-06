import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { authApi, type DeliveryStatus } from '@/api/auth'
import { toApiError, type ApiError } from '@/api/client'
import { keepPendingCode, pendingCode } from '@/auth/progress'
import { useGoogleButton } from '@/auth/useGoogleButton'
import { keepForSignIn } from '@/conversation/continuity'
import { LEGAL } from '@/lib/legal'
import { Honeypot, TurnstileBox } from '@/lib/turnstile'
import { safeReturnTo, useSession } from '@/lib/session'
import type { User } from '@/types'
import { Icon } from '@/ui/Icon'
import { errorText, LanguageToggle, Logo } from '@/ui/kit'
import { t } from '@/lib/i18n'
import { useMobile } from '@/lib/useMobile'
import { MIcon } from '@/mobile/icons'
import { Trezy } from '@/ui/Trezy'

/*
 * Sign-in: with Google (POST /auth/google, the official Google button) when the server offers it, or with a one-time
 * code sent to the phone (POST /auth/request-otp, /auth/verify-otp). Both open the same kind of account; signing in
 * the first time creates it. Either way the person goes back to where they came from (returnTo), a conversation
 * included.
 */

function googleError(e: ApiError): string {
  if (e.code === 'ACCOUNT_EXISTS') return t('Un compte Trezutil utilise déjà cette adresse e-mail. Connecte-toi avec ton numéro, puis lie Google dans Paramètres → Sécurité.')
  if (e.code === 'ACCOUNT_SUSPENDED') return t('Ce compte est suspendu.')
  return t('La connexion avec Google n’a pas abouti. Réessaie.')
}

/** Google's button. Hidden when the server does not offer Google. */
export function GoogleSignIn({ onSignedIn }: { onSignedIn: (user: User) => void }) {
  const holder = useRef<HTMLDivElement>(null)
  const [error, setError] = useState('')
  const { state, retry } = useGoogleButton(holder, {
    text: 'continue_with',
    onCredential: async (credential, nonce) => {
      setError('')
      try {
        onSignedIn(await authApi.signInWithGoogle(credential, nonce))
        return false
      } catch (err) {
        setError(googleError(toApiError(err)))
        return true
      }
    },
  })
  if (state === 'off') return null
  return (
    <div className="google-signin">
      <div ref={holder} className="google-button" aria-busy={state === 'busy' || state === 'loading'} hidden={state === 'unavailable'} />
      {state === 'busy' && <p className="muted-line" role="status">{t('Connexion avec Google…')}</p>}
      {state === 'unavailable' && (
        <p className="muted-line">{t('La connexion avec Google n’est pas disponible pour le moment.')}{' '}
          <button type="button" className="link-btn" onClick={retry}>{t('Réessayer')}</button></p>
      )}
      {error && <p className="form-error" role="alert">{error}</p>}
      <div className="or-divider" role="separator"><span>{t('ou avec ton numéro')}</span></div>
    </div>
  )
}

/** Enough digits to be worth sending: the server reads the number, whatever its usual form. */
const looksLikeANumber = (raw: string) => raw.replace(/\D/g, '').length >= 8

/** The public site key the server sent with its "a check is required" answer, if that is what this error is. */
function challengeSiteKey(e: ApiError): string {
  if (e.code !== 'CHALLENGE_REQUIRED') return ''
  const key = (e.body as { challenge?: { site_key?: unknown } } | undefined)?.challenge?.site_key
  return typeof key === 'string' ? key : ''
}

function phoneError(e: ApiError, step: 'send' | 'verify'): string {
  if (e.code === 'INVALID_PHONE') return t('Ce numéro n’est pas valide. Écris-le avec l’indicatif du pays, par exemple +243 81 234 5678.')
  if (e.code === 'ACCOUNT_SUSPENDED') return t('Ce compte est suspendu.')
  if (e.status === 429) return step === 'send' ? t('Trop de codes demandés. Réessaie plus tard, ou connecte-toi avec Google.') : t('Trop d’essais. Réessaie plus tard.')
  if (step === 'verify' && e.status === 401) return t('Code incorrect ou expiré. Vérifie-le, ou demande un nouveau code.')
  return errorText(e)
}

/** When the screen asks whether the code's message arrived (milliseconds after the request). */
const STATUS_CHECKS = [3_000, 8_000, 15_000, 30_000, 60_000]

/** What WhatsApp reports of the code's message: only a report from WhatsApp is shown as delivered or failed. */
function useDelivery(requestId: string): DeliveryStatus {
  const [seen, setSeen] = useState<{ id: string; status: DeliveryStatus }>({ id: '', status: 'unknown' })
  useEffect(() => {
    if (!requestId) return
    let done = false
    const timers = STATUS_CHECKS.map((after) => setTimeout(() => {
      if (done) return
      authApi.codeStatus(requestId).then((status) => {
        if (done) return
        setSeen({ id: requestId, status })
        if (status === 'delivered' || status === 'read' || status === 'failed') done = true
      }, () => { /* the code can still be typed */ })
    }, after))
    return () => { done = true; timers.forEach(clearTimeout) }
  }, [requestId])
  return seen.id === requestId ? seen.status : 'unknown'
}

function DeliveryNote({ status }: { status: DeliveryStatus }) {
  if (status === 'failed') return <p className="form-error" role="alert">{t('WhatsApp n’a pas pu remettre le code à ce numéro. Vérifie qu’il utilise WhatsApp, renvoie le code, ou connecte-toi avec Google.')}</p>
  if (status === 'delivered' || status === 'read') return <p className="muted-line" role="status">{t('Code remis sur WhatsApp.')}</p>
  return null
}

/** The thread a destination belongs to, if it is one. */
const threadOf = (path: string) => /^\/c\/([^/?#]+)/.exec(path)?.[1] ?? /^\/voice\?(?:.*&)?c=([^&#]+)/.exec(path)?.[1] ?? ''

export function Login() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const { user, completeSignIn } = useSession()
  const returnTo = safeReturnTo(params.get('returnTo'))
  // A code asked for before the page was loaded again (going to WhatsApp to read it) is still entered here.
  const [kept] = useState(pendingCode)
  const [phone, setPhone] = useState(kept?.phone ?? '')
  const [code, setCode] = useState('')
  const [requestId, setRequestId] = useState(kept?.requestId ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const mobile = useMobile()
  const [byPhone, setByPhone] = useState(false)
  const delivery = useDelivery(requestId)

  useEffect(() => { document.title = `${t('Connexion')} — Trezutil` }, [])
  // Signing in from a conversation keeps it, even one started on an earlier visit.
  useEffect(() => { keepForSignIn(threadOf(returnTo)) }, [returnTo])
  // The one place that leaves this screen, whichever way the person signed in.
  useEffect(() => {
    if (!user) return
    keepPendingCode(null)
    navigate(returnTo, { replace: true })
  }, [user, navigate, returnTo])

  // After several code requests from one address the server asks for a check: the widget appears, and the request
  // goes out again by itself once it is solved.
  const [challengeKey, setChallengeKey] = useState('')
  const trap = useRef('')
  const send = async (challengeToken?: string) => {
    if (!looksLikeANumber(phone)) return
    setBusy(true); setError('')
    try {
      const challenge = await authApi.requestCode(phone.trim(), { challengeToken, trap: trap.current })
      setChallengeKey('')
      const number = challenge.phone || phone.trim()
      setRequestId(challenge.request_id)
      setPhone(number)
      setCode('')
      keepPendingCode({ requestId: challenge.request_id, phone: number, expiresAt: challenge.expires_at })
    } catch (err) {
      const e = toApiError(err)
      const key = challengeSiteKey(e)
      if (key) { setChallengeKey(key); setError(t('Un dernier contrôle : confirme que tu n’es pas un robot.')) } else setError(phoneError(e, 'send'))
    } finally { setBusy(false) }
  }
  const request = (e: FormEvent) => { e.preventDefault(); void send() }
  const verify = async (e: FormEvent) => {
    e.preventDefault()
    if (code.trim().length < 4) return
    setBusy(true); setError('')
    try {
      completeSignIn(await authApi.verifyCode(requestId, code.trim()))
    } catch (err) { setError(phoneError(toApiError(err), 'verify')) } finally { setBusy(false) }
  }
  const restart = () => { setRequestId(''); setCode(''); setError(''); keepPendingCode(null) }
  const sentTo = t('Code demandé pour le {phone}. Il arrive sur WhatsApp et expire dans quelques minutes.', { phone })

  if (mobile) {
    const leave = () => {
      // Closing goes back to where the person came from, not to a blank start.
      if (!requestId && !byPhone) { navigate(returnTo); return }
      restart(); setByPhone(false)
    }
    return (
      <div className="mx-auth">
        <button type="button" className="mx-auth-close" onClick={leave} aria-label={t('Fermer')}><MIcon name="close" /></button>
        <div className="mx-auth-content">
          <Logo />
          <Trezy pose="accueil" size={128} />
          <h1>{requestId ? t('Saisis le code reçu') : t('Bienvenue sur Trezutil')}</h1>
          <p>{requestId ? sentTo : t('Votre assistant pour acheter, vendre et faire réaliser simplement.')}</p>
          {!requestId && !byPhone && (
            <>
              <GoogleSignIn onSignedIn={completeSignIn} />
              <button type="button" className="mx-phone-btn" onClick={() => setByPhone(true)}><MIcon name="phone" size={19} />{t('Continuer avec un numéro')}</button>
            </>
          )}
          {!requestId && byPhone && (
            <form onSubmit={request}>
              <input type="tel" inputMode="tel" autoComplete="tel" aria-label={t('Numéro de téléphone')} placeholder="+243 81 234 5678" value={phone} onChange={(e) => setPhone(e.target.value)} required autoFocus />
              <Honeypot onChange={(v) => { trap.current = v }} />
              {error && <p className="form-error" role="alert">{error}</p>}
              {challengeKey && <TurnstileBox siteKey={challengeKey} onToken={(token) => void send(token)} />}
              <button type="submit" className="mx-phone-btn" disabled={busy || !looksLikeANumber(phone)}>{busy ? t('Envoi…') : t('Recevoir le code')}</button>
              <small>{t('Le code arrive sur WhatsApp.')}</small>
            </form>
          )}
          {requestId && (
            <form onSubmit={(e) => void verify(e)}>
              <input inputMode="numeric" autoComplete="one-time-code" aria-label={t('Code de connexion')} placeholder="••••••" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 8))} required autoFocus />
              <DeliveryNote status={delivery} />
              {error && <p className="form-error" role="alert">{error}</p>}
              <button type="submit" className="mx-phone-btn" disabled={busy || code.length < 4}>{busy ? t('Vérification…') : t('Se connecter')}</button>
              <button type="button" className="link-btn" disabled={busy} onClick={() => void send()}>{t('Renvoyer le code')}</button>
            </form>
          )}
          <small className="mx-legal">{LEGAL.reviewed ? t('En continuant, tu acceptes les ') : t('Consulte les ')}<Link to="/legal/conditions">{t('conditions d’utilisation')}</Link> {t('et la')} <Link to="/legal/confidentialite">{t('politique de confidentialité')}</Link>.</small>
        </div>
      </div>
    )
  }

  return (
    <div className="onboarding-page">
      <div className="onboarding-brand"><Link to="/" aria-label={t('Retour à Trezutil')}><Logo /></Link><small>{t('Connexion')}</small><LanguageToggle /></div>
      <div className="onboarding-card login-card">
        {!requestId ? (
          <form onSubmit={request}>
            <p className="eyebrow">{t('BIENVENUE')}</p>
            <h1>{t('Connecte-toi à Trezutil')}</h1>
            <p>{t('Avec ton compte Google, ou avec ton numéro : tu recevras alors un code de connexion sur WhatsApp. Pas de mot de passe. La première connexion crée ton compte.')}</p>
            <GoogleSignIn onSignedIn={completeSignIn} />
            <div className="form-grid single">
              <label>{t('Numéro de téléphone')}<input type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+243 81 234 5678" required autoFocus /></label>
            </div>
            <Honeypot onChange={(v) => { trap.current = v }} />
            {error && <p className="form-error" role="alert">{error}</p>}
            {challengeKey && <TurnstileBox siteKey={challengeKey} onToken={(token) => void send(token)} />}
            <div className="onboarding-actions">
              <Link className="secondary-btn" to={returnTo}>{t('Continuer sans compte')}</Link>
              <button type="submit" className="primary-btn" disabled={busy || !looksLikeANumber(phone)}>{busy ? t('Envoi…') : t('Recevoir le code')} <Icon name="arrow" size={15} /></button>
            </div>
          </form>
        ) : (
          <form onSubmit={(e) => void verify(e)}>
            <p className="eyebrow">{t('VÉRIFICATION')}</p>
            <h1>{t('Saisis le code reçu')}</h1>
            <p>{sentTo}</p>
            <div className="form-grid single">
              <label>{t('Code de connexion')}<input inputMode="numeric" autoComplete="one-time-code" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 8))} required autoFocus /></label>
            </div>
            <DeliveryNote status={delivery} />
            {error && <p className="form-error" role="alert">{error}</p>}
            <button type="button" className="link-btn" disabled={busy} onClick={() => void send()}>{t('Renvoyer le code')}</button>
            <div className="onboarding-actions">
              <button type="button" className="secondary-btn" onClick={restart}>{t('Changer de numéro')}</button>
              <button type="submit" className="primary-btn" disabled={busy || code.length < 4}>{busy ? t('Vérification…') : t('Se connecter')} <Icon name="arrow" size={15} /></button>
            </div>
          </form>
        )}
      </div>
      <p className="login-note"><Icon name="shield" size={14} />{t('Rien n’est commandé, réservé ou payé sans ta confirmation explicite.')}</p>
      <p className="login-legal">
        {LEGAL.reviewed ? t('En continuant, tu acceptes les ') : t('Consulte les ')}
        <Link to="/legal/conditions">{t('conditions d’utilisation')}</Link> {t('et la')} <Link to="/legal/confidentialite">{t('politique de confidentialité')}</Link>.
      </p>
    </div>
  )
}
