// Thin wrapper around fetch. The browser calls the Go API directly (CORS is enabled on the API).
// Default: same host as the page, port 8080 (localhost:8080 on your PC). Override with VITE_API_URL.
export const API_URL = import.meta.env.VITE_API_URL || `http://${window.location.hostname}:8080`

async function request(path, options = {}) {
  const res = await fetch(API_URL + path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  })
  const data = await res.json().catch(() => null)
  if (!res.ok) throw new Error(data?.error || res.statusText)
  return data
}

export const api = {
  listLaundromats: () => request('/laundromats'),
  createLaundromat: (body) =>
    request('/laundromats', { method: 'POST', body: JSON.stringify(body) }),
  listMachines: (id, status) =>
    request(`/laundromats/${id}/machines${status ? `?status=${status}` : ''}`),
  createMachine: (id, body) =>
    request(`/laundromats/${id}/machines`, { method: 'POST', body: JSON.stringify(body) }),
  updateMachine: (machineId, body) =>
    request(`/machines/${machineId}`, { method: 'PUT', body: JSON.stringify(body) }),
  startMachine: (machineId) => request(`/machines/${machineId}/start`, { method: 'POST' }),
  setStatus: (machineId, status) =>
    request(`/machines/${machineId}/status`, { method: 'PATCH', body: JSON.stringify({ status }) }),
}
