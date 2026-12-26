import { useEffect, useRef, useState } from 'react'
import { api, API_URL, clearSession, getSession, saveSession } from './api.js'

const GOOGLE_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID

const STATUSES = ['available', 'in_use', 'out_of_service']
const STATUS_LABELS = { available: 'Available', in_use: 'In use', out_of_service: 'Out of service' }

// 350 -> "€3.50"
const formatPrice = (cents) => (cents / 100).toLocaleString(undefined, { style: 'currency', currency: 'EUR' })

// 90 -> "1 min 30 s", 2700 -> "45 min", 5400 -> "1 h 30 min"
function formatDuration(seconds) {
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = seconds % 60
  return [h && `${h} h`, m && `${m} min`, s && `${s} s`].filter(Boolean).join(' ') || '0 s'
}

export default function App() {
  const [theme, setTheme] = useState(document.documentElement.dataset.theme) // already set by index.html before the first paint

  function toggleTheme() {
    const next = theme === 'dark' ? 'light' : 'dark'
    document.documentElement.dataset.theme = next
    localStorage.setItem('washer_theme', next)
    setTheme(next)
  }

  // A scanned QR code opens /?scan=<machine id>: show the customer page instead of the admin UI.
  const scanId = new URLSearchParams(window.location.search).get('scan')
  if (scanId) return <ScanPage machineId={scanId} />
  return <AdminGate theme={theme} onToggleTheme={toggleTheme} />
}

// `light` is for dark backgrounds (the login hero): white square, colored drawing.
function Logo({ size = 28, light = false }) {
  const square = light ? '#fff' : 'var(--primary)'
  const drawing = light ? 'var(--primary)' : '#fff'
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <rect width="32" height="32" rx="8" fill={square} />
      <circle cx="16" cy="18" r="8" fill="none" stroke={drawing} strokeWidth="2.5" />
      <path d="M11.5 18c1.6-1.6 3.2-1.6 4.5 0s3 1.6 4.5 0" fill="none" stroke={drawing} strokeWidth="2" strokeLinecap="round" />
      <circle cx="8.5" cy="8" r="1.5" fill={drawing} />
      <circle cx="13" cy="8" r="1.5" fill={drawing} />
    </svg>
  )
}

function ThemeToggle({ theme, onToggle }) {
  const label = theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'
  return (
    <button className="btn ghost icon" onClick={onToggle} aria-label={label} title={label}>
      {theme === 'dark' ? '☀' : '☾'}
    </button>
  )
}

// Shows the login until we have a session, then the admin UI.
function AdminGate({ theme, onToggleTheme }) {
  const [user, setUser] = useState(getSession()?.user)
  const [resetToken, setResetToken] = useState(new URLSearchParams(window.location.search).get('reset'))
  const [notice, setNotice] = useState('') // success message shown on the login page

  // Leave the reset page and drop the token from the address bar.
  function closeReset(message) {
    window.history.replaceState(null, '', '/')
    setResetToken(null)
    setNotice(message)
  }

  function logout() {
    api.logout().catch(() => {}) // best effort: the token also expires by itself
    clearSession()
    setUser(null)
  }

  if (resetToken) {
    return (
      <AuthLayout theme={theme} onToggleTheme={onToggleTheme}>
        <ResetPassword
          token={resetToken}
          onDone={() => {
            clearSession() // the API has just logged this account out everywhere
            setUser(null)
            closeReset('Password changed. You can now sign in.')
          }}
          onCancel={() => closeReset('')}
        />
      </AuthLayout>
    )
  }
  if (!user) {
    return (
      <AuthLayout theme={theme} onToggleTheme={onToggleTheme}>
        <Login onLogin={setUser} initialNotice={notice} />
      </AuthLayout>
    )
  }
  return <Admin user={user} onLogout={logout} theme={theme} onToggleTheme={onToggleTheme} />
}

// The two-column page around the login and reset password forms.
function AuthLayout({ theme, onToggleTheme, children }) {
  return (
    <div className="auth">
      <section className="auth-hero">
        <div className="brand"><Logo size={36} light /> <span>Washer</span></div>
        <h1>Run your laundromats from one dashboard.</h1>
        <ul>
          <li>See every washer and dryer's status live</li>
          <li>Customers start a machine by scanning a QR code</li>
          <li>Machines free themselves when the cycle ends</li>
        </ul>
      </section>
      <section className="auth-panel">
        <div className="auth-toggle"><ThemeToggle theme={theme} onToggle={onToggleTheme} /></div>
        <div className="auth-card">{children}</div>
      </section>
    </div>
  )
}

const LOGIN_MODES = {
  login: { title: 'Welcome back', subtitle: 'Sign in to manage your laundromats.', submit: 'Sign in' },
  register: { title: 'Create your account', subtitle: 'Sign up to manage your laundromats.', submit: 'Sign up' },
  forgot: { title: 'Forgot your password?', subtitle: 'We email you a link to choose a new one.', submit: 'Send the link' },
}

