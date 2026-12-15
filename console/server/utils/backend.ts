import crypto from 'node:crypto'
import http from 'node:http'
import https from 'node:https'
import { parsePreferenceCookie } from '~/sdk'
import type { H3Event } from 'h3'
import {
  deleteCookie,
  getCookie,
  getHeader,
  getQuery,
  readRawBody,
  send,
  setCookie,
  setResponseHeader,
  setResponseStatus,
} from 'h3'

export const HIGHSEC_COOKIE_NAME = 'dk_console_hs'
export const PREFS_COOKIE_NAME = 'dk_console_prefs'

export interface SealedHighSecPayload {
  token: string
  nonce: string
  expiresAt: string
}

export interface UpstreamResponse {
  status: number
  headers: http.IncomingHttpHeaders
  body: Buffer
}

const derivedAesKeyCache = new Map<string, Buffer>()
let ephemeralProcessSecret: string | null = null
let warnedMissingProdSecret = false

/**
 * Resolves the High-Security cookie encryption secret without any hardcoded static string:
 * - Explicit `DOKIDOKI_HIGHSEC_SECRET` / `config.highSecSessionSecret` (>= 16 chars) wins.
 * - `CLUSTER_MODE=stateless_ha` or `DOKIDOKI_REQUIRE_HIGHSEC_SECRET=1` fails fast when unset.
 * - Single-node / local dev generates a per-process 256-bit random secret once at boot.
 */
export function resolveHighSecSecret(configuredSecret?: string | null): string {
  const candidate = (configuredSecret || process.env.DOKIDOKI_HIGHSEC_SECRET || '').trim()
  if (candidate.length >= 16) {
    return candidate
  }
  if (candidate.length > 0) {
    throw new Error('DOKIDOKI_HIGHSEC_SECRET must be at least 16 characters when configured')
  }
  if (
    process.env.CLUSTER_MODE === 'stateless_ha'
    || process.env.DOKIDOKI_REQUIRE_HIGHSEC_SECRET === '1'
  ) {
    throw new Error(
      'DOKIDOKI_HIGHSEC_SECRET (>= 16 chars) is required when CLUSTER_MODE=stateless_ha or DOKIDOKI_REQUIRE_HIGHSEC_SECRET=1',
    )
  }
  if (!ephemeralProcessSecret) {
    ephemeralProcessSecret = crypto.randomBytes(32).toString('base64url')
    if (process.env.NODE_ENV === 'production' && !warnedMissingProdSecret) {
      warnedMissingProdSecret = true
      console.warn(
        '[dokidoki-console] DOKIDOKI_HIGHSEC_SECRET is unset in production; generated an ephemeral per-process High-Sec secret.',
      )
    }
  }
  return ephemeralProcessSecret
}

export function deriveAesKey(secret?: string | null): Buffer {
  const effective = resolveHighSecSecret(secret)
  const cached = derivedAesKeyCache.get(effective)
  if (cached) return cached
  const derived = crypto.scryptSync(effective, 'dk-console-hs-v1', 32)
  if (derivedAesKeyCache.size >= 8) {
    derivedAesKeyCache.clear()
  }
  derivedAesKeyCache.set(effective, derived)
  return derived
}

export function resetHighSecSecretStateForTest(): void {
  derivedAesKeyCache.clear()
  ephemeralProcessSecret = null
  warnedMissingProdSecret = false
}

export function sealHighSecCookie(payload: SealedHighSecPayload, secret?: string | null): string {
  const key = deriveAesKey(secret)
  const iv = crypto.randomBytes(12)
  const cipher = crypto.createCipheriv('aes-256-gcm', key, iv)
  const plaintext = Buffer.from(JSON.stringify(payload), 'utf8')
  const ciphertext = Buffer.concat([cipher.update(plaintext), cipher.final()])
  const tag = cipher.getAuthTag()
  return Buffer.concat([iv, tag, ciphertext]).toString('base64url')
}

