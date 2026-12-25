import {
  defineEventHandler,
  getHeader,
  getRouterParam,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import {
  BackendPathTraversalError,
  HighSecConfigError,
  assertSameOriginHighSec,
  buildBackendTargetUrl,
  clearSealedHighSecCookie,
  isHighSecSessionBindingValid,
  proxyBackendStream,
  readSealedHighSec,
  resolveBackendRuntimeConfig,
  resolveRuntimeHighSecSecret,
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
    return {
      error: {
        code: 'console.highsec_header_missing',
        message: 'Missing High-Security intent header',
      },
    }
  }

  const rawParam = getRouterParam(event, 'path') || ''
  const targetPath = `/${rawParam.replace(/^\/+/, '')}`
  const { backendOrigin } = resolveBackendRuntimeConfig(event)

  let targetUrl: URL
  try {
    targetUrl = buildBackendTargetUrl(targetPath, backendOrigin, {
      rawRequestUrl: event.node.req.url,
      allowedPathPrefix: '/api/v1/admin/',
      scopeDeniedCode: 'console.highsec_scope_denied',
      scopeDeniedMessage: 'High-Security proxy allows only /api/v1/admin/* paths',
    })
  } catch (err) {
    if (err instanceof BackendPathTraversalError) {
      setResponseStatus(event, err.status)
      return { error: { code: err.code, message: err.message } }
    }
    throw err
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

  const sealed = readSealedHighSec(event, secret)
  const providedNonce = getHeader(event, 'x-dokidoki-elevation-nonce')

  if (!sealed || !isHighSecSessionBindingValid(event, sealed)) {
    clearSealedHighSecCookie(event)
    setResponseStatus(event, 401)
    return {
      error: {
        code: 'auth.bearer_required',
        message: 'High-Security elevation required or expired',
      },
    }
  }

  if (!providedNonce || providedNonce !== sealed.nonce) {
    // Reject missing or stale nonces strictly without clearing a valid cookie rotated by a sibling tab.
    setResponseStatus(event, 401)
    return {
      error: {
        code: 'auth.bearer_required',
        message: 'High-Security elevation nonce mismatch or expired',
      },
    }
  }

  return await proxyBackendStream(event, {
    targetPath,
    targetUrl,
    allowedPathPrefix: '/api/v1/admin/',
    omitCookies: true,
    forwardSetCookie: false,
    extraHeaders: {
      authorization: `Bearer ${sealed.token}`,
    },
    onUpstreamStatus(status) {
      if (status === 401) {
        clearSealedHighSecCookie(event)
      }
    },
  })
})
