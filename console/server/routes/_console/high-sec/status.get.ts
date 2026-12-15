import { readSealedHighSec } from '../../../utils/backend.ts'

export default defineEventHandler((event) => {
  const config = useRuntimeConfig(event)
  setResponseHeader(event, 'cache-control', 'no-store')
  const sealed = readSealedHighSec(event, String(config.highSecSessionSecret || ''))
  if (!sealed) {
    return { elevated: false }
  }
  const ttlSeconds = Math.max(0, Math.floor((Date.parse(sealed.expiresAt) - Date.now()) / 1000))
  return {
    elevated: ttlSeconds > 0,
    expiresAt: sealed.expiresAt,
    ttlSeconds,
    nonce: sealed.nonce,
  }
})
