import { clearSealedHighSecCookie } from '../../../utils/backend.ts'

export default defineEventHandler((event) => {
  setResponseHeader(event, 'cache-control', 'no-store')
  clearSealedHighSecCookie(event)
  return { elevated: false }
})
