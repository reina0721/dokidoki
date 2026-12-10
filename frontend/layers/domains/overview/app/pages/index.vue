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
        variant="filled"
        size="sm"
        icon="trending-up"
        @click="router.push('/overview/analytics')"
      >
        {{ t('overview.nav.analytics') }}
      </DkButton>
    </template>

    <DkExtensionSlot point-id="overview.kpi.cards@1" layout="grid" />

    <div class="dk-overview-panels">
      <DkElevatedCard padding="lg" :level="1">
        <div class="dk-card-heading">
          <DkIcon name="activity" :size="18" class="dk-card-heading__icon" />
          <h2 class="dk-card-heading__title">{{ t('overview.probes.title') }}</h2>
        </div>

        <div class="dk-probe-rows" :aria-busy="probes.isFetching.value">
          <DkTonalRow
            :label="t('overview.probes.liveness')"
            :description="probes.data.value ? `${probes.data.value.healthzMs} ms` : undefined"
          >
            <span v-if="!probes.data.value" class="dk-probe-pending" aria-hidden="true" />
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
            <span v-if="!probes.data.value" class="dk-probe-pending" aria-hidden="true" />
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
            <span v-if="!probes.data.value" class="dk-probe-pending" aria-hidden="true" />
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
  font-size: 15.5px;
  font-weight: 600;
}

.dk-probe-rows {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-probe-pending {
  block-size: 1.4rem;
  inline-size: 5rem;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-high);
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
  font-weight: 550;
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
  background: var(--dk-surface-inset);
  border-radius: var(--dk-radius-md);
}
.dk-quick-link .dk-icon:first-child { color: var(--md-sys-color-primary); }
.dk-quick-link .dk-icon:last-child { color: var(--md-sys-color-on-surface-variant); }
@media (hover: hover) {
  .dk-quick-link:hover { background: var(--md-sys-color-secondary-container); }
}

@media (max-width: 980px) {
  .dk-overview-panels {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
