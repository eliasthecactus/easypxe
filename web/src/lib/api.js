// Small fetch wrapper: JSON in/out, CSRF header on writes, 401 handling.
export class ApiError extends Error {
  constructor(status, message, field) {
    super(message)
    this.status = status
    this.field = field
  }
}

let onUnauthorized = () => {}
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn
}

export async function api(method, path, body) {
  const opts = { method, headers: { 'X-Easypxe': '1' }, credentials: 'same-origin' }
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json'
    opts.body = JSON.stringify(body)
  }
  const res = await fetch(path, opts)
  if (res.status === 204) return null
  let data = null
  try {
    data = await res.json()
  } catch {
    data = null
  }
  if (!res.ok) {
    if (res.status === 401 && path !== '/api/login') onUnauthorized()
    throw new ApiError(res.status, data?.error || res.statusText, data?.field)
  }
  return data
}

export const get = (p) => api('GET', p)
export const put = (p, b) => api('PUT', p, b)
export const post = (p, b) => api('POST', p, b)
export const del = (p) => api('DELETE', p)
