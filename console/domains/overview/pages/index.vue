<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { useConsoleI18n } from '~/platform/i18n'
import { DkExtensionSlot } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkIcon,
  DkNavItem,
  DkRefreshVeil,
  DkSkeleton,
  DkSkeletonChart,
  DkTonalRow,
} from '~/ui'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BiRefreshNotice from '../components/BiRefreshNotice.vue'
import { canShowCachedReport, readAccessDenied } from '../composables/biReportState.ts'
import BiTrend from '../components/BiTrend.vue'
import { biRead } from '../access.ts'
import { useBiPresentation } from '../composables/useBiPresentation.ts'
import {
  useBiOverviewQuery,
  usePendingActionInboxQuery,
  useServiceProbesQuery,
  useSubsystemStatusQuery,
} from '../composables/useOverviewQueries.ts'

const { t, te, formatNumber } = useConsoleI18n()
const router = useRouter()
const { can } = usePermission()

const probes = useServiceProbesQuery()
const subsystemStatus = useSubsystemStatusQuery()
const pendingInbox = usePendingActionInboxQuery()
const biOverview = useBiOverviewQuery()

const present = useBiPresentation()
const showBi = computed(() => can(biRead) && !readAccessDenied(biOverview.error.value))
const showCached = computed(() => biOverview.isError.value && biOverview.data.value != null && canShowCachedReport(biOverview.error.value))
const report = computed(() => present.overview(!biOverview.isError.value || showCached.value ? biOverview.data.value : undefined))
const totalPendingCount = computed(() =>
  (pendingInbox.data.value ?? []).reduce((sum, item) => sum + item.count, 0),
)

function componentTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'operational') return 'success'
  if (status === 'degraded') return 'warning'
  if (status === 'outage') return 'danger'
  return 'neutral'
}

function refreshAll() {
  void probes.refetch()
  void subsystemStatus.refetch()
  void pendingInbox.refetch()
  if (can(biRead)) void biOverview.refetch()
}
</script>