export function unsealHighSecCookie(raw: string | undefined, secret?: string | null): SealedHighSecPayload | null {
  if (!raw) return null
  try {
    const buf = Buffer.from(raw, 'base64url')
    if (buf.length <= 28) return null
    const iv = buf.subarray(0, 12)
    const tag = buf.subarray(12, 28)
    const ciphertext = buf.subarray(28)
    const key = deriveAesKey(secret)
    const decipher = crypto.createDecipheriv('aes-256-gcm', key, iv)
    decipher.setAuthTag(tag)
    const plain = Buffer.concat([decipher.update(ciphertext), decipher.final()]).toString('utf8')
    const parsed = JSON.parse(plain) as SealedHighSecPayload
    if (!parsed.token || !parsed.nonce || !parsed.expiresAt) return null
    if (Date.parse(parsed.expiresAt) <= Date.now()) return null
    return parsed
  } catch {
    return null
  }
}

export function setSealedHighSecCookie(
  event: H3Event,
  payload: SealedHighSecPayload,
  secret: string | undefined,
  ttlSeconds: number,
): void {
  const sealed = sealHighSecCookie(payload, secret)
  setCookie(event, HIGHSEC_COOKIE_NAME, sealed, {
    httpOnly: true,
    sameSite: 'strict',
    secure: process.env.NODE_ENV === 'production',
    path: '/_console/high-sec',
    maxAge: ttlSeconds,
  })
}

export function clearSealedHighSecCookie(event: H3Event): void {
  deleteCookie(event, HIGHSEC_COOKIE_NAME, {
    path: '/_console/high-sec',
  })
}

export function readSealedHighSec(event: H3Event, secret?: string | null): SealedHighSecPayload | null {
  const raw = getCookie(event, HIGHSEC_COOKIE_NAME)
  return unsealHighSecCookie(raw, secret)
}

export function assertSameOriginHighSec(event: H3Event): string | null {
  const secFetchSite = getHeader(event, 'sec-fetch-site')
  if (secFetchSite && secFetchSite !== 'same-origin' && secFetchSite !== 'none') {
    return 'Cross-site request rejected for High-Security route'
  }
  const host = getHeader(event, 'host')
  const origin = getHeader(event, 'origin')
  if (origin && host) {
    try {
      const parsed = new URL(origin)
      if (parsed.host !== host) {
        return 'Origin mismatch on High-Security route'
      }
    } catch {
      return 'Invalid Origin header'
    }
  }
  return null
}

export interface BackendCallOptions {
  targetPath: string
  method?: string
  body?: Buffer | string
  extraHeaders?: Record<string, string>
  omitCookies?: boolean
  includeQuery?: boolean
  backendOrigin?: string
  allowInsecureBackendTls?: boolean
  allowInsecureNonLoopbackTls?: boolean
}

interface PreparedBackendRequest {
  origin: string
  targetUrl: URL
  method: string
  headers: Record<string, string>
  bodyBuf?: Buffer
  isHttps: boolean
  allowInsecure: boolean
}

function resolveBackendRuntimeConfig(event: H3Event, opts: BackendCallOptions) {
  if (opts.backendOrigin) {
    return {
      backendOrigin: opts.backendOrigin,
      allowInsecureBackendTls: Boolean(opts.allowInsecureBackendTls),
      allowInsecureNonLoopbackTls: Boolean(opts.allowInsecureNonLoopbackTls),
    }
  }
  const config = useRuntimeConfig(event)
  return {
    backendOrigin: String(config.backendOrigin || 'https://127.0.0.1:30000'),
    allowInsecureBackendTls: Boolean(config.allowInsecureBackendTls),
    allowInsecureNonLoopbackTls: Boolean(config.allowInsecureNonLoopbackTls),
  }
}