// Sign in, sign up or ask for a reset link, by email and password or with Google.
function Login({ onLogin, initialNotice }) {
  const buttonRef = useRef(null)
  const [mode, setMode] = useState('login') // a key of LOGIN_MODES
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState(initialNotice)
  const [error, setError] = useState('')

  function signedIn(session) {
    saveSession(session)
    onLogin(session.user)
  }

  function switchMode(next) {
    setMode(next)
    setPassword('')
    setNotice('')
    setError('')
  }

  async function submit(e) {
    e.preventDefault()
    setBusy(true)
    setNotice('')
    setError('')
    try {
      if (mode === 'forgot') {
        await api.forgotPassword(email)
        setNotice('If an account exists for this email, a reset link is on its way.')
      } else {
        const signIn = mode === 'register' ? api.register : api.login
        signedIn(await signIn(email, password))
      }
    } catch (e) {
      setError(e.message)
    }
    setBusy(false)
  }

  // Renders Google's "Sign in with Google" button and trades its ID token for our session.
  useEffect(() => {
    if (!window.google) {
      setError('Could not load Google sign-in. Check your connection.')
      return
    }
    window.google.accounts.id.initialize({
      client_id: GOOGLE_CLIENT_ID,
      callback: async ({ credential }) => {
        try {
          signedIn(await api.loginWithGoogle(credential))
        } catch (e) {
          setError(e.message)
        }
      },
    })
    window.google.accounts.id.renderButton(buttonRef.current, { theme: 'outline', size: 'large', width: 280 })
  }, [])

  const { title, subtitle, submit: submitLabel } = LOGIN_MODES[mode]

  return (
    <>
      <h2>{title}</h2>
      <p className="muted">{subtitle}</p>
      {notice && <p className="notice success">{notice}</p>}

      <form onSubmit={submit}>
        <label className="field">
          <span>Email</span>
          <input type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
        </label>
        {mode !== 'forgot' && (
          <label className="field">
            <span>Password</span>
            <input
              type="password"
              autoComplete={mode === 'register' ? 'new-password' : 'current-password'}
              minLength={mode === 'register' ? 8 : undefined}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
            {mode === 'register' && <small className="hint">At least 8 characters</small>}
          </label>
        )}
        <button className="btn" disabled={busy}>{submitLabel}</button>
      </form>

      {error && <p className="notice error">{error}</p>}

      <div className="auth-links">
        {mode === 'login' && (
          <>
            <button className="link" onClick={() => switchMode('forgot')}>Forgot password?</button>
            <button className="link" onClick={() => switchMode('register')}>Create an account</button>
          </>
        )}
        {mode !== 'login' && <button className="link" onClick={() => switchMode('login')}>Back to sign in</button>}
      </div>

      {/* hidden rather than removed: Google draws its button into this div only once */}
      <div hidden={mode === 'forgot'}>
        {!GOOGLE_CLIENT_ID && <p className="notice error">VITE_GOOGLE_CLIENT_ID is not set.</p>}
        <div ref={buttonRef} className="google-button" />
      </div>
    </>
  )
}

// Opened from the reset email: choose a new password.
function ResetPassword({ token, onDone, onCancel }) {
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(e) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.resetPassword(token, password)
      onDone()
    } catch (e) {
      setError(e.message)
      setBusy(false)
    }
  }

  return (
    <>
      <h2>Choose a new password</h2>
      <form onSubmit={submit}>
        <label className="field">
          <span>New password</span>
          <input type="password" autoComplete="new-password" minLength={8} value={password} onChange={(e) => setPassword(e.target.value)} required autoFocus />
          <small className="hint">At least 8 characters</small>
        </label>
        <button className="btn" disabled={busy}>Change password</button>
      </form>
      {error && <p className="notice error">{error}</p>}
      <div className="auth-links">
        <button className="link" onClick={onCancel}>Back to sign in</button>
      </div>
    </>
  )
}

// 90 -> "01:30", 5400 -> "1:30:00"
function formatClock(seconds) {
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const pad = (n) => String(n).padStart(2, '0')
  return h ? `${h}:${pad(m)}:${pad(seconds % 60)}` : `${pad(m)}:${pad(seconds % 60)}`
}

// Web Push needs HTTPS (or localhost) and, on iPhone, the page to be opened from the home screen.
const canPush = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window

const needsHomeScreen = () =>
  window.isSecureContext && /iPhone|iPad|iPod/.test(navigator.userAgent) && !navigator.standalone

// Asks for permission, subscribes this browser and tells the API which machine it is waiting for.
async function subscribeToPush(machineId, key) {
  if ((await Notification.requestPermission()) !== 'granted') {
    throw new Error('Notifications are blocked: allow them in your browser settings.')
  }
  await navigator.serviceWorker.register('/sw.js')
  const registration = await navigator.serviceWorker.ready
  const subscription = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  const { endpoint, keys } = subscription.toJSON()
  await api.subscribePush(machineId, { endpoint, p256dh: keys.p256dh, auth: keys.auth })
}

// Three short beeps.
function beep(audio) {
  for (let i = 0; i < 3; i++) {
    const tone = audio.createOscillator()
    tone.frequency.value = 880
    tone.connect(audio.destination)
    tone.start(audio.currentTime + i * 0.5)
    tone.stop(audio.currentTime + i * 0.5 + 0.3)
  }
}

