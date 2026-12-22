import type { AuthSessionPort, BearerTokenSnapshot } from '@dokidoki/host-ports'
import {
  ApiError,
  normalizeEnvelopeError,
  type Envelope,
  type NormalizedPage,
  type PageMeta,
} from './errors.ts'
import { createTokenRefreshCoordinator } from './token-refresh-coordinator.ts'

export interface CommunityClientOptions {
  readonly baseURL?: string
  readonly authPort: AuthSessionPort
  readonly getLocale?: () => string
  readonly onUnauthorized?: (err: ApiError) => void
  readonly onAccountFrozen?: (err: ApiError) => void
  readonly onRateLimited?: (retryAfterSeconds: number, err: ApiError) => void
  readonly fetchImpl?: typeof fetch
  readonly refreshEndpoint?: string
  readonly deviceFingerprint?: () => string | undefined
}

export interface RequestOptions {
  readonly method?: 'GET' | 'HEAD' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  readonly query?: Readonly<Record<string, unknown>>
  readonly body?: unknown
  readonly headers?: Readonly<Record<string, string>>
  readonly signal?: AbortSignal
  readonly noDedup?: boolean
  readonly keepalive?: boolean
  readonly maxRetryAfterSeconds?: number
}

export interface CommunityClient {
  request<T>(path: string, options?: RequestOptions): Promise<Envelope<T>>
  requestData<T>(path: string, options?: RequestOptions): Promise<T>
  requestList<T>(path: string, options?: RequestOptions): Promise<NormalizedPage<T>>
  requestRaw<T>(path: string, options?: RequestOptions): Promise<T>
}

const FROZEN_ACCOUNT_CODES = new Set([
  'accounts.account_banned',
  'accounts.account_banned_until',
  'accounts.account_memorialized',
  'accounts.account_deactivating',
  'auth.account_frozen',
])

function sleepWithAbort(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason ?? new DOMException('Aborted', 'AbortError'))
      return
    }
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
  return {
    items,
    page: metaPage?.page ?? fallbackPage,
    pageSize: metaPage?.pageSize ?? fallbackPageSize,
    total: metaPage?.total ?? items.length,
    hasMore: metaPage ? Boolean(metaPage.hasMore ?? metaPage.hasNext) : false,
    nextCursor: metaPage?.nextCursor,
    notice: envelope.meta?.notice,
  }
}

function buildUrl(baseURL: string, path: string, query?: Readonly<Record<string, unknown>>): string {
  const cleanBase = baseURL.replace(/\/$/, '')
  const cleanPath = path.startsWith('/') ? path : `/${path}`
  const params = new URLSearchParams()
  if (query) {
    for (const [k, v] of Object.entries(query)) {
      if (v === undefined || v === null || v === '') continue
      if (Array.isArray(v)) {
        for (const entry of v) {
          if (entry !== undefined && entry !== null && entry !== '') {
            params.append(k, String(entry))
          }
        }
      } else {
        params.set(k, String(v))
      }
    }
  }
  const qs = params.toString()
  return qs ? `${cleanBase}${cleanPath}?${qs}` : `${cleanBase}${cleanPath}`
}

async function parseResponseBody(response: Response): Promise<unknown> {
  if (response.status === 204 || response.status === 205) return undefined
  const contentType = response.headers.get('content-type') ?? ''
  if (contentType.includes('application/json') || contentType.includes('+json')) {
    const text = await response.text()
    return text.trim() ? JSON.parse(text) : undefined
  }
  return response.text()
}

