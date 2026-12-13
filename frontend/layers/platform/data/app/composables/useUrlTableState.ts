import { readWorkbenchPreferences, updateWorkbenchPreferences } from '@dokidoki/ui'
import { computed, onScopeDispose, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

export interface UrlTableDefaults<TFilters extends Record<string, string>> {
  pageSize?: number
  sort?: string
  dir?: 'asc' | 'desc'
  filters: TFilters
}

export function useUrlTableState<TFilters extends Record<string, string>>(
  defaults: UrlTableDefaults<TFilters>,
) {
  const route = useRoute()
  const router = useRouter()

  const readString = (key: string, fallback = ''): string => {
    const raw = route.query[key]
    if (Array.isArray(raw)) return String(raw[0] ?? fallback)
    return raw !== undefined && raw !== null ? String(raw) : fallback
  }

  const readNumber = (key: string, fallback: number): number => {
    const n = Number.parseInt(readString(key, String(fallback)), 10)
    return Number.isFinite(n) && n > 0 ? n : fallback
  }

  const ownerPath = route.path
  const wbPrefs = readWorkbenchPreferences()
  const savedPageSize = wbPrefs.tablePageSizes[ownerPath]
  const fallbackPageSize = savedPageSize ?? defaults.pageSize ?? wbPrefs.defaultPageSize ?? 20

  const state = reactive({
    page: readNumber('page', 1),
    pageSize: readNumber('pageSize', fallbackPageSize),
    q: readString('q', ''),
    sort: readString('sort', defaults.sort ?? ''),
    dir: (readString('dir', defaults.dir ?? 'desc') === 'asc' ? 'asc' : 'desc') as 'asc' | 'desc',
    cursor: readString('cursor', ''),
    filters: Object.fromEntries(
      Object.entries(defaults.filters).map(([k, v]) => [k, readString(k, v)]),
    ) as TFilters,
  })

  const managed = ['page', 'pageSize', 'q', 'sort', 'dir', 'cursor', ...Object.keys(defaults.filters)]
  const syncToUrl = () => {
    if (route.path !== ownerPath) return
    const query = { ...route.query }
    for (const key of managed) delete query[key]
    if (state.page > 1) query.page = String(state.page)
    if (state.pageSize !== (defaults.pageSize ?? 20)) query.pageSize = String(state.pageSize)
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
    void router.replace({ query, hash: route.hash })
  }

  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  onScopeDispose(() => { if (debounceTimer) clearTimeout(debounceTimer) })
  const scheduleSync = () => {
    if (debounceTimer) clearTimeout(debounceTimer)
    debounceTimer = setTimeout(syncToUrl, 160)
  }

  watch(
    () => state.pageSize,
    (next) => {
      if (Number.isInteger(next) && next >= 5 && next <= 200) {
        updateWorkbenchPreferences({ tablePageSizes: { [ownerPath]: next } })
      }
    },
  )

  watch(
    () => [state.page, state.pageSize, state.sort, state.dir, state.cursor, { ...state.filters }],
    () => syncToUrl(),
    { deep: true },
  )

  watch(
    () => state.q,
    () => {
      state.page = 1
      state.cursor = ''
      scheduleSync()
    },
  )

  const hasActiveFilters = computed(() => {
    if (state.q.trim()) return true
    return Object.entries(defaults.filters).some(
      ([k, defVal]) => ((state.filters as Record<string, string>)[k] ?? '') !== defVal,
    )
  })

  function reset() {
    state.page = 1
    state.q = ''
    state.cursor = ''
    state.sort = defaults.sort ?? ''
    state.dir = defaults.dir ?? 'desc'
    for (const [k, v] of Object.entries(defaults.filters)) {
      ;(state.filters as Record<string, string>)[k] = v
    }
  }

  return {
    state,
    hasActiveFilters,
    reset,
    syncToUrl,
  }
}
