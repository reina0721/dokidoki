import {
  defineEventHandler,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import { callBackendRaw } from '../../utils/backend.ts'

const UPSTREAM_PROBE_TIMEOUT_MS = 2500

export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  try {
    const upstream = await callBackendRaw(event, {
      targetPath: '/readyz',
      method: 'GET',
      includeQuery: false,
      timeoutMs: UPSTREAM_PROBE_TIMEOUT_MS,
    })
    if (upstream.status === 200) {
      return {
        status: 'ready',
        backendReachable: true,
        backendStatus: 200,
      }
    }
    setResponseStatus(event, 503)
    return {
      status: 'unavailable',
      backendReachable: false,
      backendStatus: upstream.status,
    }
  } catch (err) {
    setResponseStatus(event, 503)
    return {
      status: 'unavailable',
      backendReachable: false,
      error: err instanceof Error ? err.message : String(err),
    }
  }
})
