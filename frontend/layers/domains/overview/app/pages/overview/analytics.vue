<script setup lang="ts">
import { reportApiErrorToast, useApiClient } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkStatCard,
  DkTabs,
  useToast,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useBiOverviewQuery } from '../../composables/useOverviewQueries.ts'

const { t, formatNumber } = useConsoleI18n()
const client = useApiClient()
const toast = useToast()

const today = new Date().toISOString().slice(0, 10)
const fourteenDaysAgo = new Date(Date.now() - 13 * 86_400_000).toISOString().slice(0, 10)

const fromDate = ref(fourteenDaysAgo)
const toDate = ref(today)
const activeTab = ref('overview')

const overviewQ = useBiOverviewQuery(fromDate, toDate)

const retentionQ = useQuery<Record<string, unknown>>({
  queryKey: ['overview', 'bi-retention', fromDate, toDate],
  enabled: () => activeTab.value === 'retention',
  queryFn: ({ signal }) =>
    client.requestData('/api/v1/admin/bi/retention', {
      query: { from: fromDate.value, to: toDate.value },
      signal,
    }),
})

const contentFlowQ = useQuery<Record<string, unknown>>({
  queryKey: ['overview', 'bi-content-flow', fromDate, toDate],
  enabled: () => activeTab.value === 'content-flow',
  queryFn: ({ signal }) =>
    client.requestData('/api/v1/admin/bi/content-flow', {
      query: { from: fromDate.value, to: toDate.value },
      signal,
    }),
})

const moderationSlaQ = useQuery<Record<string, unknown>>({
  queryKey: ['overview', 'bi-moderation-sla', fromDate, toDate],
  enabled: () => activeTab.value === 'moderation-sla',
  queryFn: ({ signal }) =>
    client.requestData('/api/v1/admin/bi/moderation-sla', {
      query: { from: fromDate.value, to: toDate.value },
      signal,
    }),
})

const revenueQ = useQuery<Record<string, unknown>>({
  queryKey: ['overview', 'bi-revenue', fromDate, toDate],
  enabled: () => activeTab.value === 'revenue',
  queryFn: ({ signal }) =>
    client.requestData('/api/v1/admin/bi/revenue', {
      query: { from: fromDate.value, to: toDate.value },
      signal,
    }),
})

const tabs = computed(() => [
  { id: 'overview', label: t('overview.bi.tabOverview'), icon: 'dashboard' },
  { id: 'retention', label: t('overview.bi.tabRetention'), icon: 'users' },
  { id: 'content-flow', label: t('overview.bi.tabContentFlow'), icon: 'film' },
  { id: 'moderation-sla', label: t('overview.bi.tabModerationSla'), icon: 'shield' },
  { id: 'revenue', label: t('overview.bi.tabRevenue'), icon: 'coins' },
])

// Rollup recompute modal
const rollupOpen = ref(false)
const rollupReason = ref('')
const rollupSubmitting = ref(false)

async function triggerRollup() {
  rollupSubmitting.value = true
  try {
    await client.request('/api/v1/admin/bi/rollup', {
      method: 'POST',
      body: {
        from: fromDate.value,
        to: toDate.value,
        reason: rollupReason.value.trim() || 'manual console rollup',
      },
    })
    toast.success(t('overview.bi.rollupSuccess'))
    rollupOpen.value = false
    rollupReason.value = ''
    void refreshActive()
  } catch (err) {
    reportApiErrorToast(err, t('overview.bi.rollupFailed'))
  } finally {
    rollupSubmitting.value = false
  }
}

// Ingest BI events modal
const ingestOpen = ref(false)
const eventsJson = ref('[\n  { "eventType": "console_ops_ping", "occurredAt": "' + new Date().toISOString() + '" }\n]')
const ingestSubmitting = ref(false)

async function submitIngestEvents() {
  ingestSubmitting.value = true
  try {
    const parsed = JSON.parse(eventsJson.value) as unknown[]
    await client.request('/api/v1/admin/bi/events', {
      method: 'POST',
      body: { events: parsed },
    })
    toast.success(t('overview.bi.ingestSuccess'))
    ingestOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('overview.bi.ingestFailed'))
  } finally {
    ingestSubmitting.value = false
  }
}

