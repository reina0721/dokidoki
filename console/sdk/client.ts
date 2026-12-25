import {
  ApiError,
  type Envelope,
  type NormalizedPage,
  type PageMeta,
} from './http.ts'
import { ofetch, type $Fetch } from 'ofetch'
import { HighSecCancelledError, normalizeApiError, parseRetryAfterSeconds } from './errors.ts'

export interface HighSecElevationContext {
  readonly force: boolean
  readonly failedNonce: string | null
  readonly err: ApiError
}

export interface DokiDokiClientOptions {
  baseURL?: string
  getLocale?: () => string
  getHighSecNonce?: () => string | null
  highSecProxyPrefix?: string
  onUnauthorized?: (err: ApiError) => void
  onHighSecRequired?: (err: ApiError) => void
  elevateHighSec?: (ctx: HighSecElevationContext) => Promise<boolean | undefined>
  onAccountFrozen?: (err: ApiError) => void
  onRateLimited?: (retryAfterSeconds: number, err: ApiError) => void
  fetchImpl?: $Fetch
}

const FROZEN_ACCOUNT_CODES = new Set([
  'auth.account_memorialized',
  'auth.account_banned',
  'auth.account_banned_until',
  'auth.account_deactivating',
  'auth.account_frozen',
])

export interface RequestOptions {
  method?: 'GET' | 'HEAD' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  query?: Record<string, unknown>
  body?: unknown
  headers?: Record<string, string>
  signal?: AbortSignal
  /** Route request through the Nitro BFF zero-XSS High-Sec Bearer proxy */
  highSec?: boolean
  /** Disable GET singleflight deduplication for this request */
  noDedup?: boolean
  /** Keep request alive across page reload or tab unload (used for small preference deltas) */
  keepalive?: boolean
  /** Maximum automatic backoff wait (seconds) for idempotent GET 429 retries */
  maxRetryAfterSeconds?: number
}

export interface VerifiedDownloadResult {
  readonly blob: Blob
  readonly filename: string
  readonly sha256: string | null
  readonly sha256Verified: boolean
  readonly count: number | null
  readonly contentType: string
}

export interface DokiDokiClient {
  request<T>(path: string, options?: RequestOptions): Promise<Envelope<T>>
  requestData<T>(path: string, options?: RequestOptions): Promise<T>
  requestList<T>(path: string, options?: RequestOptions): Promise<NormalizedPage<T>>
  requestRaw<T>(path: string, options?: RequestOptions): Promise<T>
  downloadVerifiedStream(path: string, options?: RequestOptions): Promise<VerifiedDownloadResult>
}

export function normalizeListEnvelope<T>(
  envelope: Envelope<unknown>,
  fallbackPage = 1,
  fallbackPageSize = 20,
): NormalizedPage<T> {
  const payload = envelope.data
  let items: T[] = []
  if (Array.isArray(payload)) {
    items = payload as T[]
  } else if (payload && typeof payload === 'object' && Array.isArray((payload as { items?: unknown }).items)) {
    items = (payload as { items: T[] }).items
  }
  const metaPage: PageMeta | undefined = envelope.meta?.page
  const page = metaPage?.page ?? fallbackPage
  const pageSize = metaPage?.pageSize ?? fallbackPageSize
  const total = metaPage?.total ?? items.length
  const hasMore = metaPage ? Boolean(metaPage.hasMore ?? metaPage.hasNext) : false
  return {
    items,
    page,
    pageSize,
    total,
    hasMore,
    nextCursor: metaPage?.nextCursor,
    notice: envelope.meta?.notice,
  }
}

