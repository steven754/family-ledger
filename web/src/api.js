let accessToken = ''
let refreshPromise = null
export function setToken(value) { accessToken = value || '' }
export class APIError extends Error { constructor(code, message) { super(message); this.code = code } }
async function parse(response) {
  let envelope
  try { envelope = await response.json() } catch { throw new APIError('NETWORK_ERROR', '服务响应异常，请稍后再试') }
  if (!response.ok || envelope.code !== 'OK') throw new APIError(envelope.code, envelope.message || '请求失败')
  return envelope.data
}
export function refreshSession() {
  if (!refreshPromise) refreshPromise = fetch('/api/auth/refresh', { method: 'POST', credentials: 'same-origin' })
    .then(parse).then(data => { setToken(data.access_token); return data }).finally(() => { refreshPromise = null })
  return refreshPromise
}
export async function api(path, options = {}) {
  const { method = 'GET', body, signal } = options
  const tokenAtStart = accessToken
  const request = () => fetch('/api' + path, { method, credentials: 'same-origin', signal,
    headers: { 'Content-Type': 'application/json', ...(accessToken ? { Authorization: 'Bearer ' + accessToken } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body) })
  let response = await request()
  if (response.status === 401 && !path.startsWith('/auth/')) {
    try { if (tokenAtStart === accessToken) await refreshSession() } catch (error) {
      if (error.code === 'REFRESH_EXPIRED') { setToken(''); window.dispatchEvent(new Event('session-expired')) }
      throw error
    }
    response = await request()
  }
  return parse(response)
}