function refreshActive() {
  void overviewQ.refetch()
  if (activeTab.value === 'retention') void retentionQ.refetch()
  if (activeTab.value === 'content-flow') void contentFlowQ.refetch()
  if (activeTab.value === 'moderation-sla') void moderationSlaQ.refetch()
  if (activeTab.value === 'revenue') void revenueQ.refetch()
}

const activePayload = computed(() => {
  switch (activeTab.value) {
    case 'retention':
      return retentionQ.data.value
    case 'content-flow':
      return contentFlowQ.data.value
    case 'moderation-sla':
      return moderationSlaQ.data.value
    case 'revenue':
      return revenueQ.data.value
    default:
      return overviewQ.data.value
  }
})
</script>

<template>
  <div class="dk-bi-page">
    <header class="dk-bi-header">
      <div>
        <h1 class="dk-bi-title">{{ t('overview.bi.title') }}</h1>
        <p class="dk-bi-sub">{{ t('overview.bi.subtitle') }}</p>
      </div>
      <div class="dk-bi-controls">
        <input v-model="fromDate" type="date" class="dk-date-input" />
        <input v-model="toDate" type="date" class="dk-date-input" />
        <DkButton variant="tonal" size="sm" icon="upload" @click="ingestOpen = true">
          {{ t('overview.bi.ingestEvents') }}
        </DkButton>
        <DkButton variant="tonal" size="sm" icon="zap" @click="rollupOpen = true">
          {{ t('overview.bi.triggerRollup') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="refresh" @click="refreshActive">
          {{ t('overview.common.refresh') }}
        </DkButton>
      </div>
    </header>

    <div class="dk-bi-kpis">
      <DkStatCard :label="t('overview.kpi.dau')" :value="formatNumber(overviewQ.data.value?.dau ?? 0)" icon="users" />
      <DkStatCard :label="t('overview.kpi.mau')" :value="formatNumber(overviewQ.data.value?.mau ?? 0)" icon="activity" />
      <DkStatCard :label="t('overview.kpi.newUsers')" :value="formatNumber(overviewQ.data.value?.newUsers ?? 0)" icon="user-check" />
      <DkStatCard
        :label="t('overview.kpi.stickiness')"
        :value="`${(((overviewQ.data.value?.stickiness ?? overviewQ.data.value?.dauMauRatio ?? 0) * 100)).toFixed(1)}%`"
        icon="trending-up"
      />
    </div>

    <DkTabs v-model="activeTab" :items="tabs" />

    <DkElevatedCard padding="lg">
      <pre class="dk-json-preview">{{ JSON.stringify(activePayload ?? {}, null, 2) }}</pre>
    </DkElevatedCard>

    <DkDialog v-model:open="rollupOpen" :title="t('overview.bi.triggerRollup')" size="sm">
      <DkField v-model="rollupReason" :label="t('overview.bi.rollupReason')" />
      <template #footer>
        <DkButton variant="text" @click="rollupOpen = false">{{ t('overview.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="rollupSubmitting" @click="triggerRollup">
          {{ t('overview.bi.runRollup') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkDialog v-model:open="ingestOpen" :title="t('overview.bi.ingestEvents')" size="md">
      <DkField v-model="eventsJson" type="textarea" :rows="6" :label="t('overview.bi.eventsJsonLabel')" />
      <template #footer>
        <DkButton variant="text" @click="ingestOpen = false">{{ t('overview.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="ingestSubmitting" @click="submitIngestEvents">
          {{ t('overview.bi.submitEvents') }}
        </DkButton>
      </template>
    </DkDialog>
  </div>
</template>

<style scoped>
.dk-bi-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-bi-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-bi-title {
  margin: 0;
  font-size: 21px;
  font-weight: 700;
}

.dk-bi-sub {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-bi-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-date-input {
  height: 32px;
  padding: 0 10px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 12.5px;
}

.dk-bi-kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.dk-json-preview {
  margin: 0;
  padding: 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-size: 12px;
  overflow-x: auto;
  max-height: 460px;
}

@media (max-width: 1080px) {
  .dk-bi-kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
