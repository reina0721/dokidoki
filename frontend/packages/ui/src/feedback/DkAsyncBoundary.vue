<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import DkEmptyState from '../components/DkEmptyState.vue'
import DkQueryError from '../components/DkQueryError.vue'
import DkStateTransition from '../motion/DkStateTransition.vue'
import { useAsyncVisualState } from '../motion/useAsyncVisualState.ts'
import DkLinearProgress from './DkLinearProgress.vue'
import DkSkeleton from './DkSkeleton.vue'

const props = withDefaults(
  defineProps<{
    loading?: boolean
    failed?: boolean
    empty?: boolean
    hasData?: boolean
    resolved?: boolean
    scopeKey?: string | number
    skeletonVariant?: 'line' | 'heading' | 'pill' | 'rect' | 'circle' | 'card' | 'stat' | 'detail' | 'queue'
    skeletonLines?: number
    emptyIcon?: string
    emptyTitle?: string
    emptyDescription?: string
    emptyActionLabel?: string
    showProgress?: boolean
  }>(),
  {
    loading: false,
    failed: false,
    empty: false,
    hasData: false,
    resolved: false,
    scopeKey: undefined,
    skeletonVariant: 'queue',
    skeletonLines: undefined,
    emptyIcon: undefined,
    emptyTitle: '—',
    emptyDescription: undefined,
    emptyActionLabel: undefined,
    showProgress: true,
  },
)

defineEmits<{
  retry: []
  'empty-action': []
}>()

const visual = useAsyncVisualState({
  loading: () => props.loading,
  failed: () => props.failed,
  hasData: () => props.hasData,
  resolvedHint: () => props.resolved,
  scopeKey: props.scopeKey !== undefined ? () => props.scopeKey : undefined,
})

const settling = ref(false)
let settleTimer: ReturnType<typeof setTimeout> | undefined

watch(visual.settleCount, () => {
  if (settleTimer) clearTimeout(settleTimer)
  settling.value = true
  settleTimer = setTimeout(() => {
    settling.value = false
    settleTimer = undefined
  }, 320)
})

onBeforeUnmount(() => {
  if (settleTimer) clearTimeout(settleTimer)
})
</script>

<template>
  <div class="dk-async-boundary" :aria-busy="loading || undefined">
    <DkLinearProgress
      v-if="showProgress"
      :active="visual.isWarmRefreshing.value"
      attached="top"
    />

    <DkStateTransition>
      <div v-if="visual.isColdLoading.value" key="cold" class="dk-async-boundary__stage">
        <slot name="skeleton">
          <DkSkeleton :variant="skeletonVariant" :lines="skeletonLines" />
        </slot>
      </div>

      <div v-else-if="failed && !hasData" key="error" class="dk-async-boundary__stage">
        <slot name="error">
          <DkQueryError @retry="$emit('retry')" />
        </slot>
      </div>

      <div v-else-if="empty" key="empty" class="dk-async-boundary__stage">
        <slot name="empty">
          <DkEmptyState
            :icon="emptyIcon"
            :title="emptyTitle"
            :description="emptyDescription"
            :action-label="emptyActionLabel"
            @action="$emit('empty-action')"
          />
        </slot>
      </div>

      <div
        v-else
        key="ready"
        class="dk-async-boundary__stage"
        :class="{ 'dk-async-boundary__stage--settled': settling }"
      >
        <slot />
      </div>
    </DkStateTransition>
  </div>
</template>

<style scoped>
.dk-async-boundary {
  position: relative;
  display: flex;
  flex-direction: column;
  min-inline-size: 0;
}

.dk-async-boundary__stage {
  display: flex;
  flex-direction: column;
  min-inline-size: 0;
  border-radius: var(--dk-radius-md);
}

.dk-async-boundary__stage--settled {
  animation: dk-refresh-settle 320ms var(--dk-ease-out-smooth);
}
</style>
