import crypto from 'node:crypto'
import http from 'node:http'
import https from 'node:https'
import net from 'node:net'
import { parsePreferenceCookie } from '~/sdk'
import type { H3Event } from 'h3'
import {
  deleteCookie,
  getCookie,
  getHeader,
  getQuery,
  send,
  setCookie,
  setResponseHeader,
  setResponseStatus,
} from 'h3'

export const HIGHSEC_COOKIE_NAME = 'dk_console_hs'
export const PREFS_COOKIE_NAME = 'dk_console_prefs'
export const BACKEND_SESSION_COOKIE_NAME = 'dokidoki_session'
export const MAX_AUTH_JSON_BODY_BYTES = 64 * 1024

const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

const DEFAULT_TRUSTED_PROXY_CIDRS = [
  '127.0.0.0/8',
  '::1/128',
  '10.0.0.0/8',
  '172.16.0.0/12',
  '192.168.0.0/16',
] as const

export interface SealedHighSecPayload {
  token: string
  nonce: string
  expiresAt: string
  /** Optional SHA-256 fingerprint of the active `dokidoki_session` cookie binding High-Sec to one session */
  sessionFingerprint?: string
}

export interface UpstreamResponse {
  status: number
  headers: http.IncomingHttpHeaders
  body: Buffer
}

export class HighSecConfigError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'HighSecConfigError'
  }
}

export class BackendPathTraversalError extends Error {
  readonly status: 400 | 403
  readonly code: string

  constructor(status: 400 | 403, code: string, message: string) {
    super(message)
    this.name = 'BackendPathTraversalError'
    this.status = status
    this.code = code
  }
}

interface RuntimeConfigLike {
  backendOrigin?: unknown
  allowInsecureBackendTls?: unknown
  allowInsecureNonLoopbackTls?: unknown
  highSecSessionSecret?: unknown
  highSecTtlSeconds?: unknown
}

function tryUseRuntimeConfig(event?: H3Event): RuntimeConfigLike | undefined {
  const fn = (globalThis as unknown as { useRuntimeConfig?: (e?: H3Event) => RuntimeConfigLike })
    .useRuntimeConfig
  if (typeof fn === 'function') {
    try {
      return fn(event)
    } catch {
      return undefined
    }
  }
  return undefined
}

const derivedAesKeyCache = new Map<string, Buffer>()
const DEV_HIGHSEC_SECRET_GLOBAL_KEY = '__dokidokiConsoleDevHighSecSecret__'
let ephemeralProcessSecret: string | null = null

function getGlobalDevHighSecSecret(): string | null {
  const val = (globalThis as Record<string, unknown>)[DEV_HIGHSEC_SECRET_GLOBAL_KEY]
  return typeof val === 'string' && val.length >= 32 ? val : null
}

function setGlobalDevHighSecSecret(secret: string | null): void {
  const store = globalThis as Record<string, unknown>
  if (secret === null) {
    delete store[DEV_HIGHSEC_SECRET_GLOBAL_KEY]
  } else {
    store[DEV_HIGHSEC_SECRET_GLOBAL_KEY] = secret
  }
}

let cachedTrustedProxyKey: string | null = null
let cachedTrustedProxyList: net.BlockList | null = null

/**
 * Resolves the High-Security cookie encryption secret without any hardcoded static string:
 * - Explicit `configuredSecret` or `DOKIDOKI_HIGHSEC_SECRET` (>= 16 chars) wins.
 * - `CLUSTER_MODE=stateless_ha` or `DOKIDOKI_REQUIRE_HIGHSEC_SECRET=1` always fails fast when unset.
 * - `NODE_ENV=production` refuses ephemeral per-process secrets unless `DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC=1`
 *   or `CLUSTER_MODE=single_node` is explicitly set.
 * - Local dev / test / explicit single-node generates a per-process 256-bit random secret once at boot.
 */
