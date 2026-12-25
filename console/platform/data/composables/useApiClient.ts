import { createDokiDokiClient, type DokiDokiClient, type HighSecElevationContext } from '~/sdk'
import type { ApiError } from '~/sdk'
import { useToast } from '~/ui'
import { useBatchTasksStore } from '../stores/batchTasks.ts'

export interface ClientLifecycleHooks {
  getLocale: () => string
  getHighSecNonce: () => string | null
  onUnauthorized: (err: ApiError) => void
  onHighSecRequired: (err: ApiError) => void
  elevateHighSec?: (ctx: HighSecElevationContext) => Promise<boolean>
  onAccountFrozen: (err: ApiError) => void
}

let sharedClient: DokiDokiClient | null = null
let activeHooks: ClientLifecycleHooks = {
  getLocale: () => 'zh-Hans',
  getHighSecNonce: () => null,
  onUnauthorized: () => {},
  onHighSecRequired: () => {},
  onAccountFrozen: () => {},
}

export function bindApiClientHooks(hooks: Partial<ClientLifecycleHooks>): void {
  activeHooks = { ...activeHooks, ...hooks }
}

export function useApiClient(): DokiDokiClient {
  if (!sharedClient) {
    sharedClient = createDokiDokiClient({
      getLocale: () => activeHooks.getLocale(),
      getHighSecNonce: () => activeHooks.getHighSecNonce(),
      onUnauthorized: (err) => {
        try {
          useBatchTasksStore().pushApiError({
            status: err.status,
            code: err.code,
            message: err.message,
            requestId: err.requestId,
          })
        } catch {
          // Pinia might not be initialized in isolated tests
        }
        activeHooks.onUnauthorized(err)
      },
      onHighSecRequired: (err) => {
        activeHooks.onHighSecRequired(err)
      },
      elevateHighSec: (ctx) =>
        activeHooks.elevateHighSec ? activeHooks.elevateHighSec(ctx) : Promise.resolve(undefined),
      onAccountFrozen: (err) => {
        activeHooks.onAccountFrozen(err)
      },
      onRateLimited: (seconds, err) => {
        useToast().warning(`Rate limited (${seconds}s)`, err.message)
      },
    })
  }
  return sharedClient
}

export function reportApiErrorToast(err: unknown, fallbackTitle = 'Request failed'): void {
  if (err instanceof Error && err.name === 'HighSecCancelledError') return
  const toast = useToast()
  if (err && typeof err === 'object' && 'code' in err && 'status' in err) {
    const apiErr = err as ApiError
    const openedHighSecPrompt
      = apiErr.status === 401
      && (apiErr.code === 'auth.bearer_required' || apiErr.highSecRequired === true)
    try {
      useBatchTasksStore().pushApiError({
        status: apiErr.status,
        code: apiErr.code,
        message: apiErr.message,
        requestId: apiErr.requestId,
      })
    } catch {
      // Ignore outside Pinia
    }
    if (openedHighSecPrompt) return
    toast.error(apiErr.message || fallbackTitle, apiErr.code, apiErr.requestId)
    return
  }
  toast.error(fallbackTitle, err instanceof Error ? err.message : String(err))
}
