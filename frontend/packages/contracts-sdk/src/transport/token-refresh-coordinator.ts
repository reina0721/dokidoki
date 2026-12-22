import type { AuthSessionPort, BearerTokenSnapshot } from '@dokidoki/host-ports'
import { ApiError } from './errors.ts'

export interface TokenRefreshCoordinatorOptions {
  readonly authPort: AuthSessionPort
  readonly executeRefresh: (refreshToken: string) => Promise<BearerTokenSnapshot>
  readonly onSessionRevoked?: (err: ApiError) => void
}

export interface TokenRefreshCoordinator {
  /**
   * Coordinates safe single-flight refresh for dual-mode bearer clients.
   * Acquires the cross-context exclusive lock and re-reads the latest persisted
   * snapshot inside the lock BEFORE issuing POST /api/v1/auth/refresh so a
   * consumed refreshToken is NEVER replayed across concurrent tabs/workers.
   */
  refreshAfterUnauthorized(observedExpiredAccessToken: string): Promise<string | null>
}

export function createTokenRefreshCoordinator(
  options: TokenRefreshCoordinatorOptions,
): TokenRefreshCoordinator {
  let inflightLocalRefresh: Promise<string | null> | null = null

  return {
    async refreshAfterUnauthorized(observedExpiredAccessToken: string): Promise<string | null> {
      if (options.authPort.tokenDelivery !== 'bearer') {
        return null
      }
      if (inflightLocalRefresh) {
        return inflightLocalRefresh
      }

      inflightLocalRefresh = options.authPort
        .withExclusiveRefreshLock(async () => {
          // Double-checked read inside the exclusive cross-context lock.
          const latest = await options.authPort.readBearerSnapshot()
          if (!latest?.refreshToken) {
            return null
          }
          if (latest.accessToken && latest.accessToken !== observedExpiredAccessToken) {
            return latest.accessToken
          }

          try {
            const rotated = await options.executeRefresh(latest.refreshToken)
            await options.authPort.writeBearerSnapshot({
              ...rotated,
              generation: (latest.generation ?? 0) + 1,
            })
            return rotated.accessToken
          } catch (err) {
            if (
              err instanceof ApiError
              && err.status === 401
              && (err.code === 'accounts.invalid_refresh_token' || err.code === 'auth.unauthenticated')
            ) {
              await options.authPort.writeBearerSnapshot(null)
              options.onSessionRevoked?.(err)
              return null
            }
            throw err
          }
        })
        .finally(() => {
          inflightLocalRefresh = null
        })

      return inflightLocalRefresh
    },
  }
}
