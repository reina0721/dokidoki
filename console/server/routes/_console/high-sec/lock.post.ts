import {
  defineEventHandler,
  setResponseHeader,
  setResponseStatus,
} from 'h3'
import {
  assertSameOriginHighSec,
  clearSealedHighSecCookie,
} from '../../../utils/backend.ts'

export default defineEventHandler((event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  const originErr = assertSameOriginHighSec(event)
  if (originErr) {
    setResponseStatus(event, 403)
    return { error: { code: 'console.highsec_origin_denied', message: originErr } }
  }
  clearSealedHighSecCookie(event)
  return { elevated: false }
})
