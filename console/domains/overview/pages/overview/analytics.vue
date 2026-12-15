<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { useRouteQueryState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkButton,
  DkDateRangePicker,
  DkElevatedCard,
  DkEmptyState,
  DkSkeletonChart,
  DkSkeletonGroup,
  DkSkeletonStatGrid,
  DkSkeletonTable,
  DkStageTransition,
  DkStatCard,
  DkTabs,
  DkWorkPage,
} from '~/ui'
import { computed, ref, watch } from 'vue'
import { biRead } from '../../access.ts'
import BiMaintenance from '../../components/BiMaintenance.vue'
import BiRefreshNotice from '../../components/BiRefreshNotice.vue'
import BiReportDetails from '../../components/BiReportDetails.vue'
import {
  MAX_BI_DAYS,
  canShowCachedReport,
  policyLimit,
  rangeDays,
  readAccessDenied,
  startForSpan,
  validRange,
} from '../../composables/biReportState.ts'
import { useBiPresentation } from '../../composables/useBiPresentation.ts'
import { useBiReport, type ReportKey } from '../../composables/useOverviewQueries.ts'

const { t } = useConsoleI18n()
const { can } = usePermission()
const now = Date.now()
const from = useRouteQueryState('from', new Date(now - 13 * 86_400_000).toISOString().slice(0, 10))
const to = useRouteQueryState('to', new Date(now).toISOString().slice(0, 10))
const definitions = [
  ['overview', 'tabOverview', 'dashboard'],
  ['retention', 'tabRetention', 'users'],
  ['content-flow', 'tabContentFlow', 'film'],
  ['moderation-sla', 'tabModerationSla', 'shield'],
  ['revenue', 'tabRevenue', 'coins'],
] as const
const tabIds = definitions.map(([id]) => id)
const selected = useRouteQueryState<ReportKey>('tab', 'overview', {
  allowed: tabIds,
})
const tabs = computed(() =>
  definitions.map(([id, name, icon]) => ({ id, label: t('overview.bi.' + name), icon })),
)
const rejected = ref<{ from: string; to: string; limit: number }>()
const policyDays = computed(() =>
  rejected.value?.from === from.value && rejected.value?.to === to.value ? rejected.value.limit : undefined,
)
const maxDays = computed(() => policyDays.value ?? MAX_BI_DAYS)
const days = computed(() => rangeDays(from.value, to.value))
const tooLong = computed(() => days.value > maxDays.value)
const valid = computed(() => validRange(from.value, to.value, maxDays.value))
const queries = {
  overview: useBiReport('overview', from, to, selected, maxDays),
  retention: useBiReport('retention', from, to, selected, maxDays),
  'content-flow': useBiReport('content-flow', from, to, selected, maxDays),
  'moderation-sla': useBiReport('moderation-sla', from, to, selected, maxDays),
  revenue: useBiReport('revenue', from, to, selected, maxDays),
}
const query = computed(() => queries[selected.value])
const present = useBiPresentation()
const view = computed(() => {
  switch (selected.value) {
    case 'retention': return present.retention(queries.retention.data.value)
    case 'content-flow': return present.content(queries['content-flow'].data.value)
    case 'moderation-sla': return present.moderation(queries['moderation-sla'].data.value)
    case 'revenue': return present.revenue(queries.revenue.data.value)
    default: return present.overview(queries.overview.data.value)
  }
})
const denied = computed(() => readAccessDenied(query.value.error.value))
const cached = computed(
  () =>
    valid.value
    && query.value.isError.value
    && query.value.data.value != null
    && canShowCachedReport(query.value.error.value),
)
function learnLimit(limit: number) {
  rejected.value = { from: from.value, to: to.value, limit }
}
watch(
  () => query.value.error.value,
  (err) => {
    const limit = policyLimit(err)
    if (limit) learnLimit(limit)
  },
  { immediate: true },
)
function shorten() {
  const start = startForSpan(to.value, maxDays.value)
  if (start) from.value = start
}
const errorHint = computed(() => {
  const err = query.value.error.value
  return err && 'code' in err && err.code === 'analytics.range_too_large'
    ? t('overview.report.shortenRange')
    : t('overview.report.retryHint')
})
function select(id: string) {
  if (definitions.some(([key]) => key === id)) selected.value = id as ReportKey
}
function refresh() {
  if (valid.value && can(biRead)) void query.value.refetch()
}
</script>