async function prepareBackendRequest(
  event: H3Event,
  opts: BackendCallOptions,
): Promise<PreparedBackendRequest> {
  const cfg = resolveBackendRuntimeConfig(event, opts)
  const origin = cfg.backendOrigin
  const targetUrl = new URL(opts.targetPath, origin)
  const isLoopback =
    targetUrl.hostname === '127.0.0.1'
    || targetUrl.hostname === 'localhost'
    || targetUrl.hostname === '::1'
    || targetUrl.hostname === '[::1]'
  const allowInsecure =
    process.env.NODE_ENV !== 'production'
    && ((cfg.allowInsecureBackendTls && isLoopback) || cfg.allowInsecureNonLoopbackTls)

  if (opts.includeQuery !== false) {
    const query = getQuery(event)
    for (const [k, v] of Object.entries(query)) {
      if (Array.isArray(v)) {
        for (const item of v) targetUrl.searchParams.append(k, String(item))
      } else if (v !== undefined && v !== null) {
        targetUrl.searchParams.set(k, String(v))
      }
    }
  }

  const method = (opts.method || event.method || 'GET').toUpperCase()
  const headers: Record<string, string> = {}

  const forwardHeaderNames = [
    'accept',
    'accept-language',
    'content-type',
    'if-none-match',
    'if-modified-since',
    'last-event-id',
    'origin',
    'range',
    'sec-fetch-site',
    'user-agent',
    'x-request-id',
  ]
  for (const name of forwardHeaderNames) {
    const val = getHeader(event, name)
    if (val) headers[name] = val
  }

  const remoteAddr = event.node.req.socket?.remoteAddress
  const priorForwardedFor = getHeader(event, 'x-forwarded-for')
  if (remoteAddr) {
    headers['x-forwarded-for'] = priorForwardedFor
      ? `${priorForwardedFor}, ${remoteAddr}`
      : remoteAddr
  } else if (priorForwardedFor) {
    headers['x-forwarded-for'] = priorForwardedFor
  }

  const rawCookie = getHeader(event, 'cookie')
  if (!headers['accept-language'] && rawCookie) {
    const cookiePrefs = parsePreferenceCookie(rawCookie, PREFS_COOKIE_NAME)
    if (cookiePrefs?.locale) {
      headers['accept-language'] = cookiePrefs.locale
    }
  }

  if (!opts.omitCookies && rawCookie) {
    const filtered = rawCookie
      .split(';')
      .map(part => part.trim())
      .filter(
        part =>
          part
          && !part.startsWith(`${HIGHSEC_COOKIE_NAME}=`)
          && !part.startsWith(`${PREFS_COOKIE_NAME}=`),
      )
      .join('; ')
    if (filtered) headers.cookie = filtered
  }

  if (opts.extraHeaders) {
    for (const [k, v] of Object.entries(opts.extraHeaders)) {
      headers[k.toLowerCase()] = v
    }
  }

  let bodyBuf: Buffer | undefined
  if (opts.body !== undefined) {
    bodyBuf = Buffer.isBuffer(opts.body) ? opts.body : Buffer.from(opts.body, 'utf8')
  } else if (method !== 'GET' && method !== 'HEAD') {
    const raw = await readRawBody(event, false)
    if (raw && raw.length > 0) {
      bodyBuf = Buffer.isBuffer(raw) ? raw : Buffer.from(raw)
    }
  }

  if (bodyBuf && bodyBuf.length > 0) {
    headers['content-length'] = String(bodyBuf.length)
  }

  return {
    origin,
    targetUrl,
    method,
    headers,
    bodyBuf,
    isHttps: targetUrl.protocol === 'https:',
    allowInsecure,
  }
}

export async function callBackendRaw(
  event: H3Event,
  opts: BackendCallOptions,
): Promise<UpstreamResponse> {
  const prepared = await prepareBackendRequest(event, opts)
  const transport = prepared.isHttps ? https : http

  return await new Promise<UpstreamResponse>((resolve) => {
    const req = transport.request(
      prepared.targetUrl,
      {
        method: prepared.method,
        headers: prepared.headers,
        rejectUnauthorized: prepared.isHttps ? !prepared.allowInsecure : undefined,
        timeout: 30_000,
      },
      (res) => {
        const chunks: Buffer[] = []
        res.on('data', chunk => chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)))
        res.on('end', () => {
          resolve({
            status: res.statusCode ?? 502,
            headers: res.headers,
            body: Buffer.concat(chunks),
          })
        })
      },
    )

    req.on('error', (err: Error) => {
      const payload = JSON.stringify({
        error: {
          code: 'proxy.upstream_unreachable',
          message: `Cannot reach backend at ${prepared.origin}: ${err.message}`,
        },
      })
      resolve({
        status: 502,
        headers: { 'content-type': 'application/json; charset=utf-8' },
        body: Buffer.from(payload, 'utf8'),
      })
    })
    req.on('timeout', () => {
      req.destroy(new Error('Upstream backend request timed out'))
    })
    if (prepared.bodyBuf && prepared.bodyBuf.length > 0) {
      req.write(prepared.bodyBuf)
    }
    req.end()
  })
}

