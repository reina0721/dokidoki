<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkIcon, DkSkeleton, DkTonalRow } from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useSiteApi } from '../composables/useSiteApi.ts'

const { t } = useConsoleI18n()
const api = useSiteApi()

const topologyQ = useQuery({
  queryKey: ['site', 'topology', 'probe-row'],
  staleTime: 30_000,
  queryFn: ({ signal }) => api.getStorageTopology(signal),
})

const clusterMode = computed(() => topologyQ.data.value?.topology?.clusterMode)
const storeCount = computed(() => topologyQ.data.value?.topology?.stores?.length ?? 0)
const restartRequired = computed(() => Boolean(topologyQ.data.value?.cluster?.restartRequired))

const badgeTone = computed<'success' | 'warning' | 'danger' | 'neutral'>(() => {
  if (topologyQ.isError.value) return 'danger'
  if (!clusterMode.value || !topologyQ.data.value?.cluster) return 'neutral'
  if (restartRequired.value) return 'warning'
  return 'success'
})
</script>

<template>
  <RouterLink to="/site/storage-topology" custom v-slot="{ href, navigate }">
    <DkTonalRow :href="href" :action-label="t('site.widget.topologyTitle')" @click="navigate">
      <div class="dk-probe-row__meta">
        <span class="dk-probe-row__label">
          <DkIcon name="database" :size="14" />
          <span>{{ t('site.widget.topologyTitle') }}</span>
        </span>
        <span class="dk-probe-row__desc">
          <template v-if="clusterMode && !topologyQ.isError.value">
            {{ t('site.widget.topologySummary', { mode: clusterMode, count: storeCount }) }}
          </template>
          <template v-else-if="topologyQ.isError.value || !topologyQ.isFetching.value">
            {{ t('site.widget.topologyUnavailable') }}
          </template>
          <DkSkeleton v-else variant="line" width="148px" height="12px" />
        </span>
      </div>
      <DkSkeleton
        v-if="topologyQ.isPending.value && !topologyQ.data.value"
        variant="pill"
        width="72px"
        height="20px"
      />
      <DkBadge v-else :tone="badgeTone" :icon="restartRequired ? 'alert-triangle' : 'database'" size="sm">
        <template v-if="topologyQ.isError.value">{{ t('site.widget.topologyError') }}</template>
        <template v-else-if="restartRequired">{{ t('site.runtimeConfig.restartRequired') }}</template>
        <template v-else>{{ clusterMode ?? '—' }}</template>
      </DkBadge>
    </DkTonalRow>
  </RouterLink>
</template>

<style scoped>
.dk-probe-row__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.dk-probe-row__label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
}

.dk-probe-row__desc {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
