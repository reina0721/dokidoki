import { ref, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

export interface RouteQueryStateOptions<T extends string> {
  readonly allowed?: readonly T[]
  readonly keepDefaultInUrl?: boolean
}

export function useRouteQueryState(
  key: string,
  defaultValue: string,
  options?: { readonly keepDefaultInUrl?: boolean },
): Ref<string>
export function useRouteQueryState<T extends string>(
  key: string,
  defaultValue: T,
  options: RouteQueryStateOptions<T>,
): Ref<T>
export function useRouteQueryState<T extends string = string>(
  key: string,
  defaultValue: T,
  options: RouteQueryStateOptions<T> = {},
): Ref<T> {
  const route = useRoute()
  const router = useRouter()
  const ownerPath = route.path

  function parseQueryValue(raw: unknown): T {
    const str = Array.isArray(raw) ? String(raw[0] ?? '') : raw !== undefined && raw !== null ? String(raw) : ''
    if (!str) return defaultValue
    if (options.allowed && options.allowed.length > 0) {
      return options.allowed.includes(str as T) ? (str as T) : defaultValue
    }
    return str as T
  }

  const state = ref<T>(parseQueryValue(route.query[key])) as Ref<T>

  watch(
    () => route.query[key],
    (nextRaw) => {
      if (route.path !== ownerPath) return
      const parsed = parseQueryValue(nextRaw)
      if (state.value !== parsed) {
        state.value = parsed
      }
    },
  )

  watch(state, (next) => {
    if (route.path !== ownerPath) return
    const currentInUrl = parseQueryValue(route.query[key])
    const rawExists = route.query[key] !== undefined
    if (currentInUrl === next && (next !== defaultValue || !rawExists || options.keepDefaultInUrl)) {
      return
    }
    const query = { ...route.query }
    if (!next || (next === defaultValue && !options.keepDefaultInUrl)) {
      delete query[key]
    } else {
      query[key] = next
    }
    void router.replace({ query, hash: route.hash })
  })

  return state
}
