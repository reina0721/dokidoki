// The backend accepts runtime-configured limits up to this inclusive UTC span.
export const MAX_BI_DAYS = 730
const dayMs = 86_400_000

function midnight(day: string): number {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return NaN
  const utc = Date.parse(day + 'T00:00:00Z')
  return Number.isFinite(utc) && new Date(utc).toISOString().slice(0, 10) === day ? utc : NaN
}

export function rangeDays(from: string, to: string) {
  return 1 + (midnight(to) - midnight(from)) / dayMs
}

export function validRange(from: string, to: string, maxDays = MAX_BI_DAYS) {
  const days = rangeDays(from, to)
  return days >= 1 && days <= maxDays
}

export function startForSpan(to: string, days: number) {
  const utc = midnight(to)
  if (!Number.isFinite(utc) || !Number.isInteger(days) || days < 1 || days > MAX_BI_DAYS) return undefined
  return new Date(utc - (days - 1) * dayMs).toISOString().slice(0, 10)
}

export function policyLimit(error: unknown) {
  if (!error || typeof error !== 'object' || !('code' in error) || error.code !== 'analytics.range_too_large') return undefined
  if (!('params' in error) || !error.params || typeof error.params !== 'object' || !('maxDays' in error.params)) return undefined
  const days = error.params.maxDays
  return typeof days === 'number' && Number.isInteger(days) && days >= 1 && days <= MAX_BI_DAYS ? days : undefined
}

function status(error: unknown) {
  return error && typeof error === 'object' && 'status' in error && typeof error.status === 'number' ? error.status : undefined
}

export function readAccessDenied(error: unknown) {
  return status(error) === 401 || status(error) === 403
}

export function canShowCachedReport(error: unknown) {
  const http = status(error)
  return http == null || http === 0 || http === 408 || http === 429 || http >= 500
}

