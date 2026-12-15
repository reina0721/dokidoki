import { callBackendRaw, relayUpstreamResponse } from '../utils/backend.ts'

export default defineEventHandler(async (event) => {
  const upstream = await callBackendRaw(event, {
    targetPath: '/healthz',
    method: 'GET',
    includeQuery: false,
  })
  return relayUpstreamResponse(event, upstream, false)
})
