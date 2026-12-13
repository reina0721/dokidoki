<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkExtensionSlot, useConsoleKernel } from '@dokidoki/platform-shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkIcon,
  DkRefreshVeil,
  DkSkeleton,
  DkSkeletonChart,
  DkTonalRow,
  vRipple,
} from '@dokidoki/ui'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BiRefreshNotice from '../components/BiRefreshNotice.vue'
import { canShowCachedReport, readAccessDenied } from '../composables/biReportState.ts'
import BiTrend from '../components/BiTrend.vue'
import { biRead } from '../../access.ts'
import { useBiPresentation } from '../composables/useBiPresentation.ts'
import { useBiOverviewQuery, useServiceProbesQuery } from '../composables/useOverviewQueries.ts'

const { t } = useConsoleI18n()
const router = useRouter()
const { navItems } = useConsoleKernel()
const { can } = usePermission()

const probes = useServiceProbesQuery()
const biOverview = useBiOverviewQuery()

const present = useBiPresentation()
const showBi = computed(() => can(biRead) && !readAccessDenied(biOverview.error.value))
const showCached = computed(() => biOverview.isError.value && biOverview.data.value != null && canShowCachedReport(biOverview.error.value))
const report = computed(() => present.overview(!biOverview.isError.value || showCached.value ? biOverview.data.value : undefined))
const quickLinks = computed(() =>
  navItems
    .filter(item => item.to !== '/' && can(item.permissions))
    .slice(0, 8),
)

function refreshAll() {
  void probes.refetch()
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
        :loading="probes.isFetching.value || biOverview.isFetching.value"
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
      <DkElevatedCard padding="lg" :level="1" class="dk-overview-probes-card">
        <div class="dk-card-heading">
          <DkIcon name="activity" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.probes.title') }}</h2>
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

          <DkTonalRow
            :label="t('overview.probes.bff')"
            description="/_console/healthz"
          >
            <DkSkeleton v-if="!probes.data.value" variant="pill" width="5rem" height="1.4rem" />
            <DkBadge
              v-else
              :tone="probes.data.value?.bffOk ? 'success' : 'warning'"
              :icon="probes.data.value?.bffOk ? 'shield-check' : 'alert-triangle'"
            >
              {{ probes.data.value?.bffOk ? t('overview.probes.healthy') : t('overview.probes.degraded') }}
            </DkBadge>
          </DkTonalRow>

          <DkExtensionSlot point-id="overview.health.probes@1" layout="stack" />
          </div>
        </DkRefreshVeil>
      </DkElevatedCard>

      <DkElevatedCard padding="lg" :level="1">
        <div class="dk-card-heading">
          <DkIcon name="shield-check" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.quickActions.title') }}</h2>
        </div>

        <nav class="dk-quick-links" :aria-label="t('overview.quickActions.title')">
          <NuxtLink
            v-for="item in quickLinks"
            :key="item.id"
            v-ripple
            :to="item.to"
            class="dk-quick-link dk-action-surface"
          >
            <DkIcon :name="item.icon" :size="17" />
            <span>{{ t(item.labelKey) }}</span>
            <DkIcon :name="item.permissions?.requiresHighSec ? 'lock' : 'chevron-right'" :size="14" />
          </NuxtLink>
        </nav>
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

.dk-probe-rows {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.dk-quick-links {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  gap: 6px;
}
.dk-quick-link {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  min-height: 42px;
  gap: 8px;
  padding: 8px 10px;
  text-decoration: none;
  font-weight: var(--dk-weight-medium);
  font-size: var(--dk-text-body);
  color: var(--md-sys-color-on-surface);
  background: var(--dk-surface-subtle);
  border-radius: var(--dk-radius-md);
}
.dk-quick-link .dk-icon:first-child { color: var(--md-sys-color-primary); }
.dk-quick-link .dk-icon:last-child { color: var(--md-sys-color-on-surface-variant); }
@media (hover: hover) {
  .dk-quick-link:hover {
    background: var(--md-sys-color-primary-container);
    color: var(--md-sys-color-on-primary-container);
  }
  .dk-quick-link:hover .dk-icon:last-child {
    color: var(--md-sys-color-primary);
  }
}

@media (max-width: 980px) {
  .dk-overview-panels {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
