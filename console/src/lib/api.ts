import type { components } from './contract.gen'

interface Envelope<T> {
  data: T
  meta?: { page?: components['schemas']['PageMeta'] }
}

export class ApiError extends Error {
  readonly status: number
  readonly code?: string

  constructor(status: number, message: string, code?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export async function apiEnvelope<T>(
  path: string,
  options: RequestInit = {}
): Promise<Envelope<T>> {
  const headers = new Headers(options.headers)
  headers.set('Accept', 'application/json')
  headers.set('Accept-Language', 'zh-Hans')
  if (typeof options.body === 'string')
    headers.set('Content-Type', 'application/json')
  const response = await fetch(path, {
    ...options,
    headers,
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (response.status === 204) return { data: undefined as T }

  const body = await response.json().catch(() => null)
  if (!response.ok) {
    const failure = body?.error
    throw new ApiError(
      response.status,
      failure?.message || `后端请求失败（HTTP ${response.status}）`,
      failure?.code
    )
  }
  if (typeof body !== 'object' || body === null || !('data' in body)) {
    throw new ApiError(response.status, '后端响应格式异常，请检查服务地址。')
  }
  return body as Envelope<T>
}

export async function apiData<T>(
  path: string,
  options?: RequestInit
): Promise<T> {
  return (await apiEnvelope<T>(path, options)).data
}

export function requestErrorMessage(error: unknown): string {
  return error instanceof ApiError
    ? error.message
    : '无法连接后端，请检查网络后重试。'
}
