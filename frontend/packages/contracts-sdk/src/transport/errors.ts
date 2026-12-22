export interface PageMeta {
  readonly page?: number
  readonly pageSize?: number
  readonly total?: number
  readonly hasMore?: boolean
  readonly hasNext?: boolean
  readonly nextCursor?: string
}

export interface NoticeMeta {
  readonly code: string
  readonly message: string
  readonly params?: Readonly<Record<string, unknown>>
}

export interface EnvelopeMeta {
  readonly page?: PageMeta
  readonly notice?: NoticeMeta
  readonly requestId?: string
}

export interface Envelope<T> {
  readonly data: T
  readonly meta?: EnvelopeMeta
}

export interface NormalizedPage<T> {
  readonly items: T[]
  readonly page: number
  readonly pageSize: number
  readonly total: number
  readonly hasMore: boolean
  readonly nextCursor?: string
  readonly notice?: NoticeMeta
}

export interface ValidationFieldDetail {
  readonly field: string
  readonly code: string
  readonly message: string
  readonly params?: Readonly<Record<string, unknown>>
}

export interface ErrorEnvelopeBody {
  readonly error?: {
    readonly code?: string
    readonly message?: string
    readonly params?: Readonly<Record<string, unknown>>
    readonly details?: readonly ValidationFieldDetail[]
    readonly requestId?: string
  }
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly params?: Readonly<Record<string, unknown>>
  readonly details: readonly ValidationFieldDetail[]
  readonly requestId?: string
  readonly retryAfterSeconds?: number
  readonly method: string
  readonly path: string

  constructor(init: {
    status: number
    code: string
    message: string
    params?: Readonly<Record<string, unknown>>
    details?: readonly ValidationFieldDetail[]
    requestId?: string
    retryAfterSeconds?: number
    method: string
    path: string
  }) {
    super(init.message)
    this.name = 'ApiError'
    this.status = init.status
    this.code = init.code
    this.params = init.params
    this.details = init.details ?? []
    this.requestId = init.requestId
    this.retryAfterSeconds = init.retryAfterSeconds
    this.method = init.method
    this.path = init.path
  }
}

export function parseRetryAfterSeconds(headerValue: string | null | undefined): number | undefined {
  if (!headerValue) return undefined
  const trimmed = headerValue.trim()
  if (!trimmed) return undefined
  if (/^\d+(?:\.\d+)?$/.test(trimmed)) {
    const parsed = Number.parseFloat(trimmed)
    return Number.isFinite(parsed) && parsed >= 0 ? Math.ceil(parsed) : undefined
  }
  const timestamp = Date.parse(trimmed)
  if (!Number.isNaN(timestamp)) {
    const diff = Math.ceil((timestamp - Date.now()) / 1000)
    return diff > 0 ? diff : 0
  }
  return undefined
}

export function mapValidationDetailsToFields(
  err: ApiError,
): Record<string, readonly ValidationFieldDetail[]> {
  const grouped: Record<string, ValidationFieldDetail[]> = {}
  for (const detail of err.details) {
    const list = grouped[detail.field] ?? []
    list.push(detail)
    grouped[detail.field] = list
  }
  return grouped
}

export function normalizeEnvelopeError(
  status: number,
  body: unknown,
  headers: Headers | null,
  method: string,
  path: string,
): ApiError {
  const retryAfterSeconds = parseRetryAfterSeconds(headers?.get('retry-after'))
  const envelope = (body && typeof body === 'object' ? body : {}) as ErrorEnvelopeBody
  const inner = envelope.error
  const code = typeof inner?.code === 'string' && inner.code.trim()
    ? inner.code
    : status === 0
      ? 'http.network_error'
      : `http.status_${status}`
  const message = typeof inner?.message === 'string' && inner.message.trim()
    ? inner.message
    : `Request failed with HTTP ${status}`
  return new ApiError({
    status,
    code,
    message,
    params: inner?.params,
    details: Array.isArray(inner?.details) ? inner.details : [],
    requestId: inner?.requestId ?? headers?.get('x-request-id') ?? undefined,
    retryAfterSeconds,
    method,
    path,
  })
}
