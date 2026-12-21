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

// Shows the Google login until we have a session, then the admin UI.
function AdminGate({ theme, onToggleTheme }) {
  const [user, setUser] = useState(getSession()?.user)

  function logout() {
    api.logout().catch(() => {}) // best effort: the token also expires by itself
    clearSession()
    setUser(null)
  }

  if (!user) return <Login onLogin={setUser} theme={theme} onToggleTheme={onToggleTheme} />
  return <Admin user={user} onLogout={logout} theme={theme} onToggleTheme={onToggleTheme} />
}

// Renders Google's "Sign in with Google" button and trades its ID token for our session.
function Login({ onLogin, theme, onToggleTheme }) {
  const buttonRef = useRef(null)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!window.google) {
      setError('Could not load Google sign-in. Check your connection.')
      return
    }
    window.google.accounts.id.initialize({
      client_id: GOOGLE_CLIENT_ID,
      callback: async ({ credential }) => {
        try {
          const session = await api.loginWithGoogle(credential)
          saveSession(session)
          onLogin(session.user)
        } catch (e) {
          setError(e.message)
        }
      },
    })
    window.google.accounts.id.renderButton(buttonRef.current, { theme: 'outline', size: 'large', width: 280 })
  }, [])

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
        <div className="auth-card">
          <h2>Welcome back</h2>
          <p className="muted">Sign in to manage your laundromats.</p>
          {!GOOGLE_CLIENT_ID && <p className="notice error">VITE_GOOGLE_CLIENT_ID is not set.</p>}
          <div ref={buttonRef} className="google-button" />
          {error && <p className="notice error">{error}</p>}
        </div>
      </section>
    </div>
  )
}

// 90 -> "01:30", 5400 -> "1:30:00"
function formatClock(seconds) {
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const pad = (n) => String(n).padStart(2, '0')
  return h ? `${h}:${pad(m)}:${pad(seconds % 60)}` : `${pad(m)}:${pad(seconds % 60)}`
}