<template>
  <DkWorkPage class="dk-bi-page" :title="t('overview.bi.title')" :description="t('overview.bi.subtitle')">
    <template #actions>
      <BiMaintenance v-if="can(biRead) && !denied" :from="from" :to="to" :max-days="maxDays" @range-limit="learnLimit" />
    </template>

    <DkElevatedCard v-if="!can(biRead) || denied">
      <DkEmptyState
        icon="lock"
        :title="t('overview.report.noAccess')"
        :action-label="can(biRead) ? t('overview.report.retry') : undefined"
        @action="refresh"
      />
    </DkElevatedCard>

    <template v-else>
      <div class="bi-toolbar">
        <DkDateRangePicker
          v-model:from="from"
          v-model:to="to"
          :label="t('overview.report.period')"
          :from-label="t('overview.bi.startDate')"
          :to-label="t('overview.bi.endDate')"
        />
        <DkButton
          size="sm"
          variant="tonal"
          icon="refresh"
          :disabled="!valid"
          :loading="query.isFetching.value"
          @click="refresh"
        >
          {{ t('overview.common.refresh') }}
        </DkButton>
      </div>

      <DkTabs :model-value="selected" :items="tabs" @update:model-value="select" />

      <DkStageTransition
        :stage-key="selected"
        :order="tabIds"
        class="bi-body"
        role="region"
        :aria-label="tabs.find(tab => tab.id === selected)?.label"
        :aria-busy="query.isFetching.value"
      >
        <DkElevatedCard v-if="tooLong" class="bi-state">
          <DkEmptyState
            icon="calendar"
            :title="t('overview.report.invalidRange')"
            :description="t(policyDays ? 'overview.report.maxDays' : 'overview.report.hardMax', { count: maxDays })"
            :action-label="t('overview.report.useLastDays', { count: maxDays })"
            @action="shorten"
          />
        </DkElevatedCard>

        <DkElevatedCard v-else-if="!valid" class="bi-state">
          <DkEmptyState icon="calendar" :title="t('overview.report.invalidRange')" />
        </DkElevatedCard>

        <DkElevatedCard v-else-if="query.isError.value && !cached" class="bi-state">
          <DkEmptyState
            icon="alert-triangle"
            :title="t('overview.report.error')"
            :description="errorHint"
            :action-label="t('overview.report.retry')"
            @action="refresh"
          />
        </DkElevatedCard>

        <DkAsyncBoundary
          v-else
          :loading="query.isFetching.value"
          :has-data="query.data.value != null"
          :resolved="query.data.value != null || (!query.isPending.value && !query.isError.value)"
          :scope-key="selected"
          @retry="refresh"
        >
          <template #skeleton>
            <DkSkeletonGroup :label="t('overview.report.loading')" show-label gap="lg">
              <DkSkeletonStatGrid :count="4" :columns="4" />
              <DkSkeletonChart v-if="selected !== 'retention'" />
              <DkSkeletonTable :columns="6" :rows="5" card />
            </DkSkeletonGroup>
          </template>

          <div class="bi-report-canvas">
            <BiRefreshNotice
              v-if="cached"
              :fetched-at="query.dataUpdatedAt.value"
              :busy="query.isFetching.value"
              @retry="refresh"
            />

            <div class="bi-metrics">
              <DkStatCard
                v-for="item in view.metrics"
                :key="item.label"
                v-bind="item"
              />
            </div>

            <DkElevatedCard v-if="!view.rows.length" class="bi-state">
              <DkEmptyState
                icon="calendar"
                :title="t('overview.report.empty')"
                :description="t('overview.report.emptyHint')"
              />
            </DkElevatedCard>

            <BiReportDetails v-else :view="view" :cohort="selected === 'retention'" />
          </div>
        </DkAsyncBoundary>
      </DkStageTransition>
    </template>
  </DkWorkPage>
</template>

<style scoped>
.dk-bi-page { container-type: inline-size; }
.bi-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: .65rem; min-width: 0; --dk-button-height: var(--dk-control-height); }
.bi-body, .bi-report-canvas { display: grid; min-width: 0; align-content: start; gap: var(--dk-layout-gap, 18px); }
.bi-metrics { --dk-stat-grid-row: span 3; --dk-stat-grid-tracks: subgrid; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: clamp(.55rem, 1.2vw, 1rem); }
.bi-state { position: relative; overflow: hidden; display: grid; align-content: center; min-height: clamp(13rem, 28vh, 20rem); }
@container (max-width: 46rem) { .bi-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@container (max-width: 19rem) { .bi-metrics { grid-template-columns: minmax(0, 1fr); } }
</style>