export function createDokiDokiClient(opts: DokiDokiClientOptions = {}): DokiDokiClient {
  const fetcher = opts.fetchImpl ?? ofetch
  const highSecPrefix = opts.highSecProxyPrefix ?? '/_console/high-sec/proxy'
  const inflightGets = new Map<string, Promise<unknown>>()

  const resolveUrl = (path: string, highSec?: boolean): string => {
    const cleanPath = path.startsWith('/') ? path : `/${path}`
    const base = (opts.baseURL ?? '').replace(/\/$/, '')
    if (highSec) {
      return `${base}${highSecPrefix}${cleanPath}`
    }
    return `${base}${cleanPath}`
  }

  const buildHeaders = (options: RequestOptions): Record<string, string> => {
    const headers: Record<string, string> = {
      Accept: 'application/json',
      ...options.headers,
    }
    const locale = opts.getLocale?.()
    if (locale && !headers['Accept-Language']) {
      headers['Accept-Language'] = locale
    }
    if (options.highSec) {
      const nonce = opts.getHighSecNonce?.()
      if (nonce) {
        headers['X-DokiDoki-Elevation-Nonce'] = nonce
      }
      headers['X-DokiDoki-HighSec'] = '1'
    }
    return headers
  }

  const cleanQuery = (query?: Record<string, unknown>): Record<string, unknown> | undefined => {
    if (!query) return undefined
    const out: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(query)) {
      if (v !== undefined && v !== null && v !== '') {
        out[k] = v
      }
    }
    return Object.keys(out).length > 0 ? out : undefined
  }

  const execWithRetry = async <T>(
    path: string,
    options: RequestOptions,
    rawMode: boolean,
  ): Promise<T> => {
    const method = options.method ?? 'GET'
    const query = cleanQuery(options.query)
    const cleanPath = path.startsWith('/') ? path : `/${path}`
    const isAdminPath = cleanPath.startsWith('/api/v1/admin/')
    const maxRetryAfter = options.maxRetryAfterSeconds ?? 5
    let effectiveHighSec = Boolean(options.highSec)
    let retriedHighSec = false

    const runOnce = async (): Promise<T> => {
      const url = resolveUrl(path, effectiveHighSec)
      const headers = buildHeaders({ ...options, highSec: effectiveHighSec })
      const usedNonce = effectiveHighSec ? (headers['X-DokiDoki-Elevation-Nonce'] ?? null) : null
      try {
        const res = await fetcher<T>(url, {
          method,
          query,
          body: options.body as BodyInit | Record<string, unknown> | undefined,
          headers,
          signal: options.signal,
          keepalive: options.keepalive,
          credentials: 'include',
          retry: 0,
        })
        if (rawMode) {
          return res
        }
        return (res === undefined || res === null ? ({ data: undefined } as T) : res)
      } catch (err) {
        const apiErr = normalizeApiError(err, method, path)
        if (apiErr.status === 401) {
          if (apiErr.code === 'auth.bearer_required' || effectiveHighSec) {
            apiErr.highSecRequired = true
            const canReplay =
              !retriedHighSec
              && !options.signal?.aborted
              && Boolean(opts.elevateHighSec)
              && (effectiveHighSec || isAdminPath)
            if (canReplay && opts.elevateHighSec) {
              const elevated = await opts.elevateHighSec({
                force: Boolean(usedNonce),
                failedNonce: usedNonce,
                err: apiErr,
              })
              if (elevated === true) {
                retriedHighSec = true
                if (options.signal?.aborted) {
                  throw options.signal.reason ?? new DOMException('Aborted', 'AbortError')
                }
                effectiveHighSec = true
                return runOnce()
              }
              if (elevated === false) {
                throw new HighSecCancelledError()
              }
            }
            opts.onHighSecRequired?.(apiErr)
          } else {
            opts.onUnauthorized?.(apiErr)
          }
        } else if (apiErr.status === 403 && FROZEN_ACCOUNT_CODES.has(apiErr.code)) {
          opts.onAccountFrozen?.(apiErr)
        }
        if (apiErr.status === 429) {
          const waitSeconds = apiErr.retryAfterSeconds ?? 1
          opts.onRateLimited?.(waitSeconds, apiErr)
          if (method === 'GET' && waitSeconds <= maxRetryAfter && !options.signal?.aborted) {
            await sleepWithAbort(waitSeconds * 1000 + Math.floor(Math.random() * 200), options.signal)
            return runOnce()
          }
        }
        throw apiErr
      }
    }

    const canDedup = method === 'GET' && !options.noDedup && !options.signal
    if (!canDedup) {
      return runOnce()
    }

    const initialUrl = resolveUrl(path, effectiveHighSec)
    const initialLocale = options.headers?.['Accept-Language'] ?? opts.getLocale?.() ?? ''
    const dedupKey = `${initialUrl}?${stableStringify(query)}|${initialLocale}|${effectiveHighSec ? 'hs' : 'std'}`
    const existing = inflightGets.get(dedupKey)
    if (existing) {
      return existing as Promise<T>
    }
    const pending = runOnce().finally(() => {
      inflightGets.delete(dedupKey)
    })
    inflightGets.set(dedupKey, pending)
    return pending
  }

  return {
    async request<T>(path: string, options: RequestOptions = {}): Promise<Envelope<T>> {
      return execWithRetry<Envelope<T>>(path, options, false)
    },

    async requestData<T>(path: string, options: RequestOptions = {}): Promise<T> {
      const env = await execWithRetry<Envelope<T>>(path, options, false)
      return env.data
    },

    async requestList<T>(path: string, options: RequestOptions = {}): Promise<NormalizedPage<T>> {
      const env = await execWithRetry<Envelope<unknown>>(path, options, false)
      const q = options.query ?? {}
      const page = typeof q.page === 'number' ? q.page : Number(q.page) || 1
      const pageSize = typeof q.pageSize === 'number' ? q.pageSize : Number(q.pageSize) || Number(q.limit) || 20
      return normalizeListEnvelope<T>(env, page, pageSize)
    },

    async requestRaw<T>(path: string, options: RequestOptions = {}): Promise<T> {
      return execWithRetry<T>(path, options, true)
    },

    async downloadVerifiedStream(path: string, options: RequestOptions = {}): Promise<VerifiedDownloadResult> {
      const method = options.method ?? 'POST'
      const cleanPath = path.startsWith('/') ? path : `/${path}`
      const isAdminPath = cleanPath.startsWith('/api/v1/admin/')
      let effectiveHighSec = Boolean(options.highSec)
      let retriedHighSec = false

      const executeDownload = async (): Promise<Response> => {
        const url = resolveUrl(path, effectiveHighSec)
        const headers = buildHeaders({ ...options, highSec: effectiveHighSec })
        const usedNonce = effectiveHighSec ? (headers['X-DokiDoki-Elevation-Nonce'] ?? null) : null
        headers.Accept = '*/*'

        const response = await fetch(url, {
          method,
          headers: options.body ? { 'Content-Type': 'application/json', ...headers } : headers,
          body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
          credentials: 'include',
          signal: options.signal,
        })

        if (!response.ok) {
          let data: unknown
          try {
            data = await response.json()
          } catch {
            data = undefined
          }
          const apiErr = normalizeApiError(
            { status: response.status, response: { status: response.status, headers: response.headers }, data },
            method,
            path,
          )
          if (apiErr.status === 401 && (apiErr.code === 'auth.bearer_required' || effectiveHighSec)) {
            apiErr.highSecRequired = true
            const canReplay =
              !retriedHighSec
              && !options.signal?.aborted
              && Boolean(opts.elevateHighSec)
              && (effectiveHighSec || isAdminPath)
            if (canReplay && opts.elevateHighSec) {
              const elevated = await opts.elevateHighSec({
                force: Boolean(usedNonce),
                failedNonce: usedNonce,
                err: apiErr,
              })
              if (elevated === true) {
                retriedHighSec = true
                if (options.signal?.aborted) {
                  throw options.signal.reason ?? new DOMException('Aborted', 'AbortError')
                }
                effectiveHighSec = true
                return executeDownload()
              }
              if (elevated === false) {
                throw new HighSecCancelledError()
              }
            }
            opts.onHighSecRequired?.(apiErr)
          } else if (apiErr.status === 401) {
            opts.onUnauthorized?.(apiErr)
          } else if (apiErr.status === 403 && FROZEN_ACCOUNT_CODES.has(apiErr.code)) {
            opts.onAccountFrozen?.(apiErr)
          }
          if (apiErr.status === 429) {
            opts.onRateLimited?.(parseRetryAfterSeconds(response.headers.get('retry-after')) ?? 1, apiErr)
          }
          throw apiErr
        }

        return response
      }

      const response = await executeDownload()

      const bytes = await response.arrayBuffer()
      const expectedSha = response.headers.get('x-export-sha256')?.toLowerCase() ?? null
      let sha256Verified = expectedSha === null
      if (expectedSha && globalThis.crypto?.subtle) {
        const digestBuf = await globalThis.crypto.subtle.digest('SHA-256', bytes)
        const actualSha = Array.from(new Uint8Array(digestBuf))
          .map(b => b.toString(16).padStart(2, '0'))
          .join('')
        sha256Verified = actualSha === expectedSha
        if (!sha256Verified) {
          throw new ApiError({
            status: 200,
            code: 'export.integrity_mismatch',
            message: `Export SHA-256 mismatch: expected ${expectedSha}, got ${actualSha}`,
          })
        }
      }

      const disposition = response.headers.get('content-disposition') ?? ''
      const match = /filename="?([^";]+)"?/i.exec(disposition)
      const filename = match?.[1] ?? 'export.dat'
      const countHeader = response.headers.get('x-export-count')
      const count = countHeader ? Number.parseInt(countHeader, 10) : null
      const contentType = response.headers.get('content-type') ?? 'application/octet-stream'

      return {
        blob: new Blob([bytes], { type: contentType }),
        filename,
        sha256: expectedSha,
        sha256Verified,
        count: Number.isFinite(count) ? count : null,
        contentType,
      }
    },
  }
}

function stableStringify(obj: Record<string, unknown> | undefined): string {
  if (!obj) return ''
  return Object.keys(obj)
    .sort()
    .map(k => `${encodeURIComponent(k)}=${encodeURIComponent(String(obj[k]))}`)
    .join('&')
}

function sleepWithAbort(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      clearTimeout(timer)
      reject(signal?.reason ?? new DOMException('Aborted', 'AbortError'))
    }
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}