export function createCommunityClient(options: CommunityClientOptions): CommunityClient {
  const fetchFn = options.fetchImpl ?? globalThis.fetch.bind(globalThis)
  const baseURL = options.baseURL ?? ''
  const refreshEndpoint = options.refreshEndpoint ?? '/api/v1/auth/refresh'
  const inflightGets = new Map<string, Promise<unknown>>()

  const refreshCoordinator = createTokenRefreshCoordinator({
    authPort: options.authPort,
    onSessionRevoked: options.onUnauthorized,
    async executeRefresh(refreshToken: string): Promise<BearerTokenSnapshot> {
      const headers: Record<string, string> = {
        Accept: 'application/json',
        'Content-Type': 'application/json',
      }
      const platformHeader = options.authPort.getPlatformHeader()
      if (platformHeader) headers['X-Client-Platform'] = platformHeader
      const locale = options.getLocale?.()
      if (locale) headers['Accept-Language'] = locale

      const payload: Record<string, unknown> = { refreshToken }
      const fp = options.deviceFingerprint?.()
      if (fp) payload.deviceFingerprint = fp

      const res = await fetchFn(buildUrl(baseURL, refreshEndpoint), {
        method: 'POST',
        headers,
        body: JSON.stringify(payload),
        credentials: 'omit',
      })
      const parsed = await parseResponseBody(res)
      if (!res.ok) {
        throw normalizeEnvelopeError(res.status, parsed, res.headers, 'POST', refreshEndpoint)
      }
      const data = (parsed as Envelope<BearerTokenSnapshot>)?.data
      if (!data?.accessToken || !data?.refreshToken) {
        throw new ApiError({
          status: 500,
          code: 'auth.malformed_refresh_response',
          message: 'Refresh endpoint did not return rotated token pair.',
          method: 'POST',
          path: refreshEndpoint,
        })
      }
      return data
    },
  })

  async function execWithPolicy<T>(
    path: string,
    reqOptions: RequestOptions,
    rawMode: boolean,
  ): Promise<T> {
    const method = reqOptions.method ?? 'GET'
    const url = buildUrl(baseURL, path, reqOptions.query)
    const maxRetryAfter = reqOptions.maxRetryAfterSeconds ?? 5

    const sendOnce = async (hasRefreshedBearer: boolean, rateRetryCount: number): Promise<T> => {
      const headers: Record<string, string> = {
        Accept: 'application/json',
        ...reqOptions.headers,
      }
      const locale = options.getLocale?.()
      if (locale && !headers['Accept-Language']) {
        headers['Accept-Language'] = locale
      }
      const platformHeader = options.authPort.getPlatformHeader()
      if (platformHeader && !headers['X-Client-Platform']) {
        headers['X-Client-Platform'] = platformHeader
      }

      let usedBearerToken: string | undefined
      if (options.authPort.tokenDelivery === 'bearer' && !headers.Authorization) {
        const snapshot = await options.authPort.readBearerSnapshot()
        if (snapshot?.accessToken) {
          usedBearerToken = snapshot.accessToken
          headers.Authorization = `Bearer ${snapshot.accessToken}`
        }
      }

      let bodyInit: BodyInit | undefined
      if (reqOptions.body !== undefined) {
        if (
          typeof reqOptions.body === 'string'
          || reqOptions.body instanceof FormData
          || reqOptions.body instanceof URLSearchParams
          || reqOptions.body instanceof Blob
          || reqOptions.body instanceof ArrayBuffer
        ) {
          bodyInit = reqOptions.body
        } else {
          if (!headers['Content-Type']) headers['Content-Type'] = 'application/json'
          bodyInit = JSON.stringify(reqOptions.body)
        }
      }

      let response: Response
      try {
        response = await fetchFn(url, {
          method,
          headers,
          body: bodyInit,
          signal: reqOptions.signal,
          keepalive: reqOptions.keepalive,
          credentials: options.authPort.tokenDelivery === 'cookie' ? 'include' : 'omit',
        })
      } catch (err) {
        if ((err as { name?: string })?.name === 'AbortError') throw err
        throw new ApiError({
          status: 0,
          code: 'http.network_error',
          message: err instanceof Error ? err.message : 'Network request failed',
          method,
          path,
        })
      }

      const parsed = await parseResponseBody(response)
      if (!response.ok) {
        const apiErr = normalizeEnvelopeError(response.status, parsed, response.headers, method, path)
        if (
          apiErr.status === 401
          && options.authPort.tokenDelivery === 'bearer'
          && !hasRefreshedBearer
          && path !== refreshEndpoint
          && usedBearerToken
        ) {
          const nextAccessToken = await refreshCoordinator.refreshAfterUnauthorized(usedBearerToken)
          if (nextAccessToken) {
            return sendOnce(true, rateRetryCount)
          }
        }
        if (apiErr.status === 401) {
          options.onUnauthorized?.(apiErr)
        } else if (apiErr.status === 403 && FROZEN_ACCOUNT_CODES.has(apiErr.code)) {
          options.onAccountFrozen?.(apiErr)
        } else if (apiErr.status === 429) {
          const waitSeconds = apiErr.retryAfterSeconds ?? 1
          options.onRateLimited?.(waitSeconds, apiErr)
          if (
            method === 'GET'
            && rateRetryCount < 1
            && waitSeconds <= maxRetryAfter
            && !reqOptions.signal?.aborted
          ) {
            await sleepWithAbort(waitSeconds * 1000 + Math.floor(Math.random() * 200), reqOptions.signal)
            return sendOnce(hasRefreshedBearer, rateRetryCount + 1)
          }
        }
        throw apiErr
      }

      if (rawMode) return parsed as T
      return (parsed === undefined || parsed === null ? ({ data: undefined } as T) : (parsed as T))
    }

    return sendOnce(false, 0)
  }

  const request = async <T>(path: string, reqOptions: RequestOptions = {}): Promise<Envelope<T>> => {
    const method = reqOptions.method ?? 'GET'
    const canDedup = method === 'GET' && !reqOptions.noDedup && !reqOptions.signal
    if (!canDedup) {
      return execWithPolicy<Envelope<T>>(path, reqOptions, false)
    }
    const dedupKey = `${options.getLocale?.() ?? ''}:${buildUrl(baseURL, path, reqOptions.query)}`
    const existing = inflightGets.get(dedupKey)
    if (existing) return existing as Promise<Envelope<T>>
    const task = execWithPolicy<Envelope<T>>(path, reqOptions, false).finally(() => {
      inflightGets.delete(dedupKey)
    })
    inflightGets.set(dedupKey, task)
    return task
  }

  return {
    request,
    async requestData<T>(path: string, reqOptions?: RequestOptions): Promise<T> {
      const envelope = await request<T>(path, reqOptions)
      return envelope.data
    },
    async requestList<T>(path: string, reqOptions?: RequestOptions): Promise<NormalizedPage<T>> {
      const envelope = await request<unknown>(path, reqOptions)
      const q = reqOptions?.query ?? {}
      const page = typeof q.page === 'number' ? q.page : 1
      const pageSize = typeof q.pageSize === 'number' ? q.pageSize : 20
      return normalizeListEnvelope<T>(envelope, page, pageSize)
    },
    requestRaw<T>(path: string, reqOptions: RequestOptions = {}): Promise<T> {
      return execWithPolicy<T>(path, reqOptions, true)
    },
  }
}
