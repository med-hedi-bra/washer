// Thin wrapper around fetch. The browser calls the Go API directly (CORS is enabled on the API).
// Default: same host as the page, port 8080 (localhost:8080 on your PC). Override with VITE_API_URL.
export const API_URL = import.meta.env.VITE_API_URL || `http://${window.location.hostname}:8080`

// The login ({ token, user }) lives in localStorage so a page refresh keeps you signed in.
const SESSION_KEY = 'washer_session'
export const getSession = () => JSON.parse(localStorage.getItem(SESSION_KEY) || 'null')
export const saveSession = (session) => localStorage.setItem(SESSION_KEY, JSON.stringify(session))
export const clearSession = () => localStorage.removeItem(SESSION_KEY)

async function request(path, options = {}) {
  const session = getSession()
  const res = await fetch(API_URL + path, {
    headers: {
      'Content-Type': 'application/json',
      ...(session && { Authorization: `Bearer ${session.token}` }),
    },
    ...options,
  })
  if (res.status === 401 && session) {
    // expired or revoked: back to the login screen
    clearSession()
    window.location.reload()
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) throw new Error(data?.error || res.statusText)
  return data
}

export const api = {
  loginWithGoogle: (credential) =>
    request('/auth/google', { method: 'POST', body: JSON.stringify({ credential }) }),
  register: (email, password) =>
    request('/auth/register', { method: 'POST', body: JSON.stringify({ email, password }) }),
  login: (email, password) =>
    request('/auth/login', { method: 'POST', body: JSON.stringify({ email, password }) }),
  forgotPassword: (email) =>
    request('/auth/forgot-password', { method: 'POST', body: JSON.stringify({ email }) }),
  resetPassword: (token, password) =>
    request('/auth/reset-password', { method: 'POST', body: JSON.stringify({ token, password }) }),
  logout: () => request('/auth/logout', { method: 'POST' }),
  // Days are cut at midnight in the browser's time zone.
  stats: (days) =>
    request(`/stats?days=${days}&tz=${encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone)}`),
  listLaundromats: () => request('/laundromats'),
  createLaundromat: (body) =>
    request('/laundromats', { method: 'POST', body: JSON.stringify(body) }),
  updateLaundromat: (id, body) =>
    request(`/laundromats/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteLaundromat: (id) => request(`/laundromats/${id}`, { method: 'DELETE' }),
  listUsages: (id) => request(`/laundromats/${id}/usages`),
  listMachines: (id, status) =>
    request(`/laundromats/${id}/machines${status ? `?status=${status}` : ''}`),
  createMachine: (id, body) =>
    request(`/laundromats/${id}/machines`, { method: 'POST', body: JSON.stringify(body) }),
  updateMachine: (machineId, body) =>
    request(`/machines/${machineId}`, { method: 'PUT', body: JSON.stringify(body) }),
  machineStatus: (machineId) => request(`/machines/${machineId}/status`), // public: used by the scan page
  // The token comes from the scanned QR code.
  startMachine: (machineId, token) =>
    request(`/machines/${machineId}/start?token=${encodeURIComponent(token)}`, { method: 'POST' }),
  // Owner only, so an <img src> cannot load it (no Authorization header): fetch it as a blob.
  qrCode: async (machineId) => {
    const res = await fetch(`${API_URL}/machines/${machineId}/qr.png`, {
      headers: { Authorization: `Bearer ${getSession()?.token}` },
    })
    if (!res.ok) throw new Error('Could not load the QR code')
    return res.blob()
  },
  setStatus: (machineId, status) =>
    request(`/machines/${machineId}/status`, { method: 'PATCH', body: JSON.stringify({ status }) }),
}
