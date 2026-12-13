// The one place that talks to the backend. Same-origin, JSON, unified errors.

/** Custom header the backend requires on every state-changing request (CSRF defence). */
export const CSRF_HEADER = 'X-Requested-With'
export const CSRF_VALUE = 'XMLHttpRequest'

/** Error response format: {"error": {"code": "...", "message": "..."}} */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

type UnauthorizedHandler = (code: string) => void
let onUnauthorized: UnauthorizedHandler = () => {}

/** Registers the single app-wide reaction to the server saying "you are not logged in (any more)". */
export function setUnauthorizedHandler(h: UnauthorizedHandler) {
  onUnauthorized = h
}

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export async function api<T>(method: Method, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (method !== 'GET') headers[CSRF_HEADER] = CSRF_VALUE
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  let resp: Response
  try {
    resp = await fetch(path, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'network_error', '无法连接服务器，请检查网络后重试')
  }

  if (!resp.ok) {
    const err = await toApiError(resp)
    // A wrong password on the login form is not a lost session.
    if (err.status === 401 && err.code !== 'invalid_credentials') onUnauthorized(err.code)
    throw err
  }
  if (resp.status === 204) return undefined as T
  return (await resp.json()) as T
}

async function toApiError(resp: Response): Promise<ApiError> {
  try {
    const data = (await resp.json()) as { error?: { code?: string; message?: string } }
    if (data.error?.code && data.error.message) {
      return new ApiError(resp.status, data.error.code, data.error.message)
    }
  } catch {
    // not JSON: fall through to the generic error
  }
  return new ApiError(resp.status, 'unexpected_response', `服务器返回了意外的响应（HTTP ${resp.status}）`)
}

export const get = <T>(path: string) => api<T>('GET', path)
export const post = <T>(path: string, body?: unknown) => api<T>('POST', path, body)
export const put = <T>(path: string, body?: unknown) => api<T>('PUT', path, body)
export const patch = <T>(path: string, body?: unknown) => api<T>('PATCH', path, body)
export const del = <T = void>(path: string) => api<T>('DELETE', path)

export interface Health {
  status: string
}
export const getHealth = () => get<Health>('/api/health')

export interface User {
  id: number
  username: string
}
