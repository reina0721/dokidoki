import { defineEventHandler } from 'h3'
import { callBackendRaw, relayUpstreamResponse } from '../utils/backend.ts'

export default defineEventHandler(async (event) => {
  const upstream = await callBackendRaw(event, {
    targetPath: '/healthz',
    method: 'GET',
    includeQuery: false,
    timeoutMs: 2500,
  })
  return relayUpstreamResponse(event, upstream, false)
})
