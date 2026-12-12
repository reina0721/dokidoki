import crypto from 'node:crypto'
import http from 'node:http'
import https from 'node:https'
import { parsePreferenceCookie } from '@dokidoki/config'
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

function deriveAesKey(secret: string): Buffer {
  return crypto.scryptSync(secret || 'dev-only-console-high-sec-ephemeral-secret', 'dk-console-hs-v1', 32)
}

export function sealHighSecCookie(payload: SealedHighSecPayload, secret: string): string {
  const key = deriveAesKey(secret)
  const iv = crypto.randomBytes(12)
  const cipher = crypto.createCipheriv('aes-256-gcm', key, iv)
  const plaintext = Buffer.from(JSON.stringify(payload), 'utf8')
  const ciphertext = Buffer.concat([cipher.update(plaintext), cipher.final()])
  const tag = cipher.getAuthTag()
  return Buffer.concat([iv, tag, ciphertext]).toString('base64url')
}

export function unsealHighSecCookie(raw: string | undefined, secret: string): SealedHighSecPayload | null {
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

export function setSealedHighSecCookie(event: H3Event, payload: SealedHighSecPayload, secret: string, ttlSeconds: number): void {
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

export function readSealedHighSec(event: H3Event, secret: string): SealedHighSecPayload | null {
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

export async function callBackendRaw(
  event: H3Event,
  opts: {
    targetPath: string
    method?: string
    body?: Buffer | string
    extraHeaders?: Record<string, string>
    omitCookies?: boolean
    includeQuery?: boolean
  },
): Promise<UpstreamResponse> {
  const config = useRuntimeConfig(event)
  const origin = String(config.backendOrigin || 'https://127.0.0.1:30000')
  const targetUrl = new URL(opts.targetPath, origin)
  const isLoopback =
    targetUrl.hostname === '127.0.0.1' ||
    targetUrl.hostname === 'localhost' ||
    targetUrl.hostname === '::1' ||
    targetUrl.hostname === '[::1]'
  const allowInsecure =
    process.env.NODE_ENV !== 'production' &&
    ((Boolean(config.allowInsecureBackendTls) && isLoopback) ||
      Boolean(config.allowInsecureNonLoopbackTls))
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
    // Strip Console-only cookies before forwarding to Go backend
    const filtered = rawCookie
      .split(';')
      .map(part => part.trim())
      .filter(part => part && !part.startsWith(`${HIGHSEC_COOKIE_NAME}=`) && !part.startsWith(`${PREFS_COOKIE_NAME}=`))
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

  const isHttps = targetUrl.protocol === 'https:'
  const transport = isHttps ? https : http

  return await new Promise<UpstreamResponse>((resolve) => {
    const req = transport.request(
      targetUrl,
      {
        method,
        headers,
        rejectUnauthorized: isHttps ? !allowInsecure : undefined,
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
          message: `Cannot reach backend at ${origin}: ${err.message}`,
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
    if (bodyBuf && bodyBuf.length > 0) {
      req.write(bodyBuf)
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

export function relayUpstreamResponse(event: H3Event, upstream: UpstreamResponse, forwardSetCookie = true) {
  setResponseStatus(event, upstream.status)
  for (const name of PASS_THROUGH_RESPONSE_HEADERS) {
    const val = upstream.headers[name]
    if (val !== undefined) {
      setResponseHeader(event, name, val)
    }
  }
  if (!upstream.headers['cache-control']) {
    setResponseHeader(event, 'cache-control', 'no-store')
  }
  if (forwardSetCookie && upstream.headers['set-cookie']) {
    const cookies = Array.isArray(upstream.headers['set-cookie'])
      ? upstream.headers['set-cookie']
      : [upstream.headers['set-cookie']]
    const adjusted = process.env.NODE_ENV === 'production'
      ? cookies
      : cookies.map(c => c.replace(/;\s*Secure/gi, ''))
    setResponseHeader(event, 'set-cookie', adjusted)
  }
  return send(event, upstream.body)
}