const PASS_THROUGH_RESPONSE_HEADERS = [
  'content-type',
  'content-language',
  'content-disposition',
  'cache-control',
  'etag',
  'retry-after',
  'x-request-id',
  'x-export-sha256',
  'x-export-count',
  'x-ratelimit-remaining',
  'x-ratelimit-reset',
]

function applyUpstreamHeaders(
  event: H3Event,
  status: number,
  upstreamHeaders: http.IncomingHttpHeaders,
  forwardSetCookie: boolean,
): void {
  setResponseStatus(event, status)
  for (const name of PASS_THROUGH_RESPONSE_HEADERS) {
    const val = upstreamHeaders[name]
    if (val !== undefined) {
      setResponseHeader(event, name, val)
    }
  }
  if (!upstreamHeaders['cache-control']) {
    setResponseHeader(event, 'cache-control', 'no-store')
  }
  if (forwardSetCookie && upstreamHeaders['set-cookie']) {
    const cookies = Array.isArray(upstreamHeaders['set-cookie'])
      ? upstreamHeaders['set-cookie']
      : [upstreamHeaders['set-cookie']]
    const adjusted =
      process.env.NODE_ENV === 'production'
        ? cookies
        : cookies.map(c => c.replace(/;\s*Secure/gi, ''))
    setResponseHeader(event, 'set-cookie', adjusted)
  }
}

export function isStreamingResponseCandidate(
  status: number,
  requestAcceptHeader: string | undefined,
  upstreamHeaders: http.IncomingHttpHeaders,
): { stream: boolean; isSse: boolean } {
  if (status < 200 || status >= 300) {
    return { stream: false, isSse: false }
  }
  const accept = (requestAcceptHeader || '').toLowerCase()
  const contentType = String(upstreamHeaders['content-type'] || '').toLowerCase()
  const disposition = String(upstreamHeaders['content-disposition'] || '').toLowerCase()

  const isSse =
    contentType.startsWith('text/event-stream')
    || (accept.includes('text/event-stream') && !contentType.includes('application/json'))

  const isAttachmentOrExport =
    disposition.includes('attachment')
    || upstreamHeaders['x-export-sha256'] !== undefined
    || contentType.startsWith('application/x-ndjson')
    || contentType.startsWith('text/csv')
    || contentType.startsWith('application/zip')
    || contentType.startsWith('application/octet-stream')

  return {
    stream: isSse || isAttachmentOrExport,
    isSse,
  }
}

export interface ProxyBackendStreamOptions extends BackendCallOptions {
  forwardSetCookie?: boolean
  connectTimeoutMs?: number
  bodyTimeoutMs?: number
  onUpstreamStatus?: (status: number) => void
}

/**
 * Proxies an HTTP request to the Go backend with automatic zero-buffering streaming
 * for SSE (`text/event-stream`) and attachment/export downloads (`content-disposition: attachment`,
 * `x-export-sha256`, NDJSON, CSV, ZIP), while buffering ordinary short JSON responses cleanly.
 */
