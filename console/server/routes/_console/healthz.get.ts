import {
  defineEventHandler,
  getQuery,
  setResponseHeader,
} from 'h3'
import { callBackendRaw } from '../../utils/backend.ts'

const UPSTREAM_PROBE_TIMEOUT_MS = 2500

export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  const query = getQuery(event)
  const checkUpstream = query.upstream === '1' || query.upstream === 'true'

  if (!checkUpstream) {
    return { status: 'ok' }
  }

  try {
    const upstream = await callBackendRaw(event, {
      targetPath: '/healthz',
      method: 'GET',
      includeQuery: false,
      timeoutMs: UPSTREAM_PROBE_TIMEOUT_MS,
    })
    return {
      status: upstream.status === 200 ? 'ok' : 'degraded',
      backendReachable: upstream.status === 200,
      backendStatus: upstream.status,
    }
  } catch (err) {
    return {
      status: 'degraded',
      backendReachable: false,
      error: err instanceof Error ? err.message : String(err),
    }
  }
})
