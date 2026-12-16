import {
  defineEventHandler,
  getRouterParam,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import {
  BackendPathTraversalError,
  assertSameOriginHighSec,
  buildBackendTargetUrl,
  proxyBackendStream,
  resolveBackendRuntimeConfig,
} from '../../utils/backend.ts'

const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

export default defineEventHandler(async (event) => {
  const method = (event.method || 'GET').toUpperCase()
  if (MUTATING_METHODS.has(method)) {
    const originErr = assertSameOriginHighSec(event)
    if (originErr) {
      setResponseStatus(event, 403)
      setResponseHeader(event, 'cache-control', 'no-store')
      return { error: { code: 'auth.origin_forbidden', message: originErr } }
    }
  }

  const rawParam = getRouterParam(event, 'path') || ''
  const targetPath = `/api/${rawParam.replace(/^\/+/, '')}`
  const { backendOrigin } = resolveBackendRuntimeConfig(event)

  let targetUrl: URL
  try {
    targetUrl = buildBackendTargetUrl(targetPath, backendOrigin, {
      rawRequestUrl: event.node.req.url,
      allowedPathPrefix: '/api/',
      scopeDeniedCode: 'proxy.scope_denied',
      scopeDeniedMessage: 'API proxy allows only /api/* paths',
    })
  } catch (err) {
    if (err instanceof BackendPathTraversalError) {
      setResponseStatus(event, err.status)
      setResponseHeader(event, 'cache-control', 'no-store')
      return { error: { code: err.code, message: err.message } }
    }
    throw err
  }

  return await proxyBackendStream(event, {
    targetPath,
    targetUrl,
    allowedPathPrefix: '/api/',
    forwardSetCookie: true,
  })
})
