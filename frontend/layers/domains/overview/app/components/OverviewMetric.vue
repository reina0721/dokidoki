<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useBiPresentation } from '../composables/useBiPresentation.ts'
import { canShowCachedReport, readAccessDenied } from '../composables/biReportState.ts'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const props = defineProps<{ index: 0 | 1 | 2 | 3 }>()
const { t } = useConsoleI18n()
const query = useBiOverviewQuery()
const present = useBiPresentation()
const denied = computed(() => readAccessDenied(query.error.value))
const available = computed(() => !query.isError.value || canShowCachedReport(query.error.value))
const metric = computed(() => present.overviewMetrics(available.value ? query.data.value : undefined)[props.index]!)
const hint = computed(() => {
  if (denied.value) return t('overview.report.noAccess')
  if (query.isError.value) return t(available.value && query.data.value != null ? 'overview.report.showingCached' : 'overview.report.error')
  if (query.isPending.value) return t('overview.report.loading')
  return query.data.value?.series?.length ? metric.value.hint : t('overview.report.empty')
})
</script>

<template>
  <DkStatCard
    v-if="denied"
    v-bind="metric"
    :hint="hint"
  />
  <RouterLink v-else to="/overview/analytics" custom v-slot="{ href, navigate }">
    <DkStatCard
      v-bind="metric"
      :hint="hint"
      :href="href"
      :loading="query.isPending.value && !query.data.value"
      :refreshing="query.isFetching.value && Boolean(query.data.value)"
      @click="navigate"
    />
  </RouterLink>
</template>