// Customer page (opened by scanning a QR code). Everything shown comes from the machine's public
// status, polled every few seconds: a Start button, a countdown while it runs, and "done" at the end.
function ScanPage({ machineId }) {
  const [info, setInfo] = useState(null) // { name, status, seconds_left } from the API
  const [endsAt, setEndsAt] = useState(0) // browser time when the cycle ends (the countdown ticks locally)
  const [total, setTotal] = useState(0) // cycle length in seconds, for the progress bar
  const [wasRunning, setWasRunning] = useState(false) // seen running on this page: so "available" now means done
  const [startedHere, setStartedHere] = useState(false) // only whoever started the cycle is told it is done
  const [now, setNow] = useState(Date.now())
  const [starting, setStarting] = useState(false)
  const [error, setError] = useState('')
  const [options, setOptions] = useState({ push_key: '', sms: false }) // what the API can send
  const [channel, setChannel] = useState('push') // 'push' or 'sms', when both are possible
  const [phone, setPhone] = useState('')
  const [notify, setNotify] = useState('') // '', 'asking', then the channel chosen: 'push' or 'sms'
  const [notifyError, setNotifyError] = useState('') // kept apart: every poll clears `error`
  const audio = useRef(null) // for the alarm

  useEffect(() => {
    api.notificationOptions().then(setOptions).catch(() => {})
  }, [])

  // Browsers only play sound after a tap, so the alarm is prepared by the Start and Notify buttons.
  function unlockAlarm() {
    audio.current ??= new AudioContext()
    audio.current.resume()
  }

  async function notifyMe(via) {
    unlockAlarm()
    setNotify('asking')
    setNotifyError('')
    try {
      if (via === 'sms') await api.subscribeSms(machineId, phone)
      else await subscribeToPush(machineId, options.push_key)
      setNotify(via)
      setStartedHere(true) // asking to be told means the cycle is yours (also after a reload)
    } catch (e) {
      setNotify('')
      setNotifyError(e.message)
    }
  }

  async function refresh() {
    try {
      const s = await api.machineStatus(machineId)
      setInfo(s)
      setError('')
      if (s.status === 'in_use') {
        setWasRunning(true)
        setEndsAt(Date.now() + s.seconds_left * 1000)
        setTotal((t) => t || s.seconds_left)
      }
    } catch (e) {
      setError(e.message)
    }
  }

  async function start() {
    unlockAlarm()
    setStarting(true)
    setError('')
    try {
      await api.startMachine(machineId)
      setStartedHere(true)
      await refresh()
    } catch (e) {
      setError(e.message)
    }
    setStarting(false)
  }

  const done = startedHere && wasRunning && info?.status === 'available'

  useEffect(() => {
    if (done) return // final screen: someone else's next cycle must not show up here
    refresh()
    const poll = setInterval(refresh, 5000)
    const tick = setInterval(() => setNow(Date.now()), 1000)
    document.addEventListener('visibilitychange', refresh) // phone unlocked: resync right away
    return () => {
      clearInterval(poll)
      clearInterval(tick)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [done])

  const left = Math.max(0, Math.ceil((endsAt - now) / 1000))
  const pushPossible = options.push_key !== '' && canPush()
  const via = pushPossible && options.sms ? channel : options.sms ? 'sms' : 'push'

  useEffect(() => {
    if (left === 0 && info?.status === 'in_use') refresh() // the countdown ended: do not wait for the next poll
  }, [left])

  useEffect(() => {
    if (!done) return
    navigator.vibrate?.([300, 150, 300]) // phones that support it
    if (audio.current) beep(audio.current)
    document.title = 'Done! - Washer'
  }, [done])

  return (
    <div className="scan-page">
      <div className="scan-card">
        <div className="brand"><Logo size={32} /> <span>Washer</span></div>

        {!info && !error && <p className="muted">Loading...</p>}

        {done && (
          <>
            <div className="result-icon">✓</div>
            <h2>{info.name} is done</h2>
            <p className="muted">Your cycle is finished. Your laundry is ready.</p>
          </>
        )}

        {info?.status === 'in_use' && (
          <>
            <h2>{info.name} is running</h2>
            <div className="countdown">{formatClock(left)}</div>
            <div className="progress"><div style={{ width: `${total ? 100 - (left / total) * 100 : 0}%` }} /></div>
            {notify === 'push' && <p className="notice success">We'll notify you when it's done. You can close this page.</p>}
            {notify === 'sms' && <p className="notice success">We'll text {phone} when it's done. You can close this page.</p>}
            {(notify === '' || notify === 'asking') && (
              <>
                <p className="muted">
                  {startedHere ? 'Keep this page open: it tells you when the cycle is over.' : 'You can start it when this cycle ends.'}
                </p>
                {/* left is 0 for a machine set in_use by hand: it has no end to announce */}
                {left > 0 && (pushPossible || options.sms) && (
                  <>
                    {pushPossible && options.sms && (
                      <div className="segmented" role="group" aria-label="How to be notified">
                        <button className={via === 'push' ? 'active' : ''} aria-pressed={via === 'push'} onClick={() => setChannel('push')}>
                          Notification
                        </button>
                        <button className={via === 'sms' ? 'active' : ''} aria-pressed={via === 'sms'} onClick={() => setChannel('sms')}>
                          SMS
                        </button>
                      </div>
                    )}
                    <form onSubmit={(e) => { e.preventDefault(); notifyMe(via) }}>
                      {via === 'sms' && (
                        <label className="field">
                          <span>Phone number</span>
                          <input type="tel" autoComplete="tel" placeholder="+33 6 12 34 56 78" value={phone} onChange={(e) => setPhone(e.target.value)} required />
                          <small className="hint">With the country code. Only used for this cycle.</small>
                        </label>
                      )}
                      <button className="btn big" disabled={notify === 'asking'}>
                        {via === 'sms' ? "Text me when it's done" : "Notify me when it's done"}
                      </button>
                    </form>
                  </>
                )}
                {options.push_key && needsHomeScreen() && (
                  <p className="muted">To get a notification on iPhone: tap Share, then "Add to Home Screen", and open Washer from there.</p>
                )}
                {notifyError && <p className="notice error">{notifyError}</p>}
              </>
            )}
          </>
        )}

        {info?.status === 'available' && !done && (
          <>
            <h2>Start {info.name}</h2>
            <p className="muted">Tap the button to start your cycle.</p>
            <button className="btn big" onClick={start} disabled={starting}>
              {starting ? 'Starting...' : 'Start machine'}
            </button>
          </>
        )}

        {info?.status === 'out_of_service' && (
          <>
            <h2>{info.name}</h2>
            <p className="notice error">This machine is out of service.</p>
          </>
        )}

        {error && <p className="notice error">{error}</p>}
      </div>
    </div>
  )
}

const PAGES = [
  { id: 'overview', label: 'Overview', icon: 'M4 4h7v7H4zM13 4h7v4h-7zM13 11h7v9h-7zM4 14h7v6H4z' },
  { id: 'machines', label: 'Machines', icon: 'M5 3h14v18H5zM12 17a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM8 6h.01M11 6h.01' },
  { id: 'history', label: 'History', icon: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2' },
  { id: 'settings', label: 'Settings', icon: 'M4 7h9M17 7h3M15 5v4M4 17h3M11 17h9M9 15v4' },
]

// Not in PAGES: it covers all the laundromats, not the selected one.
const STATS_PAGE = { id: 'stats', label: 'Stats', icon: 'M5 20V10M12 20V4M19 20v-7' }

function Icon({ path }) {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={path} />
    </svg>
  )
}

// The signed-in app: sidebar (laundromat switcher, navigation, account) and the current page.
function Admin({ user, onLogout, theme, onToggleTheme }) {
  const [laundromats, setLaundromats] = useState(null) // null while loading
  const [selected, setSelected] = useState(null) // selected laundromat id
  const [page, setPage] = useState('overview') // an id of PAGES
  const [adding, setAdding] = useState(false) // "New laundromat" dialog open
  const [toast, setToast] = useState(null) // { type: 'success' | 'error', text }

  async function loadLaundromats() {
    const list = await api.listLaundromats()
    setLaundromats(list)
    // Keep the selection if it still exists, else open the first one (at start, or after a delete).
    setSelected((id) => (list.some((l) => l.id === id) ? id : list[0]?.id ?? null))
  }

  // Run an API action, then refresh with `after`, and tell the user how it went.
  async function run(action, after, success) {
    setToast(null)
    try {
      await action()
      await after?.()
      if (success) setToast({ type: 'success', text: success })
    } catch (e) {
      setToast({ type: 'error', text: e.message })
    }
  }

  useEffect(() => {
    run(loadLaundromats)
  }, [])

  // Success messages leave by themselves; errors stay until clicked.
  useEffect(() => {
    if (toast?.type !== 'success') return
    const timer = setTimeout(() => setToast(null), 3000)
    return () => clearTimeout(timer)
  }, [toast])

  function createLaundromat(body) {
    setAdding(false)
    run(async () => setSelected((await api.createLaundromat(body)).id), loadLaundromats, 'Laundromat created')
  }

  const current = laundromats?.find((l) => l.id === selected)
  const userName = user.name || user.email

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand"><Logo /> <span>Washer</span></div>

        <div className="switcher">
          {current && (
            <label className="field">
              <span>Laundromat</span>
              <select value={selected} onChange={(e) => setSelected(Number(e.target.value))}>
                {laundromats.map((l) => (
                  <option key={l.id} value={l.id}>{l.name}</option>
                ))}
              </select>
            </label>
          )}
          <button className="btn secondary small" onClick={() => setAdding(true)}>+ New laundromat</button>
        </div>

        <nav className="nav">
          {[...PAGES, STATS_PAGE].map((p) => (
            <button
              key={p.id}
              className={p.id === page ? 'active' : ''}
              aria-current={p.id === page ? 'page' : undefined}
              onClick={() => setPage(p.id)}
            >
              <Icon path={p.icon} /> {p.label}
            </button>
          ))}
        </nav>

        <div className="account">
          <span className="avatar">{userName[0].toUpperCase()}</span>
          <span className="account-name" title={user.email}>{userName}</span>
          <ThemeToggle theme={theme} onToggle={onToggleTheme} />
          <button className="btn ghost icon" onClick={onLogout} aria-label="Log out" title="Log out">
            <Icon path="M9 4H5v16h4M15 8l4 4-4 4M19 12H9" />
          </button>
        </div>
      </aside>

      <main className="main">
        {laundromats === null && <p className="empty">Loading...</p>}
        {laundromats?.length === 0 && (
          <div className="card empty-state onboarding">
            <Logo size={48} />
            <h2>Welcome to Washer</h2>
            <p className="muted">Three steps to get your first laundromat online.</p>
            <ol>
              <li>Create a laundromat and set its cycle length and price.</li>
              <li>Add its washers and dryers.</li>
              <li>Print each machine's QR code and stick it on the machine.</li>
            </ol>
            <button className="btn" onClick={() => setAdding(true)}>+ New laundromat</button>
          </div>
        )}
        {current && page === 'stats' && <Stats run={run} />}
        {current && page !== 'stats' && (
          <Workspace
            key={current.id}
            laundromat={current}
            page={page}
            onNavigate={setPage}
            run={run}
            reloadLaundromats={loadLaundromats}
          />
        )}
      </main>

      {toast && (
        <div className={`toast ${toast.type}`} role={toast.type === 'error' ? 'alert' : 'status'} onClick={() => setToast(null)}>
          {toast.text}
        </div>
      )}

      {adding && (
        <Modal title="New laundromat" onClose={() => setAdding(false)}>
          <LaundromatForm submitLabel="Create laundromat" onSubmit={createLaundromat} />
        </Modal>
      )}
    </div>
  )
}

// Centered dialog. Closes on Escape or a click on the dark background.
function Modal({ title, onClose, children }) {
  useEffect(() => {
    const onKey = (e) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <div className="overlay" onClick={onClose}>
      <div className="modal" role="dialog" aria-label={title} onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h3>{title}</h3>
          <button className="btn ghost small" onClick={onClose} aria-label="Close">✕</button>
        </div>
        {children}
      </div>
    </div>
  )
}

// Used to create and to edit a laundromat (`initial` is the laundromat being edited).
function LaundromatForm({ initial, submitLabel, onSubmit }) {
  const [form, setForm] = useState({
    name: initial?.name ?? '',
    address: initial?.address ?? '',
    city: initial?.city ?? '',
    cycle_seconds: initial?.cycle_seconds ?? 600,
    price: initial ? initial.price_cents / 100 : '', // euros in the form, cents in the API
  })
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })
  const cycle = Number(form.cycle_seconds)

  function submit(e) {
    e.preventDefault()
    onSubmit({
      name: form.name,
      address: form.address,
      city: form.city,
      cycle_seconds: cycle,
      price_cents: Math.round(Number(form.price || 0) * 100),
    })
  }

  return (
    <form onSubmit={submit}>
      <label className="field">
        <span>Name</span>
        <input placeholder="Laverie Centre" value={form.name} onChange={set('name')} required autoFocus />
      </label>
      <label className="field">
        <span>Address</span>
        <input placeholder="1 rue de la Paix" value={form.address} onChange={set('address')} required />
      </label>
      <label className="field">
        <span>City</span>
        <input placeholder="Lyon" value={form.city} onChange={set('city')} required />
      </label>
      <div className="field-row">
        <label className="field">
          <span>Cycle (seconds)</span>
          <input type="number" min="1" max="86400" step="1" value={form.cycle_seconds} onChange={set('cycle_seconds')} required />
          <small className="hint">{cycle > 0 ? formatDuration(cycle) : ' '}</small>
        </label>
        <label className="field">
          <span>Price per cycle (€)</span>
          <input type="number" min="0" step="0.01" placeholder="0.00" value={form.price} onChange={set('price')} />
        </label>
      </div>
      <button className="btn">{submitLabel}</button>
    </form>
  )
}