export function resolveHighSecSecret(configuredSecret?: string | null): string {
  const explicit = typeof configuredSecret === 'string' ? configuredSecret.trim() : ''
  const envSecret = (process.env.DOKIDOKI_HIGHSEC_SECRET || '').trim()
  const candidate = explicit || envSecret

  if (candidate.length >= 16) {
    return candidate
  }
  if (candidate.length > 0) {
    throw new HighSecConfigError(
      'DOKIDOKI_HIGHSEC_SECRET must be at least 16 characters when configured',
    )
  }
  if (
    process.env.CLUSTER_MODE === 'stateless_ha'
    || process.env.DOKIDOKI_REQUIRE_HIGHSEC_SECRET === '1'
  ) {
    throw new HighSecConfigError(
      'DOKIDOKI_HIGHSEC_SECRET (>= 16 chars) is required when CLUSTER_MODE=stateless_ha or DOKIDOKI_REQUIRE_HIGHSEC_SECRET=1',
    )
  }
  if (
    process.env.NODE_ENV === 'production'
    && process.env.DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC !== '1'
    && process.env.CLUSTER_MODE !== 'single_node'
  ) {
    throw new HighSecConfigError(
      'DOKIDOKI_HIGHSEC_SECRET (>= 16 chars) must be set in production for multi-replica High-Security session safety (or explicitly set CLUSTER_MODE=single_node / DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC=1 for single-instance deployments)',
    )
  }
  if (!ephemeralProcessSecret) {
    ephemeralProcessSecret = getGlobalDevHighSecSecret() ?? crypto.randomBytes(32).toString('base64url')
    setGlobalDevHighSecSecret(ephemeralProcessSecret)
  }
  return ephemeralProcessSecret
}

export function resolveRuntimeHighSecSecret(event?: H3Event): string {
  const envSecret = (process.env.DOKIDOKI_HIGHSEC_SECRET || '').trim()
  if (envSecret) {
    return resolveHighSecSecret(envSecret)
  }
  const cfg = tryUseRuntimeConfig(event)
  return resolveHighSecSecret(String(cfg?.highSecSessionSecret || ''))
}

export function resolveRuntimeHighSecTtlSeconds(event?: H3Event): number {
  const envTtl = Number.parseInt(process.env.DOKIDOKI_HIGHSEC_TTL_SECONDS || '', 10)
  if (Number.isFinite(envTtl) && envTtl > 0) {
    return envTtl
  }
  const cfg = tryUseRuntimeConfig(event)
  const cfgTtl = Number(cfg?.highSecTtlSeconds || 0)
  return Number.isFinite(cfgTtl) && cfgTtl > 0 ? cfgTtl : 900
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
  setGlobalDevHighSecSecret(null)
  cachedTrustedProxyKey = null
  cachedTrustedProxyList = null
}

export function computeAuthSessionFingerprint(event: H3Event): string | null {
  const raw = getCookie(event, BACKEND_SESSION_COOKIE_NAME)?.trim()
  if (!raw) return null
  return crypto.createHash('sha256').update(raw).digest('base64url')
}

