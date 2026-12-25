import {
  defineEventHandler,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import {
  HighSecConfigError,
  clearSealedHighSecCookie,
  isHighSecSessionBindingValid,
  readSealedHighSec,
  resolveRuntimeHighSecSecret,
} from '../../../utils/backend.ts'

export default defineEventHandler((event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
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
  if (!sealed) {
    return { elevated: false }
  }
  if (!isHighSecSessionBindingValid(event, sealed)) {
    clearSealedHighSecCookie(event)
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