// Everything about the selected laundromat: loads its machines and history, and shows the current page.
function Workspace({ laundromat, page, onNavigate, run, reloadLaundromats }) {
  const [machines, setMachines] = useState(null) // null while loading
  const [history, setHistory] = useState(null) // null while loading
  const [adding, setAdding] = useState(false) // "Add machine" dialog open
  const [qrMachine, setQrMachine] = useState(null) // machine whose QR code is shown

  const loadMachines = async () => setMachines(await api.listMachines(laundromat.id))
  const loadHistory = async () => setHistory(await api.listUsages(laundromat.id))

  useEffect(() => {
    run(() => Promise.all([loadMachines(), loadHistory()]))
    // Pick up scans and auto-releases (quiet: a failed poll keeps what is on screen).
    const machineTimer = setInterval(() => loadMachines().catch(() => {}), 2000)
    const historyTimer = setInterval(() => loadHistory().catch(() => {}), 5000)
    return () => {
      clearInterval(machineTimer)
      clearInterval(historyTimer)
    }
  }, [])

  const title = PAGES.find((p) => p.id === page).label

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{title}</h1>
          <p className="muted">{laundromat.name} · {laundromat.address}, {laundromat.city}</p>
        </div>
        {(page === 'overview' || page === 'machines') && (
          <button className="btn" onClick={() => setAdding(true)}>+ Add machine</button>
        )}
      </header>

      {page === 'overview' && (
        <Overview machines={machines} history={history} onNavigate={onNavigate} onAdd={() => setAdding(true)} />
      )}
      {page === 'machines' && (
        <Machines machines={machines} run={run} reload={loadMachines} onAdd={() => setAdding(true)} onShowQr={setQrMachine} />
      )}
      {page === 'history' && <History history={history} />}
      {page === 'settings' && <Settings laundromat={laundromat} run={run} reloadLaundromats={reloadLaundromats} />}

      {adding && (
        <Modal title="Add machine" onClose={() => setAdding(false)}>
          <MachineForm
            onCreate={(body) => {
              setAdding(false)
              run(() => api.createMachine(laundromat.id, body), loadMachines, `Machine ${body.name} added`)
            }}
          />
        </Modal>
      )}

      {qrMachine && (
        <Modal title={`QR code: ${qrMachine.name}`} onClose={() => setQrMachine(null)}>
          <div className="qr-label">
            <strong>{qrMachine.name}</strong>
            <img src={`${API_URL}/machines/${qrMachine.id}/qr.png`} alt={`QR code of ${qrMachine.name}`} width="256" height="256" />
            <span>Scan to start · {laundromat.name}</span>
          </div>
          <p className="muted qr-help">Stick it on the machine. Customers scan it to start a cycle.</p>
          <div className="modal-actions">
            <button className="btn" onClick={() => window.print()}>Print label</button>
          </div>
        </Modal>
      )}
    </>
  )
}

