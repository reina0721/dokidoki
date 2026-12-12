import {
  assertSameOriginHighSec,
  callBackendRaw,
  relayUpstreamResponse,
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
  const upstream = await callBackendRaw(event, { targetPath })
  return relayUpstreamResponse(event, upstream, true)
})
