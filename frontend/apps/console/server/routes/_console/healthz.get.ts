import { callBackendRaw } from '../../utils/backend.ts'

export default defineEventHandler(async (event) => {
  try {
    const upstream = await callBackendRaw(event, {
      targetPath: '/healthz',
      method: 'GET',
      includeQuery: false,
    })
    return {
      status: 'ok',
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