// Customer page (opened by scanning a QR code). Everything shown comes from the machine's public
// status, polled every few seconds: a Start button, a countdown while it runs, and "done" at the end.
function ScanPage({ machineId }) {
  const [info, setInfo] = useState(null) // { name, status, seconds_left } from the API
  const [endsAt, setEndsAt] = useState(0) // browser time when the cycle ends (the countdown ticks locally)
  const [total, setTotal] = useState(0) // cycle length in seconds, for the progress bar
  const [wasRunning, setWasRunning] = useState(false) // seen running on this page: so "available" now means done
  const [now, setNow] = useState(Date.now())
  const [starting, setStarting] = useState(false)
  const [error, setError] = useState('')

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
    setStarting(true)
    setError('')
    try {
      await api.startMachine(machineId)
      await refresh()
    } catch (e) {
      setError(e.message)
    }
    setStarting(false)
  }

  useEffect(() => {
    refresh()
    const poll = setInterval(refresh, 5000)
    const tick = setInterval(() => setNow(Date.now()), 1000)
    document.addEventListener('visibilitychange', refresh) // phone unlocked: resync right away
    return () => {
      clearInterval(poll)
      clearInterval(tick)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [])

  const left = Math.max(0, Math.ceil((endsAt - now) / 1000))
  const done = wasRunning && info?.status === 'available'

  useEffect(() => {
    if (left === 0 && info?.status === 'in_use') refresh() // the countdown ended: do not wait for the next poll
  }, [left])

  useEffect(() => {
    if (!done) return
    navigator.vibrate?.([300, 150, 300]) // phones that support it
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
            <p className="muted">Keep this page open: it tells you when the cycle is over.</p>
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

function Admin({ user, onLogout, theme, onToggleTheme }) {
  const [laundromats, setLaundromats] = useState(null) // null while loading
  const [selected, setSelected] = useState(null) // selected laundromat id
  const [adding, setAdding] = useState(false) // "New laundromat" dialog open
  const [editing, setEditing] = useState(false) // "Edit laundromat" dialog open (for the selected one)
  const [deleting, setDeleting] = useState(false) // delete confirmation open
  const [error, setError] = useState('')

  async function loadLaundromats() {
    try {
      const list = await api.listLaundromats()
      setLaundromats(list)
      setSelected((id) => id ?? list[0]?.id ?? null) // open the first one by default
    } catch (e) {
      setError(e.message)
    }
  }

  useEffect(() => {
    loadLaundromats()
  }, [])

  // Run an API action, show any error, then refresh with `after`.
  async function run(action, after) {
    setError('')
    try {
      await action()
      await after?.()
    } catch (e) {
      setError(e.message)
    }
  }

  function createLaundromat(body) {
    setAdding(false)
    run(async () => setSelected((await api.createLaundromat(body)).id), loadLaundromats)
  }

  function updateLaundromat(body) {
    setEditing(false)
    run(() => api.updateLaundromat(selected, body), loadLaundromats)
  }

  function deleteLaundromat() {
    setDeleting(false)
    run(async () => {
      await api.deleteLaundromat(selected)
      setSelected(null) // loadLaundromats then opens the first one left, if any
    }, loadLaundromats)
  }

  const current = laundromats?.find((l) => l.id === selected)
  const userName = user.name || user.email

  return (
    <div className="shell">
      <header className="topbar">
        <div className="brand"><Logo /> <span>Washer</span></div>
        <div className="user">
          <ThemeToggle theme={theme} onToggle={onToggleTheme} />
          <span className="avatar">{userName[0].toUpperCase()}</span>
          <span className="user-name">{userName}</span>
          <button className="btn ghost" onClick={onLogout}>Log out</button>
        </div>
      </header>

      {error && (
        <div className="toast" role="alert" onClick={() => setError('')}>
          {error}
          <small>click to dismiss</small>
        </div>
      )}

      <div className="content">
        <aside className="sidebar">
          <div className="side-head">
            <h2>Laundromats</h2>
            <button className="btn small" onClick={() => setAdding(true)}>+ New</button>
          </div>
          {laundromats === null && <p className="muted">Loading...</p>}
          <ul className="list">
            {laundromats?.map((l) => (
              <li key={l.id} className={l.id === selected ? 'active' : ''} onClick={() => setSelected(l.id)}>
                <span className="initial">{l.name[0].toUpperCase()}</span>
                <span className="list-text">
                  <strong>{l.name}</strong>
                  <small>{l.address}, {l.city}</small>
                </span>
              </li>
            ))}
          </ul>
        </aside>

        <main className="main">
          {current && (
            <Machines
              key={current.id}
              laundromat={current}
              run={run}
              onEdit={() => setEditing(true)}
              onDelete={() => setDeleting(true)}
            />
          )}
          {laundromats?.length === 0 && (
            <div className="card empty-state">
              <h2>Create your first laundromat</h2>
              <p className="muted">Add a laundromat, then add its washers and dryers.</p>
              <button className="btn" onClick={() => setAdding(true)}>+ New laundromat</button>
            </div>
          )}
        </main>
      </div>

      {adding && (
        <Modal title="New laundromat" onClose={() => setAdding(false)}>
          <LaundromatForm submitLabel="Create laundromat" onSubmit={createLaundromat} />
        </Modal>
      )}

      {editing && current && (
        <Modal title="Edit laundromat" onClose={() => setEditing(false)}>
          <LaundromatForm initial={current} submitLabel="Save changes" onSubmit={updateLaundromat} />
        </Modal>
      )}

      {deleting && current && (
        <Modal title="Delete laundromat" onClose={() => setDeleting(false)}>
          <p>
            Delete <strong>{current.name}</strong>? Its machines and usage history are deleted too.
            This cannot be undone.
          </p>
          <div className="modal-actions">
            <button className="btn secondary" onClick={() => setDeleting(false)}>Cancel</button>
            <button className="btn danger" onClick={deleteLaundromat}>Delete</button>
          </div>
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

function Machines({ laundromat, run, onEdit, onDelete }) {
  const [tab, setTab] = useState('machines') // 'machines' or 'history'
  const [machines, setMachines] = useState(null) // null while loading
  const [filter, setFilter] = useState('') // '' = all statuses
  const [editingId, setEditingId] = useState(null) // machine being edited
  const [adding, setAdding] = useState(false) // "Add machine" dialog open
  const [qrMachine, setQrMachine] = useState(null) // machine whose QR code is shown

  const load = async () => setMachines(await api.listMachines(laundromat.id))

  useEffect(() => {
    run(load)
    const timer = setInterval(() => load().catch(() => {}), 2000) // pick up scans and auto-releases (quiet: keeps any error banner)
    return () => clearInterval(timer)
  }, [])

  const all = machines ?? []
  const visible = filter ? all.filter((m) => m.status === filter) : all
  const count = (status) => all.filter((m) => m.status === status).length

  const filters = [
    { status: '', label: 'All machines', n: all.length },
    ...STATUSES.map((s) => ({ status: s, label: STATUS_LABELS[s], n: count(s) })),
  ]

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{laundromat.name}</h1>
          <p className="muted">{laundromat.address}, {laundromat.city}</p>
          <p className="chips">
            <span className="chip">Cycle: {formatDuration(laundromat.cycle_seconds)}</span>
            <span className="chip">Price: {formatPrice(laundromat.price_cents)}</span>
          </p>
        </div>
        <div className="head-actions">
          <button className="btn secondary" onClick={onEdit}>Edit</button>
          <button className="btn secondary danger-text" onClick={onDelete}>Delete</button>
          {tab === 'machines' && <button className="btn" onClick={() => setAdding(true)}>+ Add machine</button>}
        </div>
      </div>

      <div className="tabs">
        <button className={`tab ${tab === 'machines' ? 'active' : ''}`} onClick={() => setTab('machines')}>Machines</button>
        <button className={`tab ${tab === 'history' ? 'active' : ''}`} onClick={() => setTab('history')}>History</button>
      </div>

      {tab === 'history' && <History laundromat={laundromat} run={run} />}

      {tab === 'machines' && (
        <>
          <div className="stats">
            {filters.map((f) => (
              <button
                key={f.status}
                className={`stat ${f.status || 'all'} ${f.status === filter ? 'selected' : ''}`}
                aria-pressed={f.status === filter}
                onClick={() => setFilter(f.status)}
              >
                <span className="stat-number">{f.n}</span>
                <span className="stat-label">{f.label}</span>
              </button>
            ))}
          </div>

          <div className="card">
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
                          }, load)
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
                            value={m.status}
                            onChange={(e) => run(() => api.setStatus(m.id, e.target.value), load)}
                          >
                            {STATUSES.map((s) => (
                              <option key={s} value={s}>{STATUS_LABELS[s]}</option>
                            ))}
                          </select>
                        </td>
                        <td className="muted">{new Date(m.status_updated_at).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })}</td>
                        <td className="actions">
                          <button className="btn secondary small" onClick={() => setQrMachine(m)}>QR</button>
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
                <button className="btn" onClick={() => setAdding(true)}>+ Add machine</button>
              </div>
            )}
            {all.length > 0 && visible.length === 0 && <p className="empty">No machines with this status.</p>}
          </div>
        </>
      )}

      {adding && (
        <Modal title="Add machine" onClose={() => setAdding(false)}>
          <MachineForm
            onCreate={(body) => {
              setAdding(false)
              run(() => api.createMachine(laundromat.id, body), load)
            }}
          />
        </Modal>
      )}

      {qrMachine && (
        <Modal title={`QR code: ${qrMachine.name}`} onClose={() => setQrMachine(null)}>
          <div className="qr-box">
            <img src={`${API_URL}/machines/${qrMachine.id}/qr.png`} alt={`QR code of ${qrMachine.name}`} width="256" height="256" />
            <p className="muted">Stick it on the machine. Customers scan it to start a cycle.</p>
          </div>
        </Modal>
      )}
    </>
  )
}

// Usage history: every cycle started by a QR scan, newest first.
function History({ laundromat, run }) {
  const [history, setHistory] = useState(null) // null while loading

  const load = async () => setHistory(await api.listUsages(laundromat.id))

  useEffect(() => {
    run(load)
    const timer = setInterval(() => load().catch(() => {}), 5000)
    return () => clearInterval(timer)
  }, [])

  return (
    <>
      <div className="stats">
        <div className="stat all static">
          <span className="stat-number">{history ? history.cycles_24h : '-'}</span>
          <span className="stat-label">Cycles, last 24 h</span>
        </div>
        <div className="stat available static">
          <span className="stat-number">{history ? formatPrice(history.revenue_24h_cents) : '-'}</span>
          <span className="stat-label">Estimated revenue, last 24 h</span>
        </div>
      </div>

      <div className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th>Started</th><th>Machine</th><th>Duration</th><th>Price</th></tr>
            </thead>
            <tbody>
              {history?.usages.map((u) => (
                <tr key={u.id}>
                  <td className="muted">{new Date(u.started_at).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })}</td>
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
    </>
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
