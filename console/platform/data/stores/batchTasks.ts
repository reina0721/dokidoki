import type { DkBatchTaskSummary } from '~/ui'
import { defineStore } from 'pinia'

export interface RecentApiErrorEntry {
  readonly id: string
  readonly timestamp: string
  readonly status: number
  readonly code: string
  readonly message: string
  readonly requestId?: string
}

export interface BatchTaskFailureItem {
  readonly itemId: string
  readonly label: string
  readonly reason: string
}

export interface BatchTaskState extends DkBatchTaskSummary {
  failures: BatchTaskFailureItem[]
}

const dismissListeners = new Set<(taskId: string) => void>()

export function onBatchTaskDismissed(listener: (taskId: string) => void): () => void {
  dismissListeners.add(listener)
  return () => dismissListeners.delete(listener)
}

/**
 * Pure ephemeral UI store for batch task progress and diagnostics error history.
 * Strictly zero network/API client calls inside stores/.
 */
export const useBatchTasksStore = defineStore('dokidoki-batch-tasks', {
  state: () => ({
    activeTask: null as BatchTaskState | null,
    recentErrors: [] as RecentApiErrorEntry[],
  }),
  actions: {
    startTask(id: string, label: string, total: number) {
      this.activeTask = {
        id,
        label,
        total,
        succeeded: 0,
        failed: 0,
        status: 'running',
        failures: [],
      }
    },
    recordSuccess(id: string) {
      if (this.activeTask?.id === id) {
        this.activeTask.succeeded += 1
      }
    },
    recordFailure(id: string, failure: BatchTaskFailureItem) {
      if (this.activeTask?.id === id) {
        this.activeTask.failed += 1
        this.activeTask.failures.push(failure)
      }
    },
    setStatus(id: string, status: BatchTaskState['status'], retryAfterSeconds?: number) {
      if (this.activeTask?.id === id) {
        this.activeTask.status = status
        this.activeTask.retryAfterSeconds = retryAfterSeconds
      }
    },
    dismissTask(id: string) {
      if (this.activeTask?.id === id) {
        this.activeTask = null
      }
      for (const listener of dismissListeners) {
        try {
          listener(id)
        } catch {
          // Ignore listener cleanup errors
        }
      }
    },
    pushApiError(entry: Omit<RecentApiErrorEntry, 'id' | 'timestamp'>) {
      this.recentErrors.unshift({
        id: `err-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        timestamp: new Date().toISOString(),
        ...entry,
      })
      if (this.recentErrors.length > 50) {
        this.recentErrors.length = 50
      }
    },
    clearErrors() {
      this.recentErrors = []
    },
  },
})
