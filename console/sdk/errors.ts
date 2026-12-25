import { ApiError, type ErrorEnvelope } from './http.ts'

export class HighSecCancelledError extends Error {
  constructor() {
    super('High-security elevation cancelled by operator')
    this.name = 'HighSecCancelledError'
  }
}

export interface ApiDiagnosticRecord {
  readonly timestamp: string
  readonly method: string
  readonly path: string
  readonly status: number
  readonly code: string
  readonly requestId?: string
}

const MAX_DIAGNOSTICS = 50
const diagnosticRing: ApiDiagnosticRecord[] = []

export function recordApiDiagnostic(entry: ApiDiagnosticRecord): void {
  diagnosticRing.push(entry)
  if (diagnosticRing.length > MAX_DIAGNOSTICS) {
    diagnosticRing.shift()
  }
}

export function getApiDiagnostics(): readonly ApiDiagnosticRecord[] {
  return [...diagnosticRing].reverse()
}

export function clearApiDiagnostics(): void {
  diagnosticRing.length = 0
}

export function parseRetryAfterSeconds(headerValue: string | null | undefined): number | undefined {
  if (!headerValue) return undefined
  const trimmed = headerValue.trim()
  const numeric = Number.parseInt(trimmed, 10)
  if (Number.isFinite(numeric) && numeric > 0) {
    return numeric
  }
  const dateMs = Date.parse(trimmed)
  if (Number.isFinite(dateMs)) {
    const delta = Math.ceil((dateMs - Date.now()) / 1000)
    return delta > 0 ? delta : 1
  }
  return undefined
}

export function normalizeApiError(err: unknown, method = 'GET', path = ''): ApiError {
  if (err instanceof ApiError) {
    return err
  }
  const fetchErr = err as {
    statusCode?: number
    status?: number
    response?: { status?: number; headers?: Headers; _data?: unknown }
    data?: unknown
    message?: string
  }
  const status = fetchErr?.response?.status ?? fetchErr?.statusCode ?? fetchErr?.status ?? 0
  const retryAfter = parseRetryAfterSeconds(fetchErr?.response?.headers?.get?.('retry-after'))
  const rawBody = (fetchErr?.data ?? fetchErr?.response?._data) as Partial<ErrorEnvelope> | undefined

  if (rawBody && typeof rawBody === 'object' && rawBody.error && typeof rawBody.error === 'object') {
    const body = rawBody.error
    const apiErr = new ApiError({
      status,
      code: typeof body.code === 'string' ? body.code : 'http.unknown_error',
      message: typeof body.message === 'string' ? body.message : 'Request failed',
      params: body.params,
      details: body.details,
      requestId: body.requestId,
      retryAfterSeconds: retryAfter,
    })
    recordApiDiagnostic({
      timestamp: new Date().toISOString(),
      method,
      path: sanitizePathForDiagnostics(path),
      status,
      code: apiErr.code,
      requestId: apiErr.requestId,
    })
    return apiErr
  }

  const fallbackCode = status === 0 ? 'network.unreachable' : `http.status_${status}`
  const apiErr = new ApiError({
    status,
    code: fallbackCode,
    message: fetchErr?.message || 'Network or transport error',
    retryAfterSeconds: retryAfter,
  })
  recordApiDiagnostic({
    timestamp: new Date().toISOString(),
    method,
    path: sanitizePathForDiagnostics(path),
    status,
    code: apiErr.code,
  })
  return apiErr
}

function sanitizePathForDiagnostics(raw: string): string {
  const idx = raw.indexOf('?')
  return idx === -1 ? raw : raw.slice(0, idx)
}