function StatCard({ label, value, detail, tone, children }) {
  return (
    <div className="card stat">
      <span className="stat-label">{tone && <span className={`dot ${tone}`} />}{label}</span>
      <span className="stat-number">{value}</span>
      {children}
      <span className="stat-detail">{detail}</span>
    </div>
  )
}

const formatDateTime = (date) => new Date(date).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })

// The dashboard home: key figures, activity of the day and the live state of every machine.
function Overview({ machines, history, onNavigate, onAdd }) {
  if (!machines || !history) return <p className="empty">Loading...</p>

  if (machines.length === 0) {
    return (
      <div className="card empty-state">
        <h3>No machines yet</h3>
        <p className="muted">Add your first washer or dryer to start tracking it.</p>
        <button className="btn" onClick={onAdd}>+ Add machine</button>
      </div>
    )
  }

  const count = (status) => machines.filter((m) => m.status === status).length
  const inUse = count('in_use')
  const outOfService = count('out_of_service')
  const working = machines.length - outOfService
  const occupancy = working ? Math.round((inUse / working) * 100) : 0

  return (
    <>
      <div className="stats">
        <StatCard label="Revenue, last 24 h" value={formatPrice(history.revenue_24h_cents)} detail="Estimated from cycle prices" />
        <StatCard label="Cycles, last 24 h" value={history.cycles_24h} detail="Started by QR scan" />
        <StatCard label="Occupancy now" value={`${occupancy}%`} detail={`${inUse} of ${working} working machines in use`}>
          <div className="meter"><div style={{ width: `${occupancy}%` }} /></div>
        </StatCard>
        <StatCard
          label="Out of service"
          tone={outOfService ? 'out_of_service' : 'available'}
          value={outOfService}
          detail={outOfService ? 'Needs your attention' : 'All machines working'}
        />
      </div>

      <div className="columns">
        <section className="card panel">
          <h2>Cycles per hour, last 24 h</h2>
          <HourlyChart usages={history.usages} />
        </section>

        <section className="card panel">
          <div className="panel-head">
            <h2>Recent activity</h2>
            <button className="link" onClick={() => onNavigate('history')}>View all</button>
          </div>
          {history.usages.length === 0 && <p className="muted">No cycles yet. Scans show up here.</p>}
          <ul className="activity">
            {history.usages.slice(0, 5).map((u) => (
              <li key={u.id}>
                <span><strong>{u.machine_name}</strong> started<small>{formatDateTime(u.started_at)}</small></span>
                <span>{formatPrice(u.price_cents)}</span>
              </li>
            ))}
          </ul>
        </section>
      </div>

      <section className="card panel">
        <div className="panel-head">
          <h2>Live status</h2>
          <button className="link" onClick={() => onNavigate('machines')}>Manage machines</button>
        </div>
        <div className="floor">
          {machines.map((m) => <MachineTile key={m.id} machine={m} />)}
        </div>
      </section>
    </>
  )
}

