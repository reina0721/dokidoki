<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkExtensionSlot, useConsoleKernel } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkIcon,
  DkTonalRow,
  vRipple,
} from '@dokidoki/ui'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useBiOverviewQuery, useServiceProbesQuery } from '../composables/useOverviewQueries.ts'

const { t } = useConsoleI18n()
const router = useRouter()
const { navItems } = useConsoleKernel()
const { can } = usePermission()

const probes = useServiceProbesQuery()
const biOverview = useBiOverviewQuery()

const quickLinks = computed(() =>
  navItems
    .filter(item => item.to !== '/' && can(item.permissions))
    .slice(0, 8),
)

function refreshAll() {
  void probes.refetch()
  void biOverview.refetch()
}
</script>

<template>
  <div class="dk-overview-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('overview.dashboard.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('overview.dashboard.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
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
          variant="filled"
          size="sm"
          icon="trending-up"
          @click="router.push('/overview/analytics')"
        >
          {{ t('overview.nav.analytics') }}
        </DkButton>
      </div>
    </header>

    <!-- 4-column floating elevated KPI cards (extensible via overview.kpi.cards@1) -->
    <DkExtensionSlot point-id="overview.kpi.cards@1" layout="grid" />

    <!-- Side-by-side borderless floating elevated cards matching MD3 Kanri layout -->
    <div class="dk-overview-panels">
      <DkElevatedCard padding="lg" :level="1">
        <div class="dk-card-heading">
          <DkIcon name="activity" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.probes.title') }}</h2>
        </div>

        <div class="dk-probe-rows">
          <DkTonalRow
            :label="t('overview.probes.liveness')"
            :description="probes.data.value ? `${probes.data.value.healthzMs} ms` : undefined"
          >
            <DkBadge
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
            <DkBadge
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
            <DkBadge
              :tone="probes.data.value?.bffOk ? 'success' : 'warning'"
              :icon="probes.data.value?.bffOk ? 'shield-check' : 'alert-triangle'"
            >
              {{ probes.data.value?.bffOk ? t('overview.probes.healthy') : t('overview.probes.degraded') }}
            </DkBadge>
          </DkTonalRow>

          <DkExtensionSlot point-id="overview.health.probes@1" layout="stack" />
        </div>
      </DkElevatedCard>

      <DkElevatedCard padding="lg" :level="1">
        <div class="dk-card-heading">
          <DkIcon name="shield-check" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.quickActions.title') }}</h2>
        </div>

        <div class="dk-quick-pills">
          <button
            v-for="item in quickLinks"
            :key="item.id"
            v-ripple
            type="button"
            class="dk-quick-pill"
            @click="router.push(item.to)"
          >
            <DkIcon :name="item.icon" :size="15" />
            <span>{{ t(item.labelKey) }}</span>
            <DkIcon v-if="item.permissions?.requiresHighSec" name="lock" :size="12" class="dk-quick-pill__lock" />
          </button>
          <DkExtensionSlot point-id="overview.quick-actions@1" layout="row" />
        </div>
      </DkElevatedCard>
    </div>
  </div>
</template>

<style scoped>
.dk-overview-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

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
  font-size: 15.5px;
  font-weight: 600;
}

.dk-probe-rows {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-quick-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.dk-quick-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 36px;
  padding: 0 14px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color 160ms var(--dk-ease-out-smooth),
    transform 160ms var(--dk-ease-out-smooth);
}

.dk-quick-pill:hover {
  background: var(--md-sys-color-surface-container);
  transform: translateY(-1px);
}

.dk-quick-pill__lock {
  color: var(--dk-color-warning);
}

@media (max-width: 980px) {
  .dk-overview-panels {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
