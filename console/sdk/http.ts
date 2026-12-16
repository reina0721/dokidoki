export interface PageMeta {
  readonly page?: number
  readonly pageSize?: number
  readonly total?: number
  readonly hasMore: boolean
  readonly nextCursor?: string
  /** Legacy compatibility fallback when reading older responses */
  readonly hasNext?: boolean
}

export const DEFAULT_MAX_OFFSET_WINDOW = 10_000

export interface Notice {
  readonly code: string
  readonly params?: Record<string, unknown>
  readonly message: string
}

export interface ResponseMeta {
  readonly page?: PageMeta
  readonly notice?: Notice
}

export interface Envelope<T> {
  readonly data: T
  readonly meta?: ResponseMeta
}

export interface FieldError {
  readonly field: string
  readonly code: string
  readonly message: string
  readonly params?: Record<string, unknown>
}

export interface ErrorBody {
  readonly code: string
  readonly message: string
  readonly params?: Record<string, unknown>
  readonly details?: readonly FieldError[]
  readonly requestId?: string
}

export interface ErrorEnvelope {
  readonly error: ErrorBody
}

export interface ProbeLiveness {
  readonly status: 'ok'
}

export interface ProbeReadiness {
  readonly status: 'ready' | 'unavailable'
}

export interface NormalizedPage<T> {
  readonly items: readonly T[]
  readonly page: number
  readonly pageSize: number
  readonly total: number
  readonly hasMore: boolean
  readonly nextCursor?: string
  readonly notice?: Notice
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly params?: Record<string, unknown>
  readonly details?: readonly FieldError[]
  readonly requestId?: string
  readonly retryAfterSeconds?: number
  highSecRequired?: boolean

  constructor(init: {
    status: number
    code: string
    message: string
    params?: Record<string, unknown>
    details?: readonly FieldError[]
    requestId?: string
    retryAfterSeconds?: number
    highSecRequired?: boolean
  }) {
    super(init.message)
    this.name = 'ApiError'
    this.status = init.status
    this.code = init.code
    this.params = init.params
    this.details = init.details
    this.requestId = init.requestId
    this.retryAfterSeconds = init.retryAfterSeconds
    this.highSecRequired = init.highSecRequired ?? (init.status === 401 && init.code === 'auth.bearer_required')
  }
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError
}