function MachineTile({ machine }) {
  // in_use_until is only set for cycles started by a scan.
  const left = machine.in_use_until ? Math.ceil((new Date(machine.in_use_until) - Date.now()) / 1000) : 0
  return (
    <div className={`tile ${machine.status}`}>
      <strong>{machine.name}</strong>
      <small><span className="capitalize">{machine.type}</span>{machine.capacity_kg ? ` · ${machine.capacity_kg} kg` : ''}</small>
      <span className={`status-pill ${machine.status}`}>
        {STATUS_LABELS[machine.status]}
        {machine.status === 'in_use' && left > 0 && ` · ${formatClock(left)}`}
      </span>
    </div>
  )
}

// One bar per clock hour, the current hour last. Built from the latest usages the API returns.
function HourlyChart({ usages }) {
  const HOUR = 3600 * 1000
  const thisHour = new Date().setMinutes(0, 0, 0)
  const hours = Array.from({ length: 24 }, (_, i) => {
    const start = thisHour - (23 - i) * HOUR
    const n = usages.filter((u) => {
      const t = new Date(u.started_at).getTime()
      return t >= start && t < start + HOUR
    }).length
    return { start, n, label: `${new Date(start).getHours()}h` }
  })
  const max = Math.max(4, ...hours.map((h) => h.n))
  // The API returns at most 100 usages: say so when older cycles of the day are missing from the chart.
  const truncated = usages.length === 100 && new Date(usages[99].started_at) > hours[0].start

  return (
    <>
      <div className="chart">
        <div className="chart-scale"><span>{max}</span><span>0</span></div>
        <div className="chart-bars">
          {hours.map((h) => (
            <div key={h.start} className="chart-column" tabIndex="0" aria-label={`${h.label}: ${h.n} cycles`}>
              <div className="chart-bar" style={{ height: `${(h.n / max) * 100}%` }} />
              <span className="chart-tooltip">{h.label} · {h.n} {h.n === 1 ? 'cycle' : 'cycles'}</span>
            </div>
          ))}
        </div>
      </div>
      <div className="chart-axis">
        {[0, 6, 12, 18, 23].map((i) => <span key={i}>{hours[i].label}</span>)}
      </div>
      {truncated && <p className="hint">Only the 100 latest cycles are plotted.</p>}
    </>
  )
}

const PERIODS = [7, 30, 90] // days

// What the daily chart can show.
const METRICS = {
  cycles: { label: 'Cycles', key: 'cycles', format: (n) => String(n) },
  revenue: { label: 'Revenue', key: 'revenue_cents', format: formatPrice },
}

// "2026-12-23" -> "23 Dec"
const formatDay = (date) => new Date(`${date}T00:00`).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })

