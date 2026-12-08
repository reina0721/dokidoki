import { callBackendRaw, relayUpstreamResponse } from '../../utils/backend.ts'

export default defineEventHandler(async (event) => {
  const rawParam = getRouterParam(event, 'path') || ''
  const targetPath = `/api/${rawParam.replace(/^\/+/, '')}`
  const upstream = await callBackendRaw(event, { targetPath })
  return relayUpstreamResponse(event, upstream, true)
})
