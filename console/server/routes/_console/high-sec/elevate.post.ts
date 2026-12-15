import crypto from 'node:crypto'
import {
  assertSameOriginHighSec,
  callBackendRaw,
  setSealedHighSecCookie,
} from '../../../utils/backend.ts'

export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  const originErr = assertSameOriginHighSec(event)
  if (originErr) {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_origin_denied', message: originErr } }
  }

  const config = useRuntimeConfig(event)
  const body = await readBody<Record<string, unknown>>(event)

  const upstream = await callBackendRaw(event, {
    targetPath: '/api/v1/auth/elevate',
    method: 'POST',
    body: JSON.stringify(body ?? {}),
    extraHeaders: { 'content-type': 'application/json' },
    includeQuery: false,
  })

  if (upstream.status < 200 || upstream.status >= 300) {
    setResponseStatus(event, upstream.status)
    setResponseHeader(event, 'content-type', upstream.headers['content-type'] || 'application/json')
    return send(event, upstream.body)
  }

  const parsed = JSON.parse(upstream.body.toString('utf8')) as {
    data?: { bearerToken?: string; token?: string; expiresAt?: string; ttlSeconds?: number }
  }
  const token = parsed.data?.bearerToken || parsed.data?.token
  if (!token) {
    setResponseStatus(event, 502)
    return { error: { code: 'console.highsec_missing_token', message: 'Backend did not return elevated token' } }
  }

  const ttlSeconds = Number(parsed.data?.ttlSeconds || config.highSecTtlSeconds || 900)
  const expiresAt = parsed.data?.expiresAt || new Date(Date.now() + ttlSeconds * 1000).toISOString()
  const nonce = crypto.randomBytes(24).toString('base64url')

  setSealedHighSecCookie(
    event,
    { token, nonce, expiresAt },
    String(config.highSecSessionSecret || ''),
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
