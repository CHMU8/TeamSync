interface Envelope<T> {
  data: T
}
interface Csrf {
  headerName: string
  token: string
}
interface ErrorBody {
  code?: string
  message?: string
  requestId?: string
  fields?: Record<string, string>
}

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly requestId?: string,
  ) {
    super(message)
  }
}

let csrfPromise: Promise<Csrf> | undefined
export function clearCsrf(): void {
  csrfPromise = undefined
}

async function send<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      ...init,
      credentials: 'include',
      headers: { Accept: 'application/json', ...init.headers },
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', '无法连接服务，请检查网络或稍后重试')
  }
  if (response.status === 204) return undefined as T
  let body: unknown
  try {
    body = await response.json()
  } catch {
    throw new ApiError(response.status, 'INVALID_RESPONSE', '服务返回了无法识别的响应')
  }
  if (!response.ok) {
    const error = body as ErrorBody
    if (response.status === 401 || response.status === 403) clearCsrf()
    throw new ApiError(
      response.status,
      error.code || 'REQUEST_FAILED',
      error.message || '请求失败，请稍后重试',
      error.requestId,
    )
  }
  if (typeof body !== 'object' || body === null || !('data' in body))
    throw new ApiError(response.status, 'INVALID_RESPONSE', '服务响应缺少数据')
  return (body as Envelope<T>).data
}

async function csrf(): Promise<Csrf> {
  if (!csrfPromise)
    csrfPromise = send<Csrf>('/auth/csrf').catch((error: unknown) => {
      clearCsrf()
      throw error
    })
  return csrfPromise
}

export function get<T>(path: string): Promise<T> {
  return send<T>(path)
}

async function write<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const token = await csrf()
  const form = body instanceof URLSearchParams
  return send<T>(path, {
    method,
    headers: {
      [token.headerName]: token.token,
      'Content-Type': form ? 'application/x-www-form-urlencoded' : 'application/json',
    },
    body: form ? body.toString() : body === undefined ? undefined : JSON.stringify(body),
  })
}
export function post<T>(path: string, body?: unknown): Promise<T> {
  return write<T>('POST', path, body)
}
export function put<T>(path: string, body?: unknown): Promise<T> {
  return write<T>('PUT', path, body)
}
export function remove<T = void>(path: string, body?: unknown): Promise<T> {
  return write<T>('DELETE', path, body)
}
export async function upload<T>(path: string, form: FormData, method: 'POST' | 'PUT' = 'POST'): Promise<T> {
  const token = await csrf()
  return send<T>(path, { method, headers: { [token.headerName]: token.token }, body: form })
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '请求失败，请稍后重试'
}