export function isHighSecSessionBindingValid(
  event: H3Event,
  sealed: SealedHighSecPayload,
): boolean {
  if (!sealed.sessionFingerprint) {
    return true
  }
  const current = computeAuthSessionFingerprint(event)
  if (!current || current.length !== sealed.sessionFingerprint.length) {
    return false
  }
  return crypto.timingSafeEqual(
    Buffer.from(current, 'utf8'),
    Buffer.from(sealed.sessionFingerprint, 'utf8'),
  )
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

export function unsealHighSecCookie(
  raw: string | undefined,
  secret?: string | null,
): SealedHighSecPayload | null {
  const key = deriveAesKey(secret)
  if (!raw) return null
  try {
    const buf = Buffer.from(raw, 'base64url')
    if (buf.length <= 28) return null
    const iv = buf.subarray(0, 12)
    const tag = buf.subarray(12, 28)
    const ciphertext = buf.subarray(28)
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

export function readSealedHighSec(
  event: H3Event,
  secret?: string | null,
): SealedHighSecPayload | null {
  const raw = getCookie(event, HIGHSEC_COOKIE_NAME)
  return unsealHighSecCookie(raw, secret)
}

function maskIpv4Network(ip: string, prefix: number): string {
  const parts = ip.split('.').map(n => Number.parseInt(n, 10))
  const num =
    (((parts[0] ?? 0) << 24)
      | ((parts[1] ?? 0) << 16)
      | ((parts[2] ?? 0) << 8)
      | (parts[3] ?? 0))
    >>> 0
  const mask = prefix === 0 ? 0 : (~0 << (32 - prefix)) >>> 0
  const netNum = (num & mask) >>> 0
  return [
    (netNum >>> 24) & 255,
    (netNum >>> 16) & 255,
    (netNum >>> 8) & 255,
    netNum & 255,
  ].join('.')
}

export function normalizeIpAddress(raw?: string | null): string | null {
  if (!raw) return null
  let trimmed = raw.trim()
  if (!trimmed || trimmed.includes('%')) return null
  if (trimmed.startsWith('[') && trimmed.endsWith(']')) {
    trimmed = trimmed.slice(1, -1)
  }
  if (trimmed.toLowerCase().startsWith('::ffff:')) {
    const v4Candidate = trimmed.slice(7)
    if (net.isIPv4(v4Candidate)) {
      return v4Candidate
    }
  }
  return net.isIP(trimmed) !== 0 ? trimmed : null
}

function addEntryToBlockList(list: net.BlockList, rawEntry: string): void {
  const entry = rawEntry.trim()
  if (!entry) return
  const slashIdx = entry.indexOf('/')
  if (slashIdx === -1) {
    const ip = normalizeIpAddress(entry)
    if (!ip) return
    const family = net.isIP(ip)
    if (family === 4) list.addAddress(ip, 'ipv4')
    else if (family === 6) list.addAddress(ip, 'ipv6')
    return
  }

  const ipPart = normalizeIpAddress(entry.slice(0, slashIdx))
  const prefix = Number.parseInt(entry.slice(slashIdx + 1), 10)
  if (!ipPart || !Number.isInteger(prefix)) return
  const family = net.isIP(ipPart)
  try {
    if (family === 4 && prefix >= 0 && prefix <= 32) {
      list.addSubnet(maskIpv4Network(ipPart, prefix), prefix, 'ipv4')
    } else if (family === 6 && prefix >= 0 && prefix <= 128) {
      list.addSubnet(ipPart, prefix, 'ipv6')
    }
  } catch {
    // Ignore malformed custom CIDR token
  }
}

function getTrustedProxyBlockList(): net.BlockList {
  const rawEnv = (process.env.DOKIDOKI_TRUSTED_PROXIES || '').trim()
  const cacheKey = rawEnv || '__default__'
  if (cachedTrustedProxyKey === cacheKey && cachedTrustedProxyList) {
    return cachedTrustedProxyList
  }

  const list = new net.BlockList()
  if (!rawEnv) {
    for (const cidr of DEFAULT_TRUSTED_PROXY_CIDRS) {
      addEntryToBlockList(list, cidr)
    }
  } else if (!['none', 'off', 'false', '0'].includes(rawEnv.toLowerCase())) {
    for (const token of rawEnv.split(',')) {
      addEntryToBlockList(list, token)
    }
  }

  cachedTrustedProxyKey = cacheKey
  cachedTrustedProxyList = list
  return list
}

export function isTrustedProxyPeer(remoteAddress?: string | null): boolean {
  const ip = normalizeIpAddress(remoteAddress)
  if (!ip) return false
  const family = net.isIP(ip)
  if (family !== 4 && family !== 6) return false
  return getTrustedProxyBlockList().check(ip, family === 4 ? 'ipv4' : 'ipv6')
}

function firstHeaderHop(raw?: string | null): string | null {
  if (!raw) return null
  const first = raw.split(',')[0]?.trim() || ''
  return first.length > 0 ? first : null
}

function hasAsciiControlChar(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) {
      return true
    }
  }
  return false
}

function isSafeHostHeaderValue(host: string): boolean {
  return host.length > 0 && !hasAsciiControlChar(host) && !/[/?#@\\\s]/.test(host)
}

export function resolveEffectiveRequestHost(event: H3Event): string | null {
  const trustedPeer = isTrustedProxyPeer(event.node.req.socket?.remoteAddress)
  if (trustedPeer) {
    const forwardedHost = firstHeaderHop(getHeader(event, 'x-forwarded-host'))
    if (forwardedHost && isSafeHostHeaderValue(forwardedHost)) {
      return forwardedHost
    }
  }
  const directHost = getHeader(event, 'host')?.trim() || ''
  return isSafeHostHeaderValue(directHost) ? directHost : null
}

export function assertSameOriginHighSec(event: H3Event): string | null {
  const method = (event.method || 'GET').toUpperCase()
  const isMutating = MUTATING_METHODS.has(method)

  const rawSecFetchSite = getHeader(event, 'sec-fetch-site')
  const secFetchSite = rawSecFetchSite ? rawSecFetchSite.trim().toLowerCase() : ''
  if (secFetchSite && secFetchSite !== 'same-origin' && secFetchSite !== 'none') {
    return 'Cross-site request rejected for High-Security route'
  }

  const origin = getHeader(event, 'origin')?.trim() || ''
  const effectiveHost = resolveEffectiveRequestHost(event)
  let hasMatchingOrigin = false

  if (origin) {
    if (!effectiveHost) {
      return 'Missing Host header for Origin verification'
    }
    try {
      const parsedOrigin = new URL(origin)
      if (parsedOrigin.protocol !== 'http:' && parsedOrigin.protocol !== 'https:') {
        return 'Invalid Origin header'
      }
      const parsedExpected = new URL(`${parsedOrigin.protocol}//${effectiveHost}`)
      if (
        parsedExpected.pathname !== '/'
        || parsedExpected.username !== ''
        || parsedExpected.password !== ''
      ) {
        return 'Invalid Host header'
      }
      if (parsedOrigin.host !== parsedExpected.host) {
        return 'Origin mismatch on High-Security route'
      }
      hasMatchingOrigin = true
    } catch {
      return 'Invalid Origin header'
    }
  }

  if (isMutating && !hasMatchingOrigin && secFetchSite !== 'same-origin') {
    return 'Cross-site request rejected: mutating request requires matching Origin or Sec-Fetch-Site: same-origin'
  }

  return null
}

const ENCODED_TRAVERSAL_RE = /%(?:2e|2f|5c|00)|%25(?:2e|2f|5c|00)/i

function assertSafeRawPathname(rawPathname: string): void {
  if (
    !rawPathname.startsWith('/')
    || rawPathname.startsWith('//')
    || rawPathname.includes('\\')
    || rawPathname.includes('#')
    || hasAsciiControlChar(rawPathname)
    || ENCODED_TRAVERSAL_RE.test(rawPathname)
  ) {
    throw new BackendPathTraversalError(
      400,
      'proxy.invalid_path',
      'Unsafe path traversal or encoded separator rejected',
    )
  }
}

export interface BuildBackendTargetUrlOptions {
  allowedPathPrefix?: string
  rawRequestUrl?: string
  scopeDeniedCode?: string
  scopeDeniedMessage?: string
}

export function buildBackendTargetUrl(
  rawTargetPath: string,
  backendOrigin: string,
  opts?: BuildBackendTargetUrlOptions,
): URL {
  if (!rawTargetPath || rawTargetPath.includes('#')) {
    throw new BackendPathTraversalError(400, 'proxy.invalid_path', 'Invalid proxy target path')
  }
  const qIdx = rawTargetPath.indexOf('?')
  const rawPathname = qIdx === -1 ? rawTargetPath : rawTargetPath.slice(0, qIdx)
  assertSafeRawPathname(rawPathname)

  if (opts?.rawRequestUrl) {
    const reqQIdx = opts.rawRequestUrl.indexOf('?')
    const rawReqPathname =
      reqQIdx === -1 ? opts.rawRequestUrl : opts.rawRequestUrl.slice(0, reqQIdx)
    assertSafeRawPathname(rawReqPathname)
  }

  let expectedBase: URL
  try {
    expectedBase = new URL(backendOrigin)
  } catch {
    throw new BackendPathTraversalError(
      400,
      'proxy.invalid_backend_origin',
      'Configured backend origin is not a valid URL',
    )
  }
  const expectedOrigin = expectedBase.origin

  let targetUrl: URL
  try {
    targetUrl = new URL(rawTargetPath, expectedOrigin)
  } catch {
    throw new BackendPathTraversalError(400, 'proxy.invalid_path', 'Invalid proxy target path')
  }

  if (
    targetUrl.origin !== expectedOrigin
    || targetUrl.username !== ''
    || targetUrl.password !== ''
  ) {
    throw new BackendPathTraversalError(
      403,
      'proxy.origin_escape_denied',
      'Target URL escaped configured backend origin',
    )
  }

  if (opts?.allowedPathPrefix && !targetUrl.pathname.startsWith(opts.allowedPathPrefix)) {
    throw new BackendPathTraversalError(
      403,
      opts.scopeDeniedCode || 'proxy.scope_denied',
      opts.scopeDeniedMessage || `Proxy allows only ${opts.allowedPathPrefix}* paths`,
    )
  }

  return targetUrl
}

export type BoundedJsonBodyResult<T> =
  | { ok: true; data: T }
  | { ok: false; status: 400 | 413; code: string; message: string }

function discardRemainingRequestBytesBounded(event: H3Event, maxDrainBytes = 256 * 1024): void {
  const req = event.node.req
  const res = event.node.res
  setResponseHeader(event, 'connection', 'close')
  if (req.readableEnded || req.destroyed) return

  let drained = 0
  const onData = (chunk: Buffer | string) => {
    drained += Buffer.isBuffer(chunk) ? chunk.length : Buffer.byteLength(chunk)
    if (drained > maxDrainBytes) {
      cleanup()
      req.pause()
      res.once('finish', () => {
        if (!req.destroyed) req.destroy()
      })
    }
  }
  const cleanup = () => {
    req.off('data', onData)
    req.off('end', cleanup)
    req.off('error', cleanup)
    res.off('close', cleanup)
  }
  req.on('data', onData)
  req.once('end', cleanup)
  req.once('error', cleanup)
  res.once('close', cleanup)
}

export async function readBoundedJsonBody<T = Record<string, unknown>>(
  event: H3Event,
  maxBytes = MAX_AUTH_JSON_BODY_BYTES,
): Promise<BoundedJsonBodyResult<T>> {
  const declaredLenHeader = getHeader(event, 'content-length')
  if (declaredLenHeader) {
    const declaredLen = Number.parseInt(declaredLenHeader, 10)
    if (Number.isFinite(declaredLen) && declaredLen > maxBytes) {
      discardRemainingRequestBytesBounded(event)
      return {
        ok: false,
        status: 413,
        code: 'request.payload_too_large',
        message: `JSON request body exceeds ${maxBytes} bytes limit`,
      }
    }
  }

  const req = event.node.req
  if (req.readableEnded) {
    return { ok: true, data: {} as T }
  }

  const readResult = await new Promise<
    { ok: true; raw: Buffer } | { ok: false; status: 400 | 413; code: string; message: string }
  >((resolve) => {
    const chunks: Buffer[] = []
    let totalBytes = 0
    let done = false

    const cleanup = () => {
      req.off('data', onData)
      req.off('end', onEnd)
      req.off('error', onError)
      req.off('aborted', onAborted)
    }

    const finish = (
      val:
        | { ok: true; raw: Buffer }
        | { ok: false; status: 400 | 413; code: string; message: string },
    ) => {
      if (done) return
      done = true
      cleanup()
      resolve(val)
    }

    const onData = (chunk: Buffer | string) => {
      const buf = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)
      totalBytes += buf.length
      if (totalBytes > maxBytes) {
        chunks.length = 0
        finish({
          ok: false,
          status: 413,
          code: 'request.payload_too_large',
          message: `JSON request body exceeds ${maxBytes} bytes limit`,
        })
        discardRemainingRequestBytesBounded(event)
        return
      }
      chunks.push(buf)
    }

    const onEnd = () => {
      finish({ ok: true, raw: Buffer.concat(chunks) })
    }

    const onError = () => {
      chunks.length = 0
      finish({
        ok: false,
        status: 400,
        code: 'request.read_failed',
        message: 'Failed to read request body',
      })
    }

    const onAborted = () => {
      chunks.length = 0
      finish({
        ok: false,
        status: 400,
        code: 'request.aborted',
        message: 'Client aborted request body upload',
      })
    }

    req.on('data', onData)
    req.once('end', onEnd)
    req.once('error', onError)
    req.once('aborted', onAborted)
  })

  if (!readResult.ok) {
    return readResult
  }

  if (readResult.raw.length === 0) {
    return { ok: true, data: {} as T }
  }

  try {
    const parsed = JSON.parse(readResult.raw.toString('utf8')) as unknown
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {
        ok: false,
        status: 400,
        code: 'request.invalid_json',
        message: 'JSON request body must be a JSON object',
      }
    }
    return { ok: true, data: parsed as T }
  } catch {
    return {
      ok: false,
      status: 400,
      code: 'request.invalid_json',
      message: 'Malformed JSON request body',
    }
  }
}

