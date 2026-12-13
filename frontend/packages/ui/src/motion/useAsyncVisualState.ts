import { computed, readonly, ref, watch, type ComputedRef, type DeepReadonly, type Ref } from 'vue'

export interface AsyncVisualStateOptions {
  loading: () => boolean
  failed?: () => boolean
  hasData?: () => boolean
  resolvedHint?: () => boolean
  scopeKey?: () => unknown
}

export interface AsyncVisualState {
  hasResolved: DeepReadonly<Ref<boolean>>
  isColdLoading: ComputedRef<boolean>
  isWarmRefreshing: ComputedRef<boolean>
  settleCount: DeepReadonly<Ref<number>>
  reset: () => void
}

/**
 * Governs the cold-vs-warm async lifecycle so an already-resolved view (including a resolved
 * empty dataset with 0 items) never regresses to cold skeletons when manually refreshed.
 */
export function useAsyncVisualState(options: AsyncVisualStateOptions): AsyncVisualState {
  const hasResolved = ref(Boolean(options.hasData?.() || options.resolvedHint?.()))
  const settleCount = ref(0)
  let wasWarmRefreshing = false

  if (options.scopeKey) {
    watch(options.scopeKey, () => {
      hasResolved.value = Boolean(options.hasData?.() || options.resolvedHint?.())
      wasWarmRefreshing = false
    })
  }

  watch(
    [
      options.loading,
      () => Boolean(options.failed?.()),
      () => Boolean(options.hasData?.()),
      () => Boolean(options.resolvedHint?.()),
    ],
    ([isLoading, isFailed, dataPresent, hinted]) => {
      if (dataPresent || hinted || (!isLoading && !isFailed)) {
        hasResolved.value = true
      }

      const warmNow = isLoading && (dataPresent || hasResolved.value)
      if (warmNow) {
        wasWarmRefreshing = true
      } else if (wasWarmRefreshing) {
        wasWarmRefreshing = false
        if (!isFailed) {
          settleCount.value += 1
        }
      }
    },
    { immediate: true },
  )

  const isColdLoading = computed(
    () => options.loading() && !options.hasData?.() && !hasResolved.value,
  )
  const isWarmRefreshing = computed(
    () => options.loading() && Boolean(options.hasData?.() || hasResolved.value),
  )

  function reset() {
    hasResolved.value = false
    wasWarmRefreshing = false
  }

  return {
    hasResolved: readonly(hasResolved),
    isColdLoading,
    isWarmRefreshing,
    settleCount: readonly(settleCount),
    reset,
  }
}
