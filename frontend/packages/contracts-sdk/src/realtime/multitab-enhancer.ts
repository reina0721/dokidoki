import {
  RealtimeConnectionPool,
  type RealtimeConnectionPoolOptions,
  type RealtimeFrame,
  type RealtimeListener,
  type RealtimePoolStats,
} from './connection-pool.ts'

export interface ProgressiveRealtimeCoordinator {
  readonly mode: 'single-window-direct' | 'desktop-multitab-leader' | 'desktop-multitab-follower'
  subscribe(channel: string, listener: RealtimeListener): () => void
  setPageHidden(hidden: boolean): void
  getStats(): RealtimePoolStats
  dispose(): void
}

/**
 * Progressive-enhancement multi-tab wrapper around the SharedWorker-free
 * RealtimeConnectionPool baseline.
 * - Android WebView, iOS WKWebView, SSR, and single-window Tauri hosts skip
 *   cross-tab election and run directly on `RealtimeConnectionPool`.
 * - Desktop multi-tab browsers with both Web Locks + BroadcastChannel elect a
 *   single Leader tab to multiplex `user:*` notification events across tabs.
 */
export function createProgressiveRealtimeCoordinator(
  options: RealtimeConnectionPoolOptions & { readonly enableMultiTab?: boolean },
): ProgressiveRealtimeCoordinator {
  const pool = new RealtimeConnectionPool(options)
  const canMultiTab = Boolean(
    options.enableMultiTab !== false
    && options.authenticated
    && typeof navigator !== 'undefined'
    && navigator.locks
    && typeof navigator.locks.request === 'function'
    && typeof BroadcastChannel !== 'undefined',
  )

  if (!canMultiTab) {
    return {
      mode: 'single-window-direct',
      subscribe: (channel, listener) => pool.subscribe(channel, listener),
      setPageHidden: hidden => pool.setPageHidden(hidden),
      getStats: () => pool.getStats(),
      dispose: () => pool.dispose(),
    }
  }

  let currentMode: ProgressiveRealtimeCoordinator['mode'] = 'desktop-multitab-follower'
  const bc = new BroadcastChannel('dokidoki:realtime:user-frames')
  const userListeners = new Set<RealtimeListener>()
  let disposed = false
  let releaseLeader: (() => void) | null = null

  bc.onmessage = (event: MessageEvent<RealtimeFrame>) => {
    if (currentMode === 'desktop-multitab-follower') {
      for (const fn of userListeners) fn(event.data)
    }
  }

  void navigator.locks.request('dokidoki:realtime:user-leader', { mode: 'exclusive' }, () => {
    if (disposed) return
    currentMode = 'desktop-multitab-leader'
    pool.subscribe('user:*', frame => {
      for (const fn of userListeners) fn(frame)
      bc.postMessage(frame)
    })
    return new Promise<void>(resolve => {
      releaseLeader = resolve
    })
  })

  return {
    get mode() {
      return currentMode
    },
    subscribe(channel: string, listener: RealtimeListener): () => void {
      if (channel === 'user:*' || channel.startsWith('user:')) {
        userListeners.add(listener)
        return () => {
          userListeners.delete(listener)
        }
      }
      return pool.subscribe(channel, listener)
    },
    setPageHidden: hidden => pool.setPageHidden(hidden),
    getStats: () => pool.getStats(),
    dispose() {
      disposed = true
      releaseLeader?.()
      bc.close()
      pool.dispose()
    },
  }
}