export interface BackendCallOptions {
  targetPath: string
  targetUrl?: URL
  allowedPathPrefix?: string
  method?: string
  body?: Buffer | string
  extraHeaders?: Record<string, string>
  omitCookies?: boolean
  includeQuery?: boolean
  backendOrigin?: string
  allowInsecureBackendTls?: boolean
  allowInsecureNonLoopbackTls?: boolean
  timeoutMs?: number
}

interface PreparedBackendRequest {
  origin: string
  targetUrl: URL
  method: string
  headers: Record<string, string>
  bodyBuf?: Buffer
  streamRequestBody: boolean
  isHttps: boolean
  allowInsecure: boolean
}

export function resolveBackendRuntimeConfig(event?: H3Event, opts: Partial<BackendCallOptions> = {}) {
  const envOrigin = (process.env.DOKIDOKI_BACKEND_ORIGIN || '').trim()
  const envInsecureRaw = process.env.DOKIDOKI_BACKEND_INSECURE_TLS?.trim()
  const config = tryUseRuntimeConfig(event)

  const backendOrigin =
    opts.backendOrigin
    || envOrigin
    || String(config?.backendOrigin || 'https://127.0.0.1:30000')

  const allowInsecureBackendTls =
    opts.allowInsecureBackendTls !== undefined
      ? Boolean(opts.allowInsecureBackendTls)
      : envInsecureRaw !== undefined && envInsecureRaw !== ''
        ? process.env.NODE_ENV !== 'production'
          && envInsecureRaw !== '0'
          && envInsecureRaw.toLowerCase() !== 'false'
        : config?.allowInsecureBackendTls !== undefined
          ? Boolean(config.allowInsecureBackendTls)
          : process.env.NODE_ENV !== 'production'

  const allowInsecureNonLoopbackTls =
    opts.allowInsecureNonLoopbackTls !== undefined
      ? Boolean(opts.allowInsecureNonLoopbackTls)
      : envInsecureRaw !== undefined && envInsecureRaw !== ''
        ? envInsecureRaw === '1' || envInsecureRaw.toLowerCase() === 'true'
        : Boolean(config?.allowInsecureNonLoopbackTls)

  return {
    backendOrigin,
    allowInsecureBackendTls,
    allowInsecureNonLoopbackTls,
  }
}