<template>
  <DkWorkPage class="dk-overview-page" :title="t('overview.dashboard.title')" :description="t('overview.dashboard.subtitle')">
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="refresh"
        :loading="probes.isFetching.value || biOverview.isFetching.value || pendingInbox.isFetching.value"
        @click="refreshAll"
      >
        {{ t('overview.common.refresh') }}
      </DkButton>
      <DkButton
        v-if="showBi"
        variant="filled"
        size="sm"
        icon="trending-up"
        @click="router.push('/overview/analytics')"
      >
        {{ t('overview.nav.analytics') }}
      </DkButton>
    </template>

    <DkExtensionSlot point-id="overview.kpi.cards@1" layout="grid" />

    <BiRefreshNotice v-if="showBi && showCached" :fetched-at="biOverview.dataUpdatedAt.value" :busy="biOverview.isFetching.value" @retry="biOverview.refetch()" />
    <DkSkeletonChart v-if="showBi && biOverview.isPending.value && !biOverview.data.value" />
    <DkRefreshVeil v-else-if="showBi && report.trend && report.rows.length && report.range" :active="biOverview.isFetching.value">
      <DkElevatedCard padding="lg" class="dk-overview-trend-card">
        <BiTrend :trend="report.trend" :range="report.range" />
      </DkElevatedCard>
    </DkRefreshVeil>

    <div class="dk-overview-panels">
      <!-- Left: Subsystem Health Matrix & Live Service Probes -->
      <DkElevatedCard padding="lg" :level="1" class="dk-overview-probes-card">
        <div class="dk-card-heading">
          <DkIcon name="activity" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.probes.title') }}</h2>
          <DkBadge
            v-if="subsystemStatus.data.value"
            :tone="componentTone(subsystemStatus.data.value.overallStatus)"
            size="sm"
          >
            {{ te(null, subsystemStatus.data.value.overallStatus) }}
          </DkBadge>
        </div>

        <DkRefreshVeil :active="probes.isFetching.value && Boolean(probes.data.value)">
          <div class="dk-probe-rows" :aria-busy="probes.isFetching.value">
            <DkTonalRow
              :label="t('overview.probes.liveness')"
              :description="probes.data.value ? `${probes.data.value.healthzMs} ms` : undefined"
            >
              <DkSkeleton v-if="!probes.data.value" variant="pill" width="5rem" height="1.4rem" />
              <DkBadge
                v-else
                :tone="probes.data.value?.healthzOk ? 'success' : 'danger'"
                :icon="probes.data.value?.healthzOk ? 'check-circle' : 'alert-triangle'"
              >
                {{ probes.data.value?.healthzOk ? t('overview.probes.healthy') : t('overview.probes.degraded') }}
              </DkBadge>
            </DkTonalRow>

            <DkTonalRow
              :label="t('overview.probes.readiness')"
              :description="probes.data.value ? `${probes.data.value.readyzMs} ms` : undefined"
            >
              <DkSkeleton v-if="!probes.data.value" variant="pill" width="5rem" height="1.4rem" />
              <DkBadge
                v-else
                :tone="probes.data.value?.readyzOk ? 'success' : 'warning'"
                :icon="probes.data.value?.readyzOk ? 'check-circle' : 'alert-triangle'"
              >
                {{ probes.data.value?.readyzOk ? t('overview.probes.healthy') : t('overview.probes.unavailable') }}
              </DkBadge>
            </DkTonalRow>

            <DkTonalRow :label="t('overview.probes.bff')" description="/_console/healthz">
              <DkSkeleton v-if="!probes.data.value" variant="pill" width="5rem" height="1.4rem" />
              <DkBadge
                v-else
                :tone="probes.data.value?.bffOk ? 'success' : 'warning'"
                :icon="probes.data.value?.bffOk ? 'shield-check' : 'alert-triangle'"
              >
                {{ probes.data.value?.bffOk ? t('overview.probes.healthy') : t('overview.probes.degraded') }}
              </DkBadge>
            </DkTonalRow>

            <DkTonalRow
              v-for="comp in subsystemStatus.data.value?.components ?? []"
              :key="comp.component"
              :label="te(null, comp.component)"
              :description="`24h ${comp.uptime24hPercent.toFixed(2)}% · ${comp.latestLatencyMs} ms`"
            >
              <DkBadge :tone="componentTone(comp.status)" size="sm">
                {{ te(null, comp.status) }}
              </DkBadge>
            </DkTonalRow>

            <DkExtensionSlot point-id="overview.health.probes@1" layout="stack" />
          </div>
        </DkRefreshVeil>
      </DkElevatedCard>

      <!-- Right: Cross-Domain Pending Action Inbox -->
      <DkElevatedCard padding="lg" :level="1">
        <div class="dk-card-heading">
          <DkIcon name="shield-check" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.inbox.title') }}</h2>
          <DkBadge :tone="totalPendingCount > 0 ? 'warning' : 'success'" size="sm">
            {{ totalPendingCount > 0 ? t('overview.inbox.pendingTotal', { count: formatNumber(totalPendingCount) }) : t('overview.inbox.allClear') }}
          </DkBadge>
        </div>

        <DkRefreshVeil :active="pendingInbox.isFetching.value && Boolean(pendingInbox.data.value)">
          <nav class="dk-inbox-list" :aria-label="t('overview.inbox.title')">
            <DkNavItem
              v-for="item in pendingInbox.data.value ?? []"
              :key="item.id"
              tone="list"
              :href="router.resolve(item.to).href"
              :label="t(item.labelKey)"
              :icon="item.icon"
              :badge="item.count > 0 ? item.count : undefined"
              trailing-icon="chevron-right"
              @navigate="() => router.push(item.to)"
            />
          </nav>
        </DkRefreshVeil>
        <DkExtensionSlot point-id="overview.quick-actions@1" layout="row" />
      </DkElevatedCard>
    </div>
  </DkWorkPage>
</template>

<style scoped>
.dk-overview-panels {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}

.dk-card-heading {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-bottom: 16px;
}

.dk-card-heading__icon {
  color: var(--md-sys-color-on-surface-variant);
}

.dk-card-heading__title {
  margin: 0;
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-semibold);
}

.dk-overview-trend-card,
.dk-overview-probes-card {
  overflow: hidden;
}

.dk-probe-rows,
.dk-inbox-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

@media (max-width: 980px) {
  .dk-overview-panels {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
