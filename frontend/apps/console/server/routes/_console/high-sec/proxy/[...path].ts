import {
  assertSameOriginHighSec,
  callBackendRaw,
  clearSealedHighSecCookie,
  readSealedHighSec,
  relayUpstreamResponse,
} from '../../../../utils/backend.ts'

export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  const originErr = assertSameOriginHighSec(event)
  if (originErr) {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_origin_denied', message: originErr } }
  }

  if (getHeader(event, 'x-dokidoki-highsec') !== '1') {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_header_missing', message: 'Missing High-Security intent header' } }
  }

  const config = useRuntimeConfig(event)
  const sealed = readSealedHighSec(event, String(config.highSecSessionSecret))
  const providedNonce = getHeader(event, 'x-dokidoki-elevation-nonce')

  if (!sealed || !providedNonce || providedNonce !== sealed.nonce) {
    clearSealedHighSecCookie(event)
    setResponseStatus(event, 401)
    return {
      error: {
        code: 'auth.bearer_required',
        message: 'High-Security elevation required or expired',
      },
    }
  }

  const rawParam = getRouterParam(event, 'path') || ''
  const targetPath = `/${rawParam.replace(/^\/+/, '')}`
  if (!targetPath.startsWith('/api/v1/admin/')) {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_scope_denied', message: 'High-Security proxy allows only /api/v1/admin/* paths' } }
  }

  const upstream = await callBackendRaw(event, {
    targetPath,
    omitCookies: true,
    extraHeaders: {
      authorization: `Bearer ${sealed.token}`,
    },
  })

  if (upstream.status === 401) {
    clearSealedHighSecCookie(event)
  }

  return relayUpstreamResponse(event, upstream, false)
})
