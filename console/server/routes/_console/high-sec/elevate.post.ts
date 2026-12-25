import crypto from 'node:crypto'
import {
  defineEventHandler,
  send,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import {
  HighSecConfigError,
  MAX_AUTH_JSON_BODY_BYTES,
  assertSameOriginHighSec,
  callBackendRaw,
  computeAuthSessionFingerprint,
  readBoundedJsonBody,
  resolveRuntimeHighSecSecret,
  resolveRuntimeHighSecTtlSeconds,
  setSealedHighSecCookie,
} from '../../../utils/backend.ts'

export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  const originErr = assertSameOriginHighSec(event)
  if (originErr) {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_origin_denied', message: originErr } }
  }

  let secret: string
  try {
    secret = resolveRuntimeHighSecSecret(event)
  } catch (err) {
    if (err instanceof HighSecConfigError) {
      setResponseStatus(event, 500)
      return { error: { code: 'console.highsec_misconfigured', message: err.message } }
    }
    throw err
  }

  const bodyResult = await readBoundedJsonBody<Record<string, unknown>>(
    event,
    MAX_AUTH_JSON_BODY_BYTES,
  )
  if (!bodyResult.ok) {
    setResponseStatus(event, bodyResult.status)
    return { error: { code: bodyResult.code, message: bodyResult.message } }
  }

  const upstream = await callBackendRaw(event, {
    targetPath: '/api/v1/auth/elevate',
    method: 'POST',
    body: JSON.stringify(bodyResult.data),
    extraHeaders: { 'content-type': 'application/json' },
    includeQuery: false,
  })

  if (upstream.status < 200 || upstream.status >= 300) {
    setResponseStatus(event, upstream.status)
    setResponseHeader(
      event,
      'content-type',
      upstream.headers['content-type'] || 'application/json',
    )
    return send(event, upstream.body)
  }

  let parsed: {
    data?: { bearerToken?: string; token?: string; expiresAt?: string; ttlSeconds?: number }
  }
  try {
    parsed = JSON.parse(upstream.body.toString('utf8')) as typeof parsed
  } catch {
    setResponseStatus(event, 502)
    return {
      error: {
        code: 'proxy.upstream_invalid_json',
        message: 'Backend returned malformed or non-JSON elevation response',
      },
    }
  }

  if (!parsed || typeof parsed !== 'object') {
    setResponseStatus(event, 502)
    return {
      error: {
        code: 'proxy.upstream_invalid_json',
        message: 'Backend returned invalid elevation payload',
      },
    }
  }

  const token = parsed.data?.bearerToken || parsed.data?.token
  if (!token) {
    setResponseStatus(event, 502)
    return {
      error: {
        code: 'console.highsec_missing_token',
        message: 'Backend did not return elevated token',
      },
    }
  }

  const ttlSeconds = Number(parsed.data?.ttlSeconds || resolveRuntimeHighSecTtlSeconds(event))
  const expiresAt =
    parsed.data?.expiresAt || new Date(Date.now() + ttlSeconds * 1000).toISOString()
  const nonce = crypto.randomBytes(24).toString('base64url')
  const sessionFingerprint = computeAuthSessionFingerprint(event) ?? undefined

  setSealedHighSecCookie(
    event,
    { token, nonce, expiresAt, ...(sessionFingerprint ? { sessionFingerprint } : {}) },
    secret,
    ttlSeconds,
  )

  // Return ONLY metadata + ephemeral nonce — raw Bearer NEVER crosses into browser JS
  return {
    elevated: true,
    expiresAt,
    ttlSeconds,
    nonce,
  }
})