// Figures over all the user's laundromats. Definitions: docs/STATS.md.
function Stats({ run }) {
  const [days, setDays] = useState(7)
  const [metric, setMetric] = useState('cycles') // a key of METRICS
  const [stats, setStats] = useState(null) // null while loading

  useEffect(() => {
    let stale = false // an answer for a period no longer selected is ignored
    const load = async () => {
      const s = await api.stats(days)
      if (!stale) setStats(s)
    }
    run(load)
    const timer = setInterval(() => load().catch(() => {}), 10000)
    return () => {
      stale = true
      clearInterval(timer)
    }
  }, [days])

  if (!stats) return <p className="empty">Loading...</p>

  const { machines } = stats
  const total = machines.available + machines.in_use + machines.out_of_service
  const perDay = (stats.cycles / stats.days).toLocaleString(undefined, { maximumFractionDigits: 1 })

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{STATS_PAGE.label}</h1>
          <p className="muted">Last {stats.days} days, today included</p>
        </div>
        <div className="segmented" role="group" aria-label="Period">
          {PERIODS.map((p) => (
            <button key={p} className={p === days ? 'active' : ''} aria-pressed={p === days} onClick={() => setDays(p)}>
              {p} days
            </button>
          ))}
        </div>
      </header>

      <div className="stats">
        <StatCard label="Revenue" value={formatPrice(stats.revenue_cents)} detail="Estimated from cycle prices" />
        <StatCard label="Cycles" value={stats.cycles} detail={`${perDay} per day on average`} />
        <StatCard label="Machines in use now" value={machines.in_use} detail={`Out of ${total} machines`} />
        <StatCard
          label="Out of service now"
          tone={machines.out_of_service ? 'out_of_service' : 'available'}
          value={machines.out_of_service}
          detail={machines.out_of_service ? 'Needs your attention' : 'All machines working'}
        />
      </div>

      <section className="card panel">
        <div className="panel-head">
          <h2>{METRICS[metric].label} per day</h2>
          <div className="segmented" role="group" aria-label="Metric">
            {Object.entries(METRICS).map(([key, m]) => (
              <button key={key} className={key === metric ? 'active' : ''} aria-pressed={key === metric} onClick={() => setMetric(key)}>
                {m.label}
              </button>
            ))}
          </div>
        </div>
        <DailyChart daily={stats.daily} metric={METRICS[metric]} />
      </section>

      <div className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th>Laundromat</th><th>Cycles</th><th>Revenue</th><th>In use now</th><th>Out of service</th></tr>
            </thead>
            <tbody>
              {stats.laundromats.map((l) => (
                <tr key={l.id}>
                  <td><strong>{l.name}</strong></td>
                  <td>{l.cycles}</td>
                  <td>{formatPrice(l.revenue_cents)}</td>
                  <td>{l.in_use} / {l.machines}</td>
                  <td>{l.out_of_service}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </>
  )
}

// One bar per day, like HourlyChart, plus the same values as a table.
function DailyChart({ daily, metric }) {
  const max = Math.max(1, ...daily.map((d) => d[metric.key]))

  return (
    <>
      <div className="chart">
        <div className="chart-scale"><span>{metric.format(max)}</span><span>0</span></div>
        <div className="chart-bars">
          {daily.map((d) => {
            const text = `${formatDay(d.date)} · ${metric.format(d[metric.key])}`
            return (
              <div key={d.date} className="chart-column" tabIndex="0" aria-label={text}>
                <div className="chart-bar" style={{ height: `${(d[metric.key] / max) * 100}%` }} />
                <span className="chart-tooltip">{text}</span>
              </div>
            )
          })}
        </div>
      </div>
      <div className="chart-axis">
        <span>{formatDay(daily[0].date)}</span>
        <span>{formatDay(daily[daily.length - 1].date)}</span>
      </div>

      <details>
        <summary>Show as table</summary>
        <div className="table-wrap chart-table">
          <table>
            <thead><tr><th>Day</th><th>{metric.label}</th></tr></thead>
            <tbody>
              {daily.map((d) => (
                <tr key={d.date}><td>{formatDay(d.date)}</td><td>{metric.format(d[metric.key])}</td></tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </>
  )
}

// The machine list: search, filter by status, edit, change status and print QR codes.
function Machines({ machines, run, reload, onAdd, onShowQr }) {
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('') // '' = all statuses
  const [editingId, setEditingId] = useState(null) // machine being edited

  const all = machines ?? []
  const visible = all.filter(
    (m) => (!filter || m.status === filter) && m.name.toLowerCase().includes(search.trim().toLowerCase())
  )
  const filters = [
    { status: '', label: 'All', n: all.length },
    ...STATUSES.map((s) => ({ status: s, label: STATUS_LABELS[s], n: all.filter((m) => m.status === s).length })),
  ]

  return (
    <div className="card">
      <div className="toolbar">
        <div className="segmented">
          {filters.map((f) => (
            <button key={f.status} className={f.status === filter ? 'active' : ''} aria-pressed={f.status === filter} onClick={() => setFilter(f.status)}>
              {f.label} <span>{f.n}</span>
            </button>
          ))}
        </div>
        <input type="search" placeholder="Search machines" aria-label="Search machines" value={search} onChange={(e) => setSearch(e.target.value)} />
      </div>

      <div className="table-wrap">
        <table>
          <thead>
            <tr><th>Name</th><th>Type</th><th>Capacity</th><th>Status</th><th>Updated</th><th></th></tr>
          </thead>
          <tbody>
            {visible.map((m) =>
              m.id === editingId ? (
                <EditRow
                  key={m.id}
                  machine={m}
                  onCancel={() => setEditingId(null)}
                  onSave={(body) =>
                    run(async () => {
                      await api.updateMachine(m.id, body)
                      setEditingId(null)
                    }, reload, 'Machine saved')
                  }
                />
              ) : (
                <tr key={m.id}>
                  <td><strong>{m.name}</strong></td>
                  <td className="capitalize">{m.type}</td>
                  <td>{m.capacity_kg ? `${m.capacity_kg} kg` : '-'}</td>
                  <td>
                    <select
                      className={`status-select ${m.status}`}
                      aria-label={`Status of ${m.name}`}
                      value={m.status}
                      onChange={(e) => run(() => api.setStatus(m.id, e.target.value), reload, `${m.name} updated`)}
                    >
                      {STATUSES.map((s) => (
                        <option key={s} value={s}>{STATUS_LABELS[s]}</option>
                      ))}
                    </select>
                  </td>
                  <td className="muted">{formatDateTime(m.status_updated_at)}</td>
                  <td className="actions">
                    <button className="btn secondary small" onClick={() => onShowQr(m)}>QR code</button>
                    <button className="btn secondary small" onClick={() => setEditingId(m.id)}>Edit</button>
                  </td>
                </tr>
              )
            )}
          </tbody>
        </table>
      </div>
      {machines === null && <p className="empty">Loading...</p>}
      {machines && all.length === 0 && (
        <div className="empty-state">
          <h3>No machines yet</h3>
          <p className="muted">Add your first washer or dryer to start tracking it.</p>
          <button className="btn" onClick={onAdd}>+ Add machine</button>
        </div>
      )}
      {all.length > 0 && visible.length === 0 && <p className="empty">No machine matches.</p>}
    </div>
  )
}

// Usage history: every cycle started by a QR scan, newest first.
function History({ history }) {
  return (
    <div className="card">
      <div className="table-wrap">
        <table>
          <thead>
            <tr><th>Started</th><th>Machine</th><th>Duration</th><th>Price</th></tr>
          </thead>
          <tbody>
            {history?.usages.map((u) => (
              <tr key={u.id}>
                <td className="muted">{formatDateTime(u.started_at)}</td>
                <td><strong>{u.machine_name}</strong></td>
                <td>{formatDuration(u.duration_seconds)}</td>
                <td>{formatPrice(u.price_cents)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {history === null && <p className="empty">Loading...</p>}
      {history?.usages.length === 0 && (
        <div className="empty-state">
          <h3>No cycles yet</h3>
          <p className="muted">Each time a customer scans a machine's QR code and starts it, it shows up here.</p>
        </div>
      )}
    </div>
  )
}

// Laundromat details and pricing, plus deletion.
function Settings({ laundromat, run, reloadLaundromats }) {
  const [deleting, setDeleting] = useState(false) // delete confirmation open

  function save(body) {
    run(() => api.updateLaundromat(laundromat.id, body), reloadLaundromats, 'Settings saved')
  }

  function remove() {
    setDeleting(false)
    run(() => api.deleteLaundromat(laundromat.id), reloadLaundromats, 'Laundromat deleted')
  }

  return (
    <div className="settings">
      <section className="card panel">
        <h2>Details and pricing</h2>
        <LaundromatForm initial={laundromat} submitLabel="Save changes" onSubmit={save} />
      </section>

      <section className="card panel danger-zone">
        <h2>Delete this laundromat</h2>
        <p className="muted">Its machines and usage history are deleted too. This cannot be undone.</p>
        <button className="btn secondary danger-text" onClick={() => setDeleting(true)}>Delete laundromat</button>
      </section>

      {deleting && (
        <Modal title="Delete laundromat" onClose={() => setDeleting(false)}>
          <p>
            Delete <strong>{laundromat.name}</strong>? Its machines and usage history are deleted too.
            This cannot be undone.
          </p>
          <div className="modal-actions">
            <button className="btn secondary" onClick={() => setDeleting(false)}>Cancel</button>
            <button className="btn danger" onClick={remove}>Delete</button>
          </div>
        </Modal>
      )}
    </div>
  )
}

// A table row with inputs to edit a machine's name, type and capacity (status has its own dropdown).
function EditRow({ machine, onSave, onCancel }) {
  const [form, setForm] = useState({
    name: machine.name,
    type: machine.type,
    capacity_kg: machine.capacity_kg ?? '',
  })
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  function save() {
    onSave({
      name: form.name,
      type: form.type,
      capacity_kg: form.capacity_kg ? Number(form.capacity_kg) : null,
    })
  }

  return (
    <tr className="editing">
      <td><input value={form.name} onChange={set('name')} required autoFocus /></td>
      <td>
        <select value={form.type} onChange={set('type')}>
          <option value="washer">Washer</option>
          <option value="dryer">Dryer</option>
        </select>
      </td>
      <td><input type="number" min="1" placeholder="kg" value={form.capacity_kg} onChange={set('capacity_kg')} /></td>
      <td colSpan="2"><span className={`status-pill ${machine.status}`}>{STATUS_LABELS[machine.status]}</span></td>
      <td className="actions">
        <button className="btn small" onClick={save}>Save</button>
        <button className="btn secondary small" onClick={onCancel}>Cancel</button>
      </td>
    </tr>
  )
}

function MachineForm({ onCreate }) {
  const [form, setForm] = useState({ name: '', type: 'washer', capacity_kg: '' })
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  function submit(e) {
    e.preventDefault()
    onCreate({
      name: form.name,
      type: form.type,
      capacity_kg: form.capacity_kg ? Number(form.capacity_kg) : null,
    })
  }

  return (
    <form onSubmit={submit}>
      <label className="field">
        <span>Name</span>
        <input placeholder="W1" value={form.name} onChange={set('name')} required autoFocus />
      </label>
      <label className="field">
        <span>Type</span>
        <select value={form.type} onChange={set('type')}>
          <option value="washer">Washer</option>
          <option value="dryer">Dryer</option>
        </select>
      </label>
      <label className="field">
        <span>Capacity (kg, optional)</span>
        <input type="number" min="1" placeholder="8" value={form.capacity_kg} onChange={set('capacity_kg')} />
      </label>
      <button className="btn">Add machine</button>
    </form>
  )
}