function prepareBackendRequest(
  event: H3Event,
  opts: BackendCallOptions,
): PreparedBackendRequest {
  const cfg = resolveBackendRuntimeConfig(event, opts)
  const origin = cfg.backendOrigin
  const targetUrl = opts.targetUrl
    ? new URL(opts.targetUrl.toString())
    : buildBackendTargetUrl(opts.targetPath, origin, {
        rawRequestUrl: event.node.req.url,
        allowedPathPrefix: opts.allowedPathPrefix,
      })

  const expectedOrigin = new URL(origin).origin
  if (targetUrl.origin !== expectedOrigin) {
    throw new BackendPathTraversalError(
      403,
      'proxy.origin_escape_denied',
      'Target URL escaped configured backend origin',
    )
  }
  if (opts.allowedPathPrefix && !targetUrl.pathname.startsWith(opts.allowedPathPrefix)) {
    throw new BackendPathTraversalError(
      403,
      'proxy.scope_denied',
      `Proxy allows only ${opts.allowedPathPrefix}* paths`,
    )
  }

  const isLoopback =
    targetUrl.hostname === '127.0.0.1'
    || targetUrl.hostname === 'localhost'
    || targetUrl.hostname === '::1'
    || targetUrl.hostname === '[::1]'
  const allowInsecure =
    process.env.NODE_ENV !== 'production'
    && ((cfg.allowInsecureBackendTls && isLoopback) || cfg.allowInsecureNonLoopbackTls)

  if (opts.includeQuery !== false && !targetUrl.search) {
    const reqUrl = event.node.req.url || ''
    const qIdx = reqUrl.indexOf('?')
    if (qIdx !== -1) {
      targetUrl.search = reqUrl.slice(qIdx)
    } else {
      const query = getQuery(event)
      for (const [k, v] of Object.entries(query)) {
        if (Array.isArray(v)) {
          for (const item of v) targetUrl.searchParams.append(k, String(item))
        } else if (v !== undefined && v !== null) {
          targetUrl.searchParams.set(k, String(v))
        }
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

  const rawRemoteAddr = event.node.req.socket?.remoteAddress
  const cleanRemoteAddr = normalizeIpAddress(rawRemoteAddr)
  const trustedPeer = isTrustedProxyPeer(rawRemoteAddr)
  const socketProto = (event.node.req.socket as { encrypted?: boolean } | undefined)?.encrypted
    ? 'https'
    : 'http'
  const directHost = getHeader(event, 'host')?.trim() || ''

  if (trustedPeer) {
    const priorForwardedFor = getHeader(event, 'x-forwarded-for')?.trim()
    if (cleanRemoteAddr) {
      headers['x-forwarded-for'] = priorForwardedFor
        ? `${priorForwardedFor}, ${cleanRemoteAddr}`
        : cleanRemoteAddr
    } else if (priorForwardedFor) {
      headers['x-forwarded-for'] = priorForwardedFor
    }

    const priorForwardedHost = firstHeaderHop(getHeader(event, 'x-forwarded-host'))
    const effectiveForwardedHost =
      priorForwardedHost && isSafeHostHeaderValue(priorForwardedHost)
        ? priorForwardedHost
        : isSafeHostHeaderValue(directHost)
          ? directHost
          : ''
    if (effectiveForwardedHost) {
      headers['x-forwarded-host'] = effectiveForwardedHost
    }

    const priorForwardedProto = firstHeaderHop(getHeader(event, 'x-forwarded-proto'))?.toLowerCase()
    headers['x-forwarded-proto'] =
      priorForwardedProto === 'http' || priorForwardedProto === 'https'
        ? priorForwardedProto
        : socketProto
  } else {
    // Discard untrusted client-spoofed X-Forwarded-* headers
    if (cleanRemoteAddr) {
      headers['x-forwarded-for'] = cleanRemoteAddr
    }
    if (isSafeHostHeaderValue(directHost)) {
      headers['x-forwarded-host'] = directHost
    }
    headers['x-forwarded-proto'] = socketProto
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

  let bodyBuf: Buffer | undefined
  let streamRequestBody = false

  if (opts.body !== undefined) {
    bodyBuf = Buffer.isBuffer(opts.body) ? opts.body : Buffer.from(opts.body, 'utf8')
    headers['content-length'] = String(bodyBuf.length)
  } else if (method !== 'GET' && method !== 'HEAD') {
    streamRequestBody = true
    const contentEncoding = getHeader(event, 'content-encoding')
    if (contentEncoding) {
      headers['content-encoding'] = contentEncoding
    }
    const transferEncoding = getHeader(event, 'transfer-encoding')
    const contentLength = getHeader(event, 'content-length')
    if (transferEncoding) {
      headers['transfer-encoding'] = transferEncoding
    } else if (contentLength) {
      headers['content-length'] = contentLength
    }
  }

  if (opts.extraHeaders) {
    for (const [k, v] of Object.entries(opts.extraHeaders)) {
      headers[k.toLowerCase()] = v
    }
  }

  return {
    origin,
    targetUrl,
    method,
    headers,
    bodyBuf,
    streamRequestBody,
    isHttps: targetUrl.protocol === 'https:',
    allowInsecure,
  }
}

const NOOP_CLEANUP = () => {}

function pipeClientBodyToUpstream(
  clientReq: http.IncomingMessage,
  upstreamReq: http.ClientRequest,
  onActivity?: () => void,
): () => void {
  if (clientReq.destroyed) {
    upstreamReq.destroy()
    return NOOP_CLEANUP
  }
  if (clientReq.readableEnded) {
    upstreamReq.end()
    return NOOP_CLEANUP
  }

  upstreamReq.flushHeaders()

  const onUpstreamDrain = () => {
    if (!clientReq.destroyed) {
      clientReq.resume()
    }
  }

  const onClientData = (chunk: Buffer | string) => {
    if (upstreamReq.destroyed || upstreamReq.writableEnded) return
    onActivity?.()
    const ok = upstreamReq.write(chunk)
    if (!ok) {
      clientReq.pause()
      upstreamReq.once('drain', onUpstreamDrain)
    }
  }

  const onClientEnd = () => {
    cleanup()
    if (!upstreamReq.destroyed && !upstreamReq.writableEnded) {
      upstreamReq.end()
    }
  }

  const onClientError = (err: Error) => {
    cleanup()
    if (!upstreamReq.destroyed) {
      upstreamReq.destroy(err)
    }
  }

  const cleanup = () => {
    clientReq.off('data', onClientData)
    clientReq.off('end', onClientEnd)
    clientReq.off('error', onClientError)
    upstreamReq.off('drain', onUpstreamDrain)
  }

  clientReq.on('data', onClientData)
  clientReq.once('end', onClientEnd)
  clientReq.once('error', onClientError)

  return cleanup
}

export async function callBackendRaw(
  event: H3Event,
  opts: BackendCallOptions,
): Promise<UpstreamResponse> {
  const prepared = prepareBackendRequest(event, opts)
  const transport = prepared.isHttps ? https : http
  const timeoutMs = opts.timeoutMs ?? 30_000

  return await new Promise<UpstreamResponse>((resolve) => {
    let settled = false
    let cleanupBodyPipe: (() => void) | undefined

    const finish = (response: UpstreamResponse) => {
      if (settled) return
      settled = true
      clearTimeout(wallTimer)
      cleanupBodyPipe?.()
      resolve(response)
    }

    const req = transport.request(
      prepared.targetUrl,
      {
        method: prepared.method,
        headers: prepared.headers,
        rejectUnauthorized: prepared.isHttps ? !prepared.allowInsecure : undefined,
      },
      (res) => {
        const chunks: Buffer[] = []
        res.on('data', chunk => chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)))
        res.on('end', () => {
          finish({
            status: res.statusCode ?? 502,
            headers: res.headers,
            body: Buffer.concat(chunks),
          })
        })
        res.on('error', (err: Error) => {
          const payload = JSON.stringify({
            error: {
              code: 'proxy.upstream_unreachable',
              message: `Upstream read failed from ${prepared.origin}: ${err.message}`,
            },
          })
          finish({
            status: 502,
            headers: { 'content-type': 'application/json; charset=utf-8' },
            body: Buffer.from(payload, 'utf8'),
          })
        })
      },
    )

    const wallTimer = setTimeout(() => {
      req.destroy(new Error(`Upstream backend request timed out after ${timeoutMs}ms`))
    }, timeoutMs)

    req.on('error', (err: Error) => {
      const payload = JSON.stringify({
        error: {
          code: 'proxy.upstream_unreachable',
          message: `Cannot reach backend at ${prepared.origin}: ${err.message}`,
        },
      })
      finish({
        status: 502,
        headers: { 'content-type': 'application/json; charset=utf-8' },
        body: Buffer.from(payload, 'utf8'),
      })
    })

    if (prepared.streamRequestBody) {
      cleanupBodyPipe = pipeClientBodyToUpstream(event.node.req, req)
    } else {
      if (prepared.bodyBuf && prepared.bodyBuf.length > 0) {
        req.write(prepared.bodyBuf)
      }
      req.end()
    }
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
 * Proxies an HTTP request to the Go backend with zero-buffering request body piping
 * and automatic zero-buffering response streaming for SSE (`text/event-stream`) and
 * attachment/export downloads (`content-disposition: attachment`, `x-export-sha256`,
 * NDJSON, CSV, ZIP), while relaying ordinary short JSON responses cleanly.
 */
export async function proxyBackendStream(
  event: H3Event,
  opts: ProxyBackendStreamOptions,
): Promise<unknown> {
  let prepared: PreparedBackendRequest
  try {
    prepared = prepareBackendRequest(event, opts)
  } catch (err) {
    if (err instanceof BackendPathTraversalError) {
      setResponseStatus(event, err.status)
      setResponseHeader(event, 'cache-control', 'no-store')
      return { error: { code: err.code, message: err.message } }
    }
    throw err
  }

  const transport = prepared.isHttps ? https : http
  const forwardSetCookie = opts.forwardSetCookie ?? true
  const connectTimeoutMs = opts.connectTimeoutMs ?? 30_000
  const bodyTimeoutMs = opts.bodyTimeoutMs ?? 30_000

  return await new Promise<unknown>((resolve) => {
    let settled = false
    let streamingStarted = false
    let upstreamEnded = false
    let cleanupBodyPipe: (() => void) | undefined

    const finish = (val?: unknown) => {
      if (settled) return
      settled = true
      cleanupClientListeners()
      cleanupBodyPipe?.()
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

    const onClientAbort = () => {
      if (!upstreamEnded && !req.destroyed) {
        req.destroy()
      }
      finish()
    }

    const onClientReqClose = () => {
      if (!event.node.req.complete) {
        onClientAbort()
      }
    }

    const onClientResClose = () => {
      if (!event.node.res.writableFinished) {
        onClientAbort()
      }
    }

    const cleanupClientListeners = () => {
      clearTimeout(headerTimer)
      event.node.req.off('aborted', onClientAbort)
      event.node.req.off('close', onClientReqClose)
      event.node.res.off('close', onClientResClose)
    }

    event.node.req.on('aborted', onClientAbort)
    event.node.req.on('close', onClientReqClose)
    event.node.res.on('close', onClientResClose)

    req.on('error', (err: Error) => {
      clearTimeout(headerTimer)
      if (streamingStarted || event.node.res.headersSent || event.node.res.destroyed) {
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

    if (prepared.streamRequestBody) {
      cleanupBodyPipe = pipeClientBodyToUpstream(event.node.req, req, () => {
        headerTimer.refresh()
      })
    } else {
      if (prepared.bodyBuf && prepared.bodyBuf.length > 0) {
        req.write(prepared.bodyBuf)
      }
      req.end()
    }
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
