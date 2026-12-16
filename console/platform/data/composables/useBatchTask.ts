import { isApiError } from '~/sdk'
import { onBatchTaskDismissed, useBatchTasksStore } from '../stores/batchTasks.ts'

export interface BatchWorkItem<T> {
  readonly id: string
  readonly label: string
  readonly payload: T
}

interface ActiveBatchController {
  pause: () => void
  resume: () => void
  cancel: () => void
  retryFailed: () => Promise<void>
}

const controllers = new Map<string, ActiveBatchController>()
let batchSequence = 0

onBatchTaskDismissed((taskId) => {
  const ctrl = controllers.get(taskId)
  if (ctrl) {
    ctrl.cancel()
  }
  controllers.delete(taskId)
})

export function getBatchController(taskId: string): ActiveBatchController | undefined {
  return controllers.get(taskId)
}

export function useBatchTask() {
  const store = useBatchTasksStore()

  async function runBatch<T>(opts: {
    label: string
    items: readonly BatchWorkItem<T>[]
    concurrency?: number
    signal?: AbortSignal
    worker: (item: T, signal: AbortSignal) => Promise<void>
    onComplete?: (summary: { succeeded: number; failed: number }) => void
  }): Promise<void> {
    if (opts.items.length === 0) return

    const taskId = `batch-${Date.now()}-${++batchSequence}`
    const concurrency = Math.max(1, Math.min(opts.concurrency ?? 4, 8))
    let paused = false
    let cancelled = false
    let succeededCount = 0
    let resumeResolvers: Array<() => void> = []
    let backoffTimer: ReturnType<typeof setTimeout> | null = null
    const failedItems: BatchWorkItem<T>[] = []
    const ac = new AbortController()

    store.startTask(taskId, opts.label, opts.items.length)

    const clearBackoffTimer = () => {
      if (backoffTimer !== null) {
        clearTimeout(backoffTimer)
        backoffTimer = null
      }
    }

    const wakeWaiters = () => {
      const list = resumeResolvers
      resumeResolvers = []
      for (const fn of list) fn()
    }

    const waitIfPaused = async () => {
      while (paused && !cancelled && !ac.signal.aborted) {
        await new Promise<void>((resolve) => {
          if (!paused || cancelled || ac.signal.aborted) {
            resolve()
            return
          }
          const onAbort = () => {
            ac.signal.removeEventListener('abort', onAbort)
            resolve()
          }
          ac.signal.addEventListener('abort', onAbort, { once: true })
          resumeResolvers.push(() => {
            ac.signal.removeEventListener('abort', onAbort)
            resolve()
          })
        })
      }
    }

    const triggerPause = (retryAfterSeconds?: number) => {
      if (cancelled) return
      paused = true
      store.setStatus(taskId, 'paused', retryAfterSeconds)
    }

    const triggerResume = () => {
      if (cancelled) return
      clearBackoffTimer()
      paused = false
      store.setStatus(taskId, 'running', undefined)
      wakeWaiters()
    }

    const triggerCancel = () => {
      if (cancelled) {
        controllers.delete(taskId)
        return
      }
      cancelled = true
      paused = false
      clearBackoffTimer()
      controllers.delete(taskId)
      ac.abort()
      wakeWaiters()
      store.setStatus(taskId, 'cancelled', undefined)
    }

    const scheduleRateLimitBackoff = (waitSeconds: number) => {
      if (cancelled || ac.signal.aborted) return
      const safeSec = Math.max(1, Math.ceil(waitSeconds))
      clearBackoffTimer()
      triggerPause(safeSec)
      backoffTimer = setTimeout(() => {
        backoffTimer = null
        if (!cancelled && !ac.signal.aborted && paused) {
          triggerResume()
        }
      }, safeSec * 1000)
    }

    const onExternalAbort = () => {
      triggerCancel()
    }

    if (opts.signal?.aborted) {
      triggerCancel()
      opts.onComplete?.({ succeeded: 0, failed: 0 })
      return
    }
    opts.signal?.addEventListener('abort', onExternalAbort, { once: true })

    controllers.set(taskId, {
      pause: () => {
        clearBackoffTimer()
        triggerPause()
      },
      resume: triggerResume,
      cancel: triggerCancel,
      retryFailed: async () => {
        if (failedItems.length === 0) return
        const retryBatch = [...failedItems]
        await runBatch({
          label: `${opts.label} (Retry)`,
          items: retryBatch,
          concurrency,
          worker: opts.worker,
          onComplete: opts.onComplete,
        })
      },
    })

    const queue = [...opts.items]

    const runWorkerLoop = async () => {
      while (queue.length > 0 && !cancelled && !ac.signal.aborted) {
        await waitIfPaused()
        if (cancelled || ac.signal.aborted) break
        const item = queue.shift()
        if (!item) break
        try {
          await opts.worker(item.payload, ac.signal)
          if (cancelled || ac.signal.aborted) break
          succeededCount += 1
          store.recordSuccess(taskId)
        } catch (err) {
          if (cancelled || ac.signal.aborted) break
          if (isApiError(err) && err.status === 429) {
            queue.unshift(item)
            scheduleRateLimitBackoff(err.retryAfterSeconds ?? 5)
            continue
          }
          failedItems.push(item)
          store.recordFailure(taskId, {
            itemId: item.id,
            label: item.label,
            reason: err instanceof Error ? err.message : String(err),
          })
        }
      }
    }

    try {
      await Promise.all(Array.from({ length: concurrency }, () => runWorkerLoop()))

      if (!cancelled && !ac.signal.aborted) {
        store.setStatus(taskId, 'completed', undefined)
      }
      opts.onComplete?.({
        succeeded: succeededCount,
        failed: failedItems.length,
      })
    } finally {
      opts.signal?.removeEventListener('abort', onExternalAbort)
      clearBackoffTimer()
      controllers.delete(taskId)
    }
  }

  return {
    store,
    runBatch,
    getController: getBatchController,
  }
}
