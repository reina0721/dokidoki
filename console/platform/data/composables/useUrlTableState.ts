import { readWorkbenchPreferences, updateWorkbenchPreferences } from '~/ui'
import { computed, onScopeDispose, reactive, watch } from 'vue'
import { useRoute, useRouter, type LocationQuery } from 'vue-router'

export interface UrlTableDefaults<TFilters extends Record<string, string>> {
  pageSize?: number
  sort?: string
  dir?: 'asc' | 'desc'
  filters: TFilters
}

function normalizeQueryVal(raw: unknown): string {
  if (Array.isArray(raw)) {
    return raw[0] !== undefined && raw[0] !== null ? String(raw[0]) : ''
  }
  return raw !== undefined && raw !== null ? String(raw) : ''
}

function serializeQuery(query: Record<string, unknown> | LocationQuery | undefined): string {
  if (!query) return ''
  const entries: Array<[string, string]> = []
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === null) continue
    if (Array.isArray(v)) {
      if (v.length === 0) continue
      entries.push([k, v.map(item => (item === null || item === undefined ? '' : String(item))).join('\u0000')])
    } else {
      entries.push([k, String(v)])
    }
  }
  entries.sort((a, b) => a[0].localeCompare(b[0]))
  return entries.map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`).join('&')
}

export function useUrlTableState<TFilters extends Record<string, string>>(
  defaults: UrlTableDefaults<TFilters>,
) {
  const route = useRoute()
  const router = useRouter()

  const readStringFrom = (query: LocationQuery | Record<string, unknown>, key: string, fallback = ''): string => {
    const raw = query[key]
    if (Array.isArray(raw)) return raw[0] !== undefined && raw[0] !== null ? String(raw[0]) : fallback
    return raw !== undefined && raw !== null ? String(raw) : fallback
  }

  const readNumberFrom = (query: LocationQuery | Record<string, unknown>, key: string, fallback: number): number => {
    const n = Number.parseInt(readStringFrom(query, key, String(fallback)), 10)
    return Number.isFinite(n) && n > 0 ? n : fallback
  }

  const ownerPath = route.path
  const wbPrefs = readWorkbenchPreferences()
  const savedPageSize = wbPrefs.tablePageSizes[ownerPath]
  const fallbackPageSize = savedPageSize ?? defaults.pageSize ?? wbPrefs.defaultPageSize ?? 20
  const filterKeys = Object.keys(defaults.filters)
  const managed = ['page', 'pageSize', 'q', 'sort', 'dir', 'cursor', ...filterKeys]

  const state = reactive({
    page: readNumberFrom(route.query, 'page', 1),
    pageSize: readNumberFrom(route.query, 'pageSize', fallbackPageSize),
    q: readStringFrom(route.query, 'q', ''),
    sort: readStringFrom(route.query, 'sort', defaults.sort ?? ''),
    dir: (readStringFrom(route.query, 'dir', defaults.dir ?? 'desc') === 'asc' ? 'asc' : 'desc') as 'asc' | 'desc',
    cursor: readStringFrom(route.query, 'cursor', ''),
    filters: Object.fromEntries(
      Object.entries(defaults.filters).map(([k, v]) => [k, readStringFrom(route.query, k, v)]),
    ) as TFilters,
  })

  const computeStateSignature = (): string => {
    const filterPart = filterKeys.map(k => `${k}:${(state.filters as Record<string, string>)[k] ?? ''}`).join('|')
    return `${state.page}|${state.pageSize}|${state.q.trim()}|${state.sort}|${state.dir}|${state.cursor}|${filterPart}`
  }

  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  let applyingFromRoute = false
  let inBatchReset = false
  let qResetPageInTick = false
  let lastSyncedQuerySig = serializeQuery(route.query)
  let lastSyncedStateSig = computeStateSignature()

  const clearPendingDebounce = () => {
    if (debounceTimer !== null) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  onScopeDispose(clearPendingDebounce)

  const buildTargetQuery = (): LocationQuery => {
    const query: LocationQuery = { ...route.query }
    for (const key of managed) delete query[key]
    if (state.page > 1) query.page = String(state.page)
    if (state.pageSize !== fallbackPageSize) query.pageSize = String(state.pageSize)
    if (state.q.trim()) query.q = state.q.trim()
    if (state.sort && state.sort !== (defaults.sort ?? '')) query.sort = state.sort
    if (state.dir !== (defaults.dir ?? 'desc')) query.dir = state.dir
    if (state.cursor) query.cursor = state.cursor
    for (const [k, defVal] of Object.entries(defaults.filters)) {
      const cur = (state.filters as Record<string, string>)[k] ?? ''
      if (cur && cur !== defVal) {
        query[k] = cur
      }
    }
    return query
  }

  const syncToUrl = () => {
    clearPendingDebounce()
    if (route.path !== ownerPath) return
    const query = buildTargetQuery()
    const nextQuerySig = serializeQuery(query)
    lastSyncedStateSig = computeStateSignature()
    lastSyncedQuerySig = nextQuerySig
    if (nextQuerySig === serializeQuery(route.query)) return
    void router.replace({ query, hash: route.hash })
  }

  const scheduleSync = () => {
    clearPendingDebounce()
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      syncToUrl()
    }, 160)
  }

  watch(
    () => state.pageSize,
    (next) => {
      if (applyingFromRoute) return
      if (Number.isInteger(next) && next >= 5 && next <= 200) {
        updateWorkbenchPreferences({ tablePageSizes: { [ownerPath]: next } })
      }
    },
  )

  watch(
    () => state.q,
    () => {
      if (applyingFromRoute || inBatchReset) return
      if (state.page !== 1 || state.cursor !== '') {
        qResetPageInTick = true
        state.page = 1
        state.cursor = ''
        queueMicrotask(() => {
          qResetPageInTick = false
        })
      }
      scheduleSync()
    },
    { flush: 'sync' },
  )

  watch(
    () => [state.page, state.pageSize, state.sort, state.dir, state.cursor, { ...state.filters }],
    () => {
      if (applyingFromRoute || inBatchReset) return
      if (qResetPageInTick) {
        qResetPageInTick = false
        return
      }
      if (computeStateSignature() === lastSyncedStateSig) return
      syncToUrl()
    },
    { deep: true },
  )

  watch(
    () => route.query,
    (nextQuery) => {
      if (route.path !== ownerPath) return
      const incomingSig = serializeQuery(nextQuery)
      if (incomingSig === lastSyncedQuerySig) return

      clearPendingDebounce()
      qResetPageInTick = false
      lastSyncedQuerySig = incomingSig

      applyingFromRoute = true
      try {
        const nextPage = readNumberFrom(nextQuery, 'page', 1)
        const nextPageSize = readNumberFrom(nextQuery, 'pageSize', fallbackPageSize)
        const nextQ = normalizeQueryVal(nextQuery.q)
        const nextSort = readStringFrom(nextQuery, 'sort', defaults.sort ?? '')
        const nextDir: 'asc' | 'desc'
          = readStringFrom(nextQuery, 'dir', defaults.dir ?? 'desc') === 'asc' ? 'asc' : 'desc'
        const nextCursor = readStringFrom(nextQuery, 'cursor', '')

        if (state.q !== nextQ) state.q = nextQ
        if (state.page !== nextPage) state.page = nextPage
        if (state.pageSize !== nextPageSize) state.pageSize = nextPageSize
        if (state.sort !== nextSort) state.sort = nextSort
        if (state.dir !== nextDir) state.dir = nextDir
        if (state.cursor !== nextCursor) state.cursor = nextCursor

        const filtersRecord = state.filters as Record<string, string>
        for (const [k, defVal] of Object.entries(defaults.filters)) {
          const nextVal = readStringFrom(nextQuery, k, defVal)
          if (filtersRecord[k] !== nextVal) {
            filtersRecord[k] = nextVal
          }
        }
      } finally {
        applyingFromRoute = false
      }

      lastSyncedStateSig = computeStateSignature()
    },
    { deep: true },
  )

  const hasActiveFilters = computed(() => {
    if (state.q.trim()) return true
    return Object.entries(defaults.filters).some(
      ([k, defVal]) => ((state.filters as Record<string, string>)[k] ?? '') !== defVal,
    )
  })

  function reset() {
    clearPendingDebounce()
    qResetPageInTick = false
    inBatchReset = true
    try {
      state.page = 1
      state.q = ''
      state.cursor = ''
      state.sort = defaults.sort ?? ''
      state.dir = defaults.dir ?? 'desc'
      for (const [k, v] of Object.entries(defaults.filters)) {
        ;(state.filters as Record<string, string>)[k] = v
      }
    } finally {
      inBatchReset = false
    }
    syncToUrl()
  }

  return {
    state,
    hasActiveFilters,
    reset,
    syncToUrl,
  }
}
