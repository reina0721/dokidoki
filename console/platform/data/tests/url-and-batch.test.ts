import { ApiError } from '~/sdk'
import { DkExtensionSlot, bootDomainRegistry, resetDomainRegistryForTest } from '~/platform/shell'
import { dismissToast, useToast } from '~/ui'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, effectScope, h, nextTick, reactive } from 'vue'
import { reportApiErrorToast } from '../composables/useApiClient.ts'
import { getBatchController, useBatchTask } from '../composables/useBatchTask.ts'
import { useUrlTableState } from '../composables/useUrlTableState.ts'
import { useBatchTasksStore } from '../stores/batchTasks.ts'

const mockRoute = reactive({
  path: '/identity/users',
  hash: '',
  query: {} as Record<string, string>,
})

const replaceMock = vi.fn(async (target: { query?: Record<string, string>; hash?: string }) => {
  mockRoute.query = { ...target.query }
})

vi.mock('vue-router', () => ({
  useRoute: () => mockRoute,
  useRouter: () => ({ replace: replaceMock }),
}))

describe('useUrlTableState bidirectional sync & single debounced q replace', () => {
  beforeEach(() => {
    mockRoute.path = '/identity/users'
    mockRoute.hash = ''
    mockRoute.query = {}
    replaceMock.mockClear()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('debounces state.q edits into a single router.replace even when resetting state.page > 1', async () => {
    vi.useFakeTimers()
    mockRoute.query = { page: '3' }

    const scope = effectScope()
    const table = scope.run(() =>
      useUrlTableState({
        sort: 'createdAt',
        dir: 'desc',
        filters: { status: '', uid: '' },
      }),
    )!

    try {
      expect(table.state.page).toBe(3)

      table.state.q = 'cerasus'
      expect(table.state.page).toBe(1)
      await nextTick()

      // Must NOT fire an immediate synchronous router.replace on page 3 -> 1 reset
      expect(replaceMock).toHaveBeenCalledTimes(0)

      table.state.q = 'cerasus-admin'
      await nextTick()
      expect(replaceMock).toHaveBeenCalledTimes(0)

      await vi.advanceTimersByTimeAsync(165)
      expect(replaceMock).toHaveBeenCalledTimes(1)
      expect(mockRoute.query).toEqual({ q: 'cerasus-admin' })
    } finally {
      scope.stop()
    }
  })

  it('hydrates state from browser Back/Forward and Cmd+K same-path query jumps without infinite loops', async () => {
    const scope = effectScope()
    const table = scope.run(() =>
      useUrlTableState({
        sort: 'createdAt',
        dir: 'desc',
        filters: { status: '', uid: '' },
      }),
    )!

    try {
      // Simulate Cmd+K Quick Jump pushing ?uid=1001 on the same /identity/users route
      mockRoute.query = { uid: '1001' }
      await nextTick()
      expect(table.state.filters.uid).toBe('1001')
      expect(replaceMock).toHaveBeenCalledTimes(0)

      // Simulate browser Back button returning to ?q=sakura&page=4&sort=uid&dir=asc&status=active
      mockRoute.query = {
        q: 'sakura',
        page: '4',
        sort: 'uid',
        dir: 'asc',
        status: 'active',
      }
      await nextTick()

      expect(table.state.q).toBe('sakura')
      expect(table.state.page).toBe(4)
      expect(table.state.sort).toBe('uid')
      expect(table.state.dir).toBe('asc')
      expect(table.state.filters.status).toBe('active')
      expect(table.state.filters.uid).toBe('')
      expect(replaceMock).toHaveBeenCalledTimes(0)

      // Reset clears all filters in a single router.replace
      table.reset()
      await nextTick()
      expect(replaceMock).toHaveBeenCalledTimes(1)
      expect(mockRoute.query).toEqual({})
    } finally {
      scope.stop()
    }
  })
})

describe('useBatchTask controller cleanup, immediate 429 abort & High-Sec toast suppression', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('deletes batch controller on completion, failure, cancel, and dismissTask, and aborts 60s 429 wait immediately', async () => {
    const { runBatch } = useBatchTask()
    const store = useBatchTasksStore()

    // 1. Completion cleanup
    let completedId = ''
    await runBatch({
      label: 'Approve videos',
      items: [{ id: '1', label: 'DK1', payload: '1' }],
      worker: async () => {
        completedId = store.activeTask!.id
        expect(getBatchController(completedId)).toBeDefined()
      },
    })
    expect(completedId).not.toBe('')
    expect(getBatchController(completedId)).toBeUndefined()

    // 2. Failure cleanup
    let failedId = ''
    await runBatch({
      label: 'Failing batch',
      items: [{ id: '2', label: 'DK2', payload: '2' }],
      worker: async () => {
        failedId = store.activeTask!.id
        throw new Error('Permanent item failure')
      },
    })
    expect(store.activeTask?.failed).toBe(1)
    expect(getBatchController(failedId)).toBeUndefined()

    // 3. 60-second HTTP 429 backoff aborts immediately via AbortSignal / cancel without hanging
    let rateLimitedTaskId = ''
    let hit429Resolve!: () => void
    const hit429 = new Promise<void>((resolve) => {
      hit429Resolve = resolve
    })
    const abortController = new AbortController()

    const batchPromise = runBatch({
      label: 'Rate-limited batch',
      items: [{ id: '3', label: 'DK3', payload: '3' }],
      concurrency: 1,
      signal: abortController.signal,
      worker: async () => {
        rateLimitedTaskId = store.activeTask!.id
        queueMicrotask(hit429Resolve)
        throw new ApiError({
          status: 429,
          code: 'ratelimit.exceeded',
          message: 'Too many requests',
          retryAfterSeconds: 60,
        })
      },
    })

    await hit429
    await nextTick()
    expect(store.activeTask?.status).toBe('paused')
    expect(getBatchController(rateLimitedTaskId)).toBeDefined()

    const start = performance.now()
    abortController.abort()
    await batchPromise
    expect(performance.now() - start).toBeLessThan(200)
    expect(store.activeTask?.status).toBe('cancelled')
    expect(getBatchController(rateLimitedTaskId)).toBeUndefined()

    // 4. dismissTask() aborts and removes active controller immediately
    let dismissedTaskId = ''
    let enteredWorker!: () => void
    const workerStarted = new Promise<void>((resolve) => {
      enteredWorker = resolve
    })
    const dismissRun = runBatch({
      label: 'Dismissed batch',
      items: [{ id: '4', label: 'DK4', payload: '4' }],
      worker: async (_item, signal) => {
        dismissedTaskId = store.activeTask!.id
        enteredWorker()
        await new Promise<void>((resolve) => {
          signal.addEventListener('abort', () => resolve(), { once: true })
        })
      },
    })

    await workerStarted
    expect(getBatchController(dismissedTaskId)).toBeDefined()
    store.dismissTask(dismissedTaskId)
    expect(getBatchController(dismissedTaskId)).toBeUndefined()
    await dismissRun
  })

  it('suppresses duplicate red error toast when 401 auth.bearer_required opens High-Sec modal', () => {
    const toast = useToast()
    while (toast.items.length > 0) {
      dismissToast(toast.items[0]!.id)
    }

    reportApiErrorToast(
      new ApiError({
        status: 401,
        code: 'auth.bearer_required',
        message: 'Bearer elevation required',
        requestId: 'req-hs-1',
      }),
    )
    expect(toast.items).toHaveLength(0)

    reportApiErrorToast(
      new ApiError({
        status: 403,
        code: 'auth.forbidden',
        message: 'Permission denied',
        requestId: 'req-403',
      }),
    )
    expect(toast.items).toHaveLength(1)
    while (toast.items.length > 0) {
      dismissToast(toast.items[0]!.id)
    }
  })

  it('mounts only the active tab lazily in DkExtensionSlot layout="tabs"', async () => {
    const { mount } = await import('@vue/test-utils')
    resetDomainRegistryForTest()
    const loaderA = vi.fn(async () => ({
      default: defineComponent({ render: () => h('div', { class: 'tab-a-pane' }, 'Pane A') }),
    }))
    const loaderB = vi.fn(async () => ({
      default: defineComponent({ render: () => h('div', { class: 'tab-b-pane' }, 'Pane B') }),
    }))

    await bootDomainRegistry([
      {
        id: 'domain.test',
        version: '1.0.0',
        hosts: ['console'],
        contributions: {
          slots: async () => [
            {
              id: 'test.tab.a',
              pointId: 'identity.user-detail.tabs@1',
              order: 10,
              titleKey: 'Uploads',
              component: loaderA,
            },
            {
              id: 'test.tab.b',
              pointId: 'identity.user-detail.tabs@1',
              order: 20,
              titleKey: 'Moderation',
              component: loaderB,
            },
          ],
        },
      },
    ])

    const wrapper = mount(DkExtensionSlot, {
      props: {
        pointId: 'identity.user-detail.tabs@1',
        layout: 'tabs',
      },
    })

    try {
      await vi.waitFor(() => expect(wrapper.find('.tab-a-pane').exists()).toBe(true))
      expect(loaderA).toHaveBeenCalledTimes(1)
      expect(loaderB).toHaveBeenCalledTimes(0)

      const tabs = wrapper.findAll('[role="tab"]')
      expect(tabs).toHaveLength(2)
      await tabs[1]!.trigger('click')
      await vi.waitFor(() => expect(wrapper.find('.tab-b-pane').exists()).toBe(true))
      expect(loaderB).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
      resetDomainRegistryForTest()
    }
  })
})
