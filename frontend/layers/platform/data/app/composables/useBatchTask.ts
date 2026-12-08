import { isApiError } from '@dokidoki/contracts'
import { useBatchTasksStore } from '../stores/batchTasks.ts'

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

export function getBatchController(taskId: string): ActiveBatchController | undefined {
  return controllers.get(taskId)
}

export function useBatchTask() {
  const store = useBatchTasksStore()

  async function runBatch<T>(opts: {
    label: string
    items: readonly BatchWorkItem<T>[]
    concurrency?: number
    worker: (item: T, signal: AbortSignal) => Promise<void>
    onComplete?: (summary: { succeeded: number; failed: number }) => void
  }): Promise<void> {
    if (opts.items.length === 0) return

    const taskId = `batch-${Date.now()}`
    const concurrency = Math.max(1, Math.min(opts.concurrency ?? 4, 8))
    let paused = false
    let cancelled = false
    let resumeResolvers: Array<() => void> = []
    const failedItems: BatchWorkItem<T>[] = []
    const ac = new AbortController()

    store.startTask(taskId, opts.label, opts.items.length)

    const waitIfPaused = async () => {
      while (paused && !cancelled) {
        await new Promise<void>(resolve => {
          resumeResolvers.push(resolve)
        })
      }
    }

    const triggerPause = (retryAfterSeconds?: number) => {
      paused = true
      store.setStatus(taskId, 'paused', retryAfterSeconds)
    }

    const triggerResume = () => {
      paused = false
      store.setStatus(taskId, 'running', undefined)
      const list = resumeResolvers
      resumeResolvers = []
      for (const fn of list) fn()
    }

    const triggerCancel = () => {
      cancelled = true
      paused = false
      ac.abort()
      const list = resumeResolvers
      resumeResolvers = []
      for (const fn of list) fn()
      store.setStatus(taskId, 'cancelled', undefined)
    }

    controllers.set(taskId, {
      pause: () => triggerPause(),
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
      while (queue.length > 0 && !cancelled) {
        await waitIfPaused()
        if (cancelled) break
        const item = queue.shift()
        if (!item) break
        try {
          await opts.worker(item.payload, ac.signal)
          store.recordSuccess(taskId)
        } catch (err) {
          if (cancelled) break
          if (isApiError(err) && err.status === 429) {
            queue.unshift(item)
            const waitSec = err.retryAfterSeconds ?? 5
            triggerPause(waitSec)
            setTimeout(() => {
              if (!cancelled && paused) {
                triggerResume()
              }
            }, waitSec * 1000)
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

    await Promise.all(Array.from({ length: concurrency }, () => runWorkerLoop()))

    if (!cancelled) {
      store.setStatus(taskId, 'completed', undefined)
    }
    opts.onComplete?.({
      succeeded: store.activeTask?.succeeded ?? 0,
      failed: store.activeTask?.failed ?? 0,
    })
  }

  return {
    store,
    runBatch,
    getController: getBatchController,
  }
}