export async function proxyBackendStream(
  event: H3Event,
  opts: ProxyBackendStreamOptions,
): Promise<unknown> {
  const prepared = await prepareBackendRequest(event, opts)
  const transport = prepared.isHttps ? https : http
  const forwardSetCookie = opts.forwardSetCookie ?? true
  const connectTimeoutMs = opts.connectTimeoutMs ?? 30_000
  const bodyTimeoutMs = opts.bodyTimeoutMs ?? 30_000

  return await new Promise<unknown>((resolve) => {
    let settled = false
    let streamingStarted = false
    let upstreamEnded = false

    const finish = (val?: unknown) => {
      if (settled) return
      settled = true
      cleanupClientListeners()
      resolve(val)
    }

    const req = transport.request(
      prepared.targetUrl,
      {
        method: prepared.method,
        headers: prepared.headers,
        rejectUnauthorized: prepared.isHttps ? !prepared.allowInsecure : undefined,
      },
      (res) => {
        clearTimeout(headerTimer)
        const status = res.statusCode ?? 502
        opts.onUpstreamStatus?.(status)

        const { stream, isSse } = isStreamingResponseCandidate(
          status,
          prepared.headers.accept,
          res.headers,
        )

        if (stream) {
          streamingStarted = true
          req.setTimeout(0)
          res.socket?.setTimeout(0)
          res.socket?.setNoDelay?.(true)
          event.node.res.socket?.setTimeout(0)
          event.node.res.socket?.setNoDelay?.(true)

          applyUpstreamHeaders(event, status, res.headers, forwardSetCookie)
          if (isSse) {
            setResponseHeader(
              event,
              'content-type',
              res.headers['content-type'] || 'text/event-stream; charset=utf-8',
            )
            setResponseHeader(event, 'cache-control', 'no-cache, no-store, must-revalidate')
            setResponseHeader(event, 'x-accel-buffering', 'no')
            if (event.node.req.httpVersionMajor === 1) {
              setResponseHeader(event, 'connection', 'keep-alive')
            }
          }

          event.node.res.flushHeaders?.()

          res.on('data', (chunk) => {
            const ok = event.node.res.write(chunk)
            const flushable = event.node.res as unknown as { flush?: () => void }
            flushable.flush?.()
            if (!ok) {
              res.pause()
              event.node.res.once('drain', () => res.resume())
            }
          })

          res.on('end', () => {
            upstreamEnded = true
            if (!event.node.res.writableEnded) {
              event.node.res.end()
            }
            finish()
          })

          res.on('error', () => {
            if (!event.node.res.destroyed) {
              event.node.res.destroy()
            }
            finish()
          })
          return
        }

        // Non-streaming JSON / control response path
        const bodyTimer = setTimeout(() => {
          req.destroy(new Error('Upstream backend response body timed out'))
        }, bodyTimeoutMs)

        const chunks: Buffer[] = []
        res.on('data', chunk => chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)))
        res.on('end', () => {
          clearTimeout(bodyTimer)
          upstreamEnded = true
          finish(
            relayUpstreamResponse(
              event,
              {
                status,
                headers: res.headers,
                body: Buffer.concat(chunks),
              },
              forwardSetCookie,
            ),
          )
        })
        res.on('error', (err) => {
          clearTimeout(bodyTimer)
          const payload = JSON.stringify({
            error: {
              code: 'proxy.upstream_unreachable',
              message: `Upstream read failed from ${prepared.origin}: ${err.message}`,
            },
          })
          finish(
            relayUpstreamResponse(
              event,
              {
                status: 502,
                headers: { 'content-type': 'application/json; charset=utf-8' },
                body: Buffer.from(payload, 'utf8'),
              },
              false,
            ),
          )
        })
      },
    )

    const headerTimer = setTimeout(() => {
      req.destroy(new Error('Upstream backend connect/header timed out'))
    }, connectTimeoutMs)

    const onClientClose = () => {
      if (!upstreamEnded) {
        req.destroy()
      }
      if (streamingStarted) {
        finish()
      }
    }

    const cleanupClientListeners = () => {
      clearTimeout(headerTimer)
      event.node.req.off('aborted', onClientClose)
      event.node.res.off('close', onClientClose)
    }

    event.node.req.on('aborted', onClientClose)
    event.node.res.on('close', onClientClose)

    req.on('error', (err: Error) => {
      clearTimeout(headerTimer)
      if (streamingStarted || event.node.res.headersSent) {
        if (!event.node.res.destroyed) {
          event.node.res.destroy()
        }
        finish()
        return
      }
      const payload = JSON.stringify({
        error: {
          code: 'proxy.upstream_unreachable',
          message: `Cannot reach backend at ${prepared.origin}: ${err.message}`,
        },
      })
      finish(
        relayUpstreamResponse(
          event,
          {
            status: 502,
            headers: { 'content-type': 'application/json; charset=utf-8' },
            body: Buffer.from(payload, 'utf8'),
          },
          false,
        ),
      )
    })

    if (prepared.bodyBuf && prepared.bodyBuf.length > 0) {
      req.write(prepared.bodyBuf)
    }
    req.end()
  })
}

export function relayUpstreamResponse(
  event: H3Event,
  upstream: UpstreamResponse,
  forwardSetCookie = true,
) {
  applyUpstreamHeaders(event, upstream.status, upstream.headers, forwardSetCookie)
  return send(event, upstream.body)
}
