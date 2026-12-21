import { useEffect, useRef, useState } from 'react'
import { api, API_URL, clearSession, getSession, saveSession } from './api.js'

const GOOGLE_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID

const STATUSES = ['available', 'in_use', 'out_of_service']

export default function App() {
  // A scanned QR code opens /?scan=<machine id>: show the customer page instead of the admin UI.
  const scanId = new URLSearchParams(window.location.search).get('scan')
  if (scanId) return <ScanPage machineId={scanId} />
  return <AdminGate />
}

// Shows the Google login until we have a session, then the admin UI.
function AdminGate() {
  const [user, setUser] = useState(getSession()?.user)

  function logout() {
    api.logout().catch(() => {}) // best effort: the token also expires by itself
    clearSession()
    setUser(null)
  }

  if (!user) return <Login onLogin={setUser} />
  return <Admin user={user} onLogout={logout} />
}

// Renders Google's "Sign in with Google" button and trades its ID token for our session.
function Login({ onLogin }) {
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
    window.google.accounts.id.renderButton(buttonRef.current, { theme: 'outline', size: 'large' })
  }, [])

  return (
    <div className="app scan">
      <h1>Washer</h1>
      <p>Sign in to manage laundromats.</p>
      {!GOOGLE_CLIENT_ID && <p className="error">VITE_GOOGLE_CLIENT_ID is not set.</p>}
      <div ref={buttonRef} style={{ display: 'inline-block' }} />
      {error && <p className="error">{error}</p>}
    </div>
  )
}

// Customer page: the customer taps the button to start the machine.
function ScanPage({ machineId }) {
  const [result, setResult] = useState(null) // { machine } or { error }
  const [starting, setStarting] = useState(false)

  async function start() {
    setStarting(true)
    try {
      setResult({ machine: await api.startMachine(machineId) })
    } catch (e) {
      setResult({ error: e.message })
      setStarting(false) // allow retry after an error
    }
  }

  return (
    <div className="app scan">
      <h1>Washer</h1>
      {result?.machine ? (
        <p className="ok">Machine <strong>{result.machine.name}</strong> started. It frees itself in a few seconds.</p>
      ) : (
        <button onClick={start} disabled={starting}>{starting ? 'Starting...' : 'Start machine'}</button>
      )}
      {result?.error && <p className="error">{result.error}</p>}
    </div>
  )
}

function Admin({ user, onLogout }) {
  const [laundromats, setLaundromats] = useState([])
  const [selected, setSelected] = useState(null) // selected laundromat id
  const [error, setError] = useState('')

  async function loadLaundromats() {
    try {
      setLaundromats(await api.listLaundromats())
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

  const current = laundromats.find((l) => l.id === selected)

  return (
    <div className="app">
      <header>
        <h1>Washer</h1>
        <span>laundromat machines</span>
        <span className="user">{user.name || user.email}</span>
        <button className="secondary" onClick={onLogout}>Log out</button>
      </header>

      {error && (
        <div className="error" onClick={() => setError('')}>
          {error} (click to dismiss)
        </div>
      )}

      <div className="layout">
        <aside>
          <h2>Laundromats</h2>
          <ul className="list">
            {laundromats.map((l) => (
              <li key={l.id} className={l.id === selected ? 'active' : ''} onClick={() => setSelected(l.id)}>
                <strong>{l.name}</strong>
                <small>{l.address}, {l.city}</small>
              </li>
            ))}
            {laundromats.length === 0 && <li className="empty">No laundromat yet</li>}
          </ul>
          <LaundromatForm onCreate={(body) => run(() => api.createLaundromat(body), loadLaundromats)} />
        </aside>

        <main>
          {current ? (
            <Machines key={current.id} laundromat={current} run={run} />
          ) : (
            <p className="empty">Select or create a laundromat.</p>
          )}
        </main>
      </div>
    </div>
  )
}

function LaundromatForm({ onCreate }) {
  const [form, setForm] = useState({ name: '', address: '', city: '' })
  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  function submit(e) {
    e.preventDefault()
    onCreate(form)
    setForm({ name: '', address: '', city: '' })
  }

  return (
    <form onSubmit={submit}>
      <h3>Add laundromat</h3>
      <input placeholder="Name" value={form.name} onChange={set('name')} required />
      <input placeholder="Address" value={form.address} onChange={set('address')} required />
      <input placeholder="City" value={form.city} onChange={set('city')} required />
      <button>Add</button>
    </form>
  )
}

function Machines({ laundromat, run }) {
  const [machines, setMachines] = useState([])
  const [filter, setFilter] = useState('')
  const [editingId, setEditingId] = useState(null) // machine being edited

  const load = async () => setMachines(await api.listMachines(laundromat.id, filter))

  useEffect(() => {
    run(load)
    const timer = setInterval(() => load().catch(() => {}), 2000) // pick up scans and auto-releases (quiet: keeps any error banner)
    return () => clearInterval(timer)
  }, [filter])

  return (
    <>
      <div className="row">
        <h2>{laundromat.name}: machines</h2>
        <select value={filter} onChange={(e) => setFilter(e.target.value)}>
          <option value="">All statuses</option>
          {STATUSES.map((s) => (
            <option key={s} value={s}>{s}</option>
          ))}
        </select>
      </div>

      <table>
        <thead>
          <tr><th>Name</th><th>Type</th><th>Capacity</th><th>Status</th><th>Updated</th><th></th></tr>
        </thead>
        <tbody>
          {machines.map((m) =>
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
                <td>{m.name}</td>
                <td>{m.type}</td>
                <td>{m.capacity_kg ? `${m.capacity_kg} kg` : '-'}</td>
                <td>
                  <select
                    className={`badge ${m.status}`}
                    value={m.status}
                    onChange={(e) => run(() => api.setStatus(m.id, e.target.value), load)}
                  >
                    {STATUSES.map((s) => (
                      <option key={s} value={s}>{s}</option>
                    ))}
                  </select>
                </td>
                <td>{new Date(m.status_updated_at).toLocaleString()}</td>
                <td>
                  <button onClick={() => setEditingId(m.id)}>Edit</button>{' '}
                  <a href={`${API_URL}/machines/${m.id}/qr.png`} target="_blank" rel="noreferrer">QR</a>
                </td>
              </tr>
            )
          )}
          {machines.length === 0 && (
            <tr><td colSpan="6" className="empty">No machines</td></tr>
          )}
        </tbody>
      </table>

      <MachineForm onCreate={(body) => run(() => api.createMachine(laundromat.id, body), load)} />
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
    <tr>
      <td><input value={form.name} onChange={set('name')} required /></td>
      <td>
        <select value={form.type} onChange={set('type')}>
          <option value="washer">washer</option>
          <option value="dryer">dryer</option>
        </select>
      </td>
      <td><input type="number" min="1" placeholder="kg" value={form.capacity_kg} onChange={set('capacity_kg')} /></td>
      <td colSpan="2">{machine.status}</td>
      <td>
        <button onClick={save}>Save</button> <button className="secondary" onClick={onCancel}>Cancel</button>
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
    setForm({ name: '', type: 'washer', capacity_kg: '' })
  }

  return (
    <form className="inline" onSubmit={submit}>
      <h3>Add machine</h3>
      <input placeholder="Name (e.g. W1)" value={form.name} onChange={set('name')} required />
      <select value={form.type} onChange={set('type')}>
        <option value="washer">washer</option>
        <option value="dryer">dryer</option>
      </select>
      <input type="number" min="1" placeholder="kg (optional)" value={form.capacity_kg} onChange={set('capacity_kg')} />
      <button>Add</button>
    </form>
  )
}
