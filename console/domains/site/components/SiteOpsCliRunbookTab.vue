<script setup lang="ts">
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkCodeBlock,
  DkConfirmDangerDialog,
  DkDataTable,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkSection,
  DkSegmentedControl,
  DkSelect,
  DkStack,
  DkStatCard,
  DkText,
  DkTonalRow,
  useToast,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { HighSecCancelledError, useSiteApi } from '../composables/useSiteApi.ts'
import type {
  SiteSystemHotCacheNamespaceStats,
  SiteSystemJob,
  SiteSystemJobSchedule,
  SiteSystemMaintenanceReport,
  SiteSystemOutboxRecord,
  VerificationDeliveryReceipt,
} from '../types/site.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

type SrePanelId = 'jobs' | 'outbox' | 'mail' | 'maintenance' | 'hotcache' | 'runbook'
const activePanel = ref<SrePanelId>('jobs')

const panelOptions = computed<DkSegmentOption[]>(() => [
  { value: 'jobs', label: t('site.ops.sre.panelJobs') },
  { value: 'outbox', label: t('site.ops.sre.panelOutbox') },
  { value: 'mail', label: t('site.ops.sre.panelMail') },
  { value: 'maintenance', label: t('site.ops.sre.panelMaintenance') },
  { value: 'hotcache', label: t('site.ops.sre.panelHotcache') },
  { value: 'runbook', label: t('site.ops.sre.panelRunbook') },
])

// 1. Async Jobs & Schedules
const jobQueueFilter = ref('')
const jobStateFilter = ref('')
const jobKindFilter = ref('')

const jobsQ = useQuery({
  queryKey: ['site', 'sre', 'jobs', jobQueueFilter, jobStateFilter, jobKindFilter],
  enabled: () => activePanel.value === 'jobs',
  queryFn: ({ signal }) =>
    api.listSystemJobs(
      {
        queue: jobQueueFilter.value.trim() || undefined,
        state: jobStateFilter.value || undefined,
        kind: jobKindFilter.value.trim() || undefined,
        page: 1,
        pageSize: 50,
      },
      signal,
    ),
})

const schedulesQ = useQuery({
  queryKey: ['site', 'sre', 'schedules'],
  enabled: () => activePanel.value === 'jobs',
  queryFn: ({ signal }) => api.listSystemJobSchedules(signal),
})

const jobStateOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('site.common.all') },
  { value: 'pending', label: te(null, 'pending') },
  { value: 'running', label: te(null, 'running') },
  { value: 'succeeded', label: te(null, 'succeeded') },
  { value: 'failed', label: te(null, 'failed') },
  { value: 'manual', label: te(null, 'manual') },
  { value: 'canceled', label: te(null, 'canceled') },
])

const jobColumns = computed<DkTableColumn<SiteSystemJob>[]>(() => [
  { key: 'kind', label: t('site.ops.sre.colKind'), minWidth: '190px' },
  { key: 'queue', label: t('site.ops.sre.colQueue'), width: '105px' },
  { key: 'state', label: t('site.ops.sre.colState'), width: '115px' },
  { key: 'attempts', label: t('site.ops.sre.colAttempts'), width: '95px', align: 'right' },
  { key: 'lastError', label: t('site.ops.sre.colError'), minWidth: '170px' },
  { key: 'updatedAt', label: t('site.ops.placements.colUpdatedAt'), width: '155px' },
  { key: 'actions', label: t('site.common.actions'), width: '150px', align: 'right' },
])

const scheduleColumns = computed<DkTableColumn<SiteSystemJobSchedule>[]>(() => [
  { key: 'id', label: t('site.ops.sre.colSchedule'), minWidth: '200px' },
  { key: 'queue', label: t('site.ops.sre.colQueue'), width: '105px' },
  { key: 'cronExpr', label: t('site.ops.sre.colInterval'), width: '140px' },
  { key: 'lastRunAt', label: t('site.ops.sre.colLastRun'), width: '155px' },
  { key: 'nextRunAt', label: t('site.ops.sre.colNextRun'), width: '155px' },
  { key: 'actions', label: t('site.common.actions'), width: '130px', align: 'right' },
])

const actingJobId = ref<string | null>(null)
const triggeringScheduleId = ref<string | null>(null)

async function retryJob(job: SiteSystemJob) {
  actingJobId.value = job.id
  try {
    await api.retrySystemJob(job.id)
    toast.success(t('site.ops.sre.jobRetried', { id: job.id }))
    await jobsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    actingJobId.value = null
  }
}

async function cancelJob(job: SiteSystemJob) {
  actingJobId.value = job.id
  try {
    await api.cancelSystemJob(job.id)
    toast.success(t('site.ops.sre.jobCanceled', { id: job.id }))
    await jobsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    actingJobId.value = null
  }
}

async function triggerSchedule(sched: SiteSystemJobSchedule) {
  triggeringScheduleId.value = sched.id
  try {
    const res = await api.triggerSystemJobSchedule(sched.id)
    toast.success(t('site.ops.sre.scheduleTriggered', { id: sched.id, jobId: res.jobId }))
    await Promise.all([schedulesQ.refetch(), jobsQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    triggeringScheduleId.value = null
  }
}

function jobStateTone(state: SiteSystemJob['state']): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (state === 'succeeded') return 'success'
  if (state === 'failed' || state === 'manual') return 'danger'
  if (state === 'running') return 'info'
  if (state === 'pending') return 'warning'
  return 'neutral'
}

// 2. Transactional Outbox
const outboxStatusFilter = ref('')
const outboxTopicFilter = ref('')
const replayingOutbox = ref(false)
const replayDialogOpen = ref(false)

const outboxQ = useQuery({
  queryKey: ['site', 'sre', 'outbox', outboxStatusFilter, outboxTopicFilter],
  enabled: () => activePanel.value === 'outbox',
  queryFn: ({ signal }) =>
    api.listSystemOutbox(
      {
        status: outboxStatusFilter.value || undefined,
        topic: outboxTopicFilter.value.trim() || undefined,
        limit: 50,
      },
      signal,
    ),
})

const outboxStatusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('site.common.all') },
  { value: 'pending', label: te(null, 'pending') },
  { value: 'processing', label: te(null, 'processing') },
  { value: 'delivered', label: te(null, 'delivered') },
  { value: 'unrouted', label: te(null, 'unrouted') },
  { value: 'dead_letter', label: te(null, 'dead_letter') },
])

const outboxColumns = computed<DkTableColumn<SiteSystemOutboxRecord>[]>(() => [
  { key: 'topic', label: t('site.ops.sre.colTopic'), minWidth: '180px' },
  { key: 'producer', label: t('site.ops.sre.colProducer'), width: '150px' },
  { key: 'status', label: t('site.ops.sre.colState'), width: '125px' },
  { key: 'attempts', label: t('site.ops.sre.colAttempts'), width: '85px', align: 'right' },
  { key: 'lastError', label: t('site.ops.sre.colError'), minWidth: '170px' },
  { key: 'createdAt', label: t('site.ops.placements.colUpdatedAt'), width: '155px' },
])

async function confirmReplayOutbox() {
  replayingOutbox.value = true
  try {
    const res = await api.replaySystemOutbox({
      topic: outboxTopicFilter.value.trim() || undefined,
      limit: 100,
    })
    toast.success(t('site.ops.sre.outboxReplayed', { count: res.replayed }))
    replayDialogOpen.value = false
    await outboxQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    replayingOutbox.value = false
  }
}

// 3. Verification Mail Delivery Receipts
const mailQ = useQuery({
  queryKey: ['site', 'sre', 'mail-deliveries'],
  enabled: () => activePanel.value === 'mail',
  queryFn: ({ signal }) => api.listMailDeliveries(undefined, signal),
})

const ackingMailId = ref<string | null>(null)
const mailColumns = computed<DkTableColumn<VerificationDeliveryReceipt>[]>(() => [
  { key: 'id', label: 'ID', width: '190px' },
  { key: 'kind', label: t('site.ops.sre.colKind'), width: '140px' },
  { key: 'outcome', label: t('site.ops.sre.colState'), width: '130px' },
  { key: 'restoration', label: t('site.ops.sre.colRestoration'), minWidth: '150px' },
  { key: 'reservedAt', label: t('site.ops.placements.colUpdatedAt'), width: '155px' },
  { key: 'actions', label: t('site.common.actions'), width: '120px', align: 'right' },
])

async function ackReceipt(row: VerificationDeliveryReceipt) {
  ackingMailId.value = row.id
  try {
    await api.ackMailDelivery(row.id, {
      before: mailQ.data.value?.before,
      revision: row.revision,
    })
    toast.success(t('site.ops.sre.mailAcked', { id: row.id }))
    await mailQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    ackingMailId.value = null
  }
}

// 4. Online Consistency Maintenance Runner
const maintCatalogQ = useQuery({
  queryKey: ['site', 'sre', 'maintenance-catalog'],
  enabled: () => activePanel.value === 'maintenance',
  queryFn: ({ signal }) => api.getSystemMaintenanceCatalog(signal),
})

const maintMode = ref<'inspect' | 'retention' | 'plan' | 'verify' | 'apply'>('inspect')
const maintTargetId = ref('')
const runningMaint = ref(false)
const maintApplyDialogOpen = ref(false)
const maintReport = ref<SiteSystemMaintenanceReport | null>(null)

const maintModeOptions = computed<DkSelectOption[]>(() => [
  { value: 'inspect', label: t('site.ops.sre.maint_inspect') },
  { value: 'retention', label: t('site.ops.sre.maint_retention') },
  { value: 'plan', label: t('site.ops.sre.maint_plan') },
  { value: 'verify', label: t('site.ops.sre.maint_verify') },
  { value: 'apply', label: t('site.ops.sre.maint_apply') },
])

const maintTargetOptions = computed<DkSelectOption[]>(() => {
  const cat = maintCatalogQ.data.value?.catalog
  const list =
    maintMode.value === 'inspect'
      ? (cat?.inspections ?? [])
      : maintMode.value === 'retention'
        ? (cat?.reports ?? [])
        : (cat?.repairs ?? [])
  return [
    { value: '', label: t('site.ops.sre.allTargets') },
    ...list.map(id => ({ value: id, label: id })),
  ]
})

async function executeMaintenance() {
  runningMaint.value = true
  try {
    const res = await api.runSystemMaintenance({
      mode: maintMode.value,
      targetId: maintTargetId.value || undefined,
    })
    maintReport.value = res
    maintApplyDialogOpen.value = false
    toast.success(t('site.ops.sre.maintSuccess', { mode: maintMode.value }))
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    runningMaint.value = false
  }
}

function triggerMaintenance() {
  if (maintMode.value === 'apply') {
    maintApplyDialogOpen.value = true
  } else {
    void executeMaintenance()
  }
}

// 5. L1 HotCache Telemetry & Flush
const hotcacheQ = useQuery({
  queryKey: ['site', 'sre', 'hotcache'],
  enabled: () => activePanel.value === 'hotcache',
  queryFn: ({ signal }) => api.getSystemHotCacheStats(signal),
})

const flushingNs = ref<string | null>(null)
const flushAllDialogOpen = ref(false)
const flushingAll = ref(false)

const hotcacheColumns = computed<DkTableColumn<SiteSystemHotCacheNamespaceStats>[]>(() => [
  { key: 'name', label: t('site.ops.sre.colNamespace'), minWidth: '180px' },
  { key: 'capacity', label: t('site.ops.sre.colCapacity'), width: '130px', align: 'right' },
  { key: 'hitRate', label: t('site.ops.sre.colHitRate'), width: '110px', align: 'right' },
  { key: 'counters', label: t('site.ops.sre.colCounters'), width: '190px', align: 'right' },
  { key: 'actions', label: t('site.common.actions'), width: '120px', align: 'right' },
])

function formatHitRate(ns: SiteSystemHotCacheNamespaceStats): string {
  const total = ns.hits + ns.misses
  if (total <= 0) return '—'
  return `${((ns.hits / total) * 100).toFixed(1)}%`
}

async function flushNamespace(name: string) {
  flushingNs.value = name
  try {
    await api.flushSystemHotCache({ namespace: name })
    toast.success(t('site.ops.sre.cacheFlushedNs', { namespace: name }))
    await hotcacheQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    flushingNs.value = null
  }
}

async function confirmFlushAllCache() {
  flushingAll.value = true
  try {
    await api.flushSystemHotCache({ flushAll: true })
    toast.success(t('site.ops.sre.cacheFlushedAll'))
    flushAllDialogOpen.value = false
    await hotcacheQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.ops.sre.actionFailed'))
  } finally {
    flushingAll.value = false
  }
}

// 6. Break-Glass CLI Runbook (preserved for offline recovery & site.test.ts)
const CLI_TOOLS = [
  {
    id: 'dokidoki-ops-account',
    titleKey: 'site.ops.cli.accountOpsTitle',
    descKey: 'site.ops.cli.accountOpsDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops account --action recover --uid 1 --grant-super-admin --note "emergency break-glass recovery"',
    workdir: 'backend/',
  },
  {
    id: 'dokidoki-ops-search-index',
    titleKey: 'site.ops.cli.videoIndexTitle',
    descKey: 'site.ops.cli.videoIndexDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops search-index --action status',
    workdir: 'backend/',
  },
  {
    id: 'dokidoki-ops-mail-delivery',
    titleKey: 'site.ops.cli.mailDeliveryTitle',
    descKey: 'site.ops.cli.mailDeliveryDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops mail-delivery --action list',
    workdir: 'backend/',
  },
] as const
</script>

<template>
  <DkStack gap="md">
    <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
      <DkSegmentedControl v-model="activePanel" :options="panelOptions" />
    </DkStack>

    <!-- Panel 1: Async Jobs & Recurring Schedules -->
    <template v-if="activePanel === 'jobs'">
      <DkGrid v-if="(jobsQ.data.value?.queues?.length ?? 0) > 0" cols="auto" min-item-width="190px" gap="sm">
        <DkStatCard
          v-for="q in jobsQ.data.value?.queues ?? []"
          :key="q.queue"
          :label="q.queue"
          :value="formatNumber(q.total)"
          :hint="t('site.ops.sre.queueSummaryHint', { pending: q.pending, running: q.running, failed: q.failed + q.manual })"
          :tone="q.failed + q.manual > 0 ? 'danger' : 'primary'"
          icon="layers"
        />
      </DkGrid>

      <DkDataTable
        :rows="jobsQ.data.value?.items ?? []"
        :columns="jobColumns"
        row-key="id"
        :loading="jobsQ.isFetching.value"
        :failed="jobsQ.isError.value"
        :empty-title="t('site.ops.sre.emptyJobs')"
        @retry="jobsQ.refetch()"
      >
        <template #toolbar>
          <DkFilterBar
            :show-search="false"
            :show-reset="Boolean(jobQueueFilter || jobStateFilter || jobKindFilter)"
            :loading="jobsQ.isFetching.value"
            :reset-label="t('site.common.reset')"
            :refresh-label="t('site.common.refresh')"
            @reset="() => { jobQueueFilter = ''; jobStateFilter = ''; jobKindFilter = '' }"
            @refresh="jobsQ.refetch()"
          >
            <DkField v-model="jobQueueFilter" :label="t('site.ops.sre.colQueue')" placeholder="default" />
            <DkSelect v-model="jobStateFilter" :label="t('site.ops.sre.colState')" :options="jobStateOptions" />
            <DkField v-model="jobKindFilter" :label="t('site.ops.sre.colKind')" placeholder="operations." />
          </DkFilterBar>
        </template>
        <template #cell-kind="{ row }">
          <DkStack gap="xs">
            <DkText as="code" variant="mono">{{ row.kind }}</DkText>
            <DkText variant="caption" tone="muted">{{ row.id }}</DkText>
          </DkStack>
        </template>
        <template #cell-queue="{ row }">
          <DkBadge tone="neutral" size="sm">{{ te(null, row.queue) }}</DkBadge>
        </template>
        <template #cell-state="{ row }">
          <DkBadge :tone="jobStateTone(row.state)" size="sm">{{ te(null, row.state) }}</DkBadge>
        </template>
        <template #cell-attempts="{ row }">
          <DkText tabular>{{ row.attempts }} / {{ row.maxAttempts }}</DkText>
        </template>
        <template #cell-lastError="{ row }">
          <DkText variant="caption" tone="muted" truncate>{{ row.lastError || '—' }}</DkText>
        </template>
        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack direction="row" align="center" justify="end" gap="xs">
            <DkButton
              v-if="row.state === 'failed' || row.state === 'manual' || row.state === 'canceled'"
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="actingJobId === row.id"
              @click="retryJob(row)"
            >
              {{ t('site.ops.sre.retryJob') }}
            </DkButton>
            <DkButton
              v-if="row.state === 'pending' || row.state === 'failed'"
              variant="danger"
              size="sm"
              icon="x"
              :loading="actingJobId === row.id"
              @click="cancelJob(row)"
            >
              {{ t('site.ops.sre.cancelJob') }}
            </DkButton>
          </DkStack>
        </template>
      </DkDataTable>

      <DkSection padding="lg" :title="t('site.ops.sre.schedulesTitle')">
        <template #actions>
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="schedulesQ.isFetching.value" @click="schedulesQ.refetch()">
            {{ t('site.common.refresh') }}
          </DkButton>
        </template>
        <DkDataTable
          :rows="schedulesQ.data.value ?? []"
          :columns="scheduleColumns"
          row-key="id"
          :loading="schedulesQ.isFetching.value"
          :failed="schedulesQ.isError.value"
          :empty-title="t('site.ops.sre.emptySchedules')"
          @retry="schedulesQ.refetch()"
        >
          <template #cell-id="{ row }">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ row.id }}</DkText>
              <DkText variant="caption" tone="muted">{{ row.kind }}</DkText>
            </DkStack>
          </template>
          <template #cell-queue="{ row }">
            <DkBadge tone="neutral" size="sm">{{ te(null, row.queue) }}</DkBadge>
          </template>
          <template #cell-cronExpr="{ row }">
            <DkText as="code" variant="mono">{{ row.cronExpr || `${Math.round(row.intervalMs / 1000)}s` }}</DkText>
          </template>
          <template #cell-lastRunAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ row.lastRunAt ? formatDateTime(row.lastRunAt) : '—' }}</DkText>
          </template>
          <template #cell-nextRunAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.nextRunAt) }}</DkText>
          </template>
          <template #cell-actions="{ row }">
            <DkButton
              variant="tonal"
              size="sm"
              icon="play"
              :loading="triggeringScheduleId === row.id"
              @click="triggerSchedule(row)"
            >
              {{ t('site.ops.sre.triggerNow') }}
            </DkButton>
          </template>
        </DkDataTable>
      </DkSection>
    </template>

    <!-- Panel 2: Transactional Outbox -->
    <template v-else-if="activePanel === 'outbox'">
      <DkGrid v-if="outboxQ.data.value" cols="auto" min-item-width="170px" gap="sm">
        <DkStatCard :label="t('site.ops.sre.outboxPending')" :value="formatNumber(outboxQ.data.value.stats.pendingCount)" icon="clock" />
        <DkStatCard :label="t('site.ops.sre.outboxDelivered')" :value="formatNumber(outboxQ.data.value.stats.deliveredCount)" icon="check-circle" tone="success" />
        <DkStatCard :label="t('site.ops.sre.outboxUnrouted')" :value="formatNumber(outboxQ.data.value.stats.unroutedCount)" icon="alert-triangle" />
        <DkStatCard
          :label="t('site.ops.sre.outboxDeadLetter')"
          :value="formatNumber(outboxQ.data.value.stats.deadLetterCount)"
          icon="shield-alert"
          :tone="outboxQ.data.value.stats.deadLetterCount > 0 ? 'danger' : 'default'"
        />
      </DkGrid>

      <DkDataTable
        :rows="outboxQ.data.value?.items ?? []"
        :columns="outboxColumns"
        row-key="id"
        :loading="outboxQ.isFetching.value"
        :failed="outboxQ.isError.value"
        :empty-title="t('site.ops.sre.emptyOutbox')"
        @retry="outboxQ.refetch()"
      >
        <template #toolbar>
          <DkFilterBar
            :show-search="false"
            :show-reset="Boolean(outboxStatusFilter || outboxTopicFilter)"
            :loading="outboxQ.isFetching.value"
            :reset-label="t('site.common.reset')"
            :refresh-label="t('site.common.refresh')"
            @reset="() => { outboxStatusFilter = ''; outboxTopicFilter = '' }"
            @refresh="outboxQ.refetch()"
          >
            <DkSelect v-model="outboxStatusFilter" :label="t('site.ops.sre.colState')" :options="outboxStatusOptions" />
            <DkField v-model="outboxTopicFilter" :label="t('site.ops.sre.colTopic')" placeholder="commerce." />
            <template #actions>
              <DkButton
                variant="danger"
                size="sm"
                icon="refresh"
                :disabled="(outboxQ.data.value?.stats.deadLetterCount ?? 0) === 0"
                @click="replayDialogOpen = true"
              >
                {{ t('site.ops.sre.replayDeadLetters') }}
              </DkButton>
            </template>
          </DkFilterBar>
        </template>
        <template #cell-topic="{ row }">
          <DkStack gap="xs">
            <DkText as="code" variant="mono">{{ row.topic }}</DkText>
            <DkText variant="caption" tone="muted">{{ row.id }}</DkText>
          </DkStack>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'dead_letter' ? 'danger' : row.status === 'delivered' ? 'success' : 'warning'" size="sm">
            {{ te(null, row.status) }}
          </DkBadge>
        </template>
        <template #cell-lastError="{ row }">
          <DkText variant="caption" tone="muted" truncate>{{ row.lastError || '—' }}</DkText>
        </template>
        <template #cell-createdAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
        </template>
      </DkDataTable>
    </template>

    <!-- Panel 3: Mail Delivery Receipts -->
    <template v-else-if="activePanel === 'mail'">
      <DkDataTable
        :rows="mailQ.data.value?.items ?? []"
        :columns="mailColumns"
        row-key="id"
        :loading="mailQ.isFetching.value"
        :failed="mailQ.isError.value"
        :empty-title="t('site.ops.sre.emptyMail')"
        @retry="mailQ.refetch()"
      >
        <template #toolbar>
          <DkStack direction="row" align="center" justify="between" gap="sm">
            <DkText variant="caption" tone="muted">{{ t('site.ops.sre.mailHint') }}</DkText>
            <DkButton variant="tonal" size="sm" icon="refresh" :loading="mailQ.isFetching.value" @click="mailQ.refetch()">
              {{ t('site.common.refresh') }}
            </DkButton>
          </DkStack>
        </template>
        <template #cell-id="{ row }">
          <DkText as="code" variant="mono">{{ row.id }}</DkText>
        </template>
        <template #cell-outcome="{ row }">
          <DkBadge tone="warning" size="sm">{{ te(null, row.outcome) }}</DkBadge>
        </template>
        <template #cell-reservedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.reservedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            variant="tonal"
            size="sm"
            icon="check"
            :loading="ackingMailId === row.id"
            @click="ackReceipt(row)"
          >
            {{ t('site.ops.sre.ackMail') }}
          </DkButton>
        </template>
      </DkDataTable>
    </template>

    <!-- Panel 4: Online Consistency Maintenance -->
    <template v-else-if="activePanel === 'maintenance'">
      <DkSection padding="lg" :title="t('site.ops.sre.maintTitle')" :description="t('site.ops.sre.maintDesc')">
        <DkGrid :cols="2" gap="md">
          <DkSelect v-model="maintMode" :label="t('site.ops.sre.maintModeLabel')" :options="maintModeOptions" />
          <DkSelect v-model="maintTargetId" :label="t('site.ops.sre.maintTargetLabel')" :options="maintTargetOptions" />
        </DkGrid>

        <template #footer>
          <DkButton
            :variant="maintMode === 'apply' ? 'danger' : 'filled'"
            icon="play"
            :loading="runningMaint"
            :disabled="!maintCatalogQ.data.value?.available"
            @click="triggerMaintenance"
          >
            {{ t('site.ops.sre.runMaintAction') }}
          </DkButton>
        </template>
      </DkSection>

      <DkSection v-if="maintReport" padding="lg" :title="t('site.ops.sre.maintResultTitle')">
        <DkStack gap="sm">
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('site.ops.sre.maintModeLabel') }}</DkText>
            <DkBadge tone="primary" size="sm">{{ te(null, maintReport.mode) }}</DkBadge>
          </DkTonalRow>
          <DkBanner v-if="maintReport.failure" tone="danger">{{ maintReport.failure }}</DkBanner>
          <DkStack v-if="maintReport.inspections?.length" gap="xs">
            <DkTonalRow v-for="(f, idx) in maintReport.inspections" :key="`i-${idx}`">
              <DkText as="code" variant="mono">{{ f.id }} · {{ f.class }} {{ f.field || '' }}</DkText>
              <DkBadge :tone="f.count > 0 ? 'warning' : 'success'" size="sm">{{ formatNumber(f.count) }}</DkBadge>
            </DkTonalRow>
          </DkStack>
          <DkStack v-if="maintReport.retention?.length" gap="xs">
            <DkTonalRow v-for="(r, idx) in maintReport.retention" :key="`r-${idx}`">
              <DkText as="code" variant="mono">{{ r.owner }} · {{ r.view }} · {{ r.class }}</DkText>
              <DkBadge tone="info" size="sm">{{ formatNumber(r.count) }}</DkBadge>
            </DkTonalRow>
          </DkStack>
          <DkStack v-if="maintReport.repairs?.length" gap="xs">
            <DkTonalRow v-for="(rep, idx) in maintReport.repairs" :key="`p-${idx}`">
              <DkText as="code" variant="mono">{{ rep.id }} (v{{ rep.version }})</DkText>
              <DkText variant="caption" tabular>
                {{ rep.state }} · checked {{ rep.checked }} · pending {{ rep.pending }} · changed {{ rep.changed }} · invalid {{ rep.invalid }}
              </DkText>
            </DkTonalRow>
          </DkStack>
        </DkStack>
      </DkSection>
    </template>

    <!-- Panel 5: L1 HotCache Telemetry & Flush -->
    <template v-else-if="activePanel === 'hotcache'">
      <DkDataTable
        :rows="hotcacheQ.data.value?.namespaces ?? []"
        :columns="hotcacheColumns"
        row-key="name"
        :loading="hotcacheQ.isFetching.value"
        :failed="hotcacheQ.isError.value"
        :empty-title="t('site.ops.sre.emptyHotcache')"
        @retry="hotcacheQ.refetch()"
      >
        <template #toolbar>
          <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
            <DkText variant="caption" tone="muted">
              {{ hotcacheQ.data.value?.nodeId || '—' }}
            </DkText>
            <DkStack direction="row" gap="xs">
              <DkButton variant="tonal" size="sm" icon="refresh" :loading="hotcacheQ.isFetching.value" @click="hotcacheQ.refetch()">
                {{ t('site.common.refresh') }}
              </DkButton>
              <DkButton variant="danger" size="sm" icon="trash" @click="flushAllDialogOpen = true">
                {{ t('site.ops.sre.flushAllCache') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </template>
        <template #cell-name="{ row }">
          <DkText as="code" variant="mono">{{ row.name }}</DkText>
        </template>
        <template #cell-capacity="{ row }">
          <DkText tabular>{{ formatNumber(row.entries) }} / {{ formatNumber(row.maxEntries) }}</DkText>
        </template>
        <template #cell-hitRate="{ row }">
          <DkText as="strong" variant="body-strong" tabular>{{ formatHitRate(row) }}</DkText>
        </template>
        <template #cell-counters="{ row }">
          <DkText variant="caption" tone="muted" tabular>
            H:{{ formatNumber(row.hits) }} · M:{{ formatNumber(row.misses) }} · E:{{ formatNumber(row.evictions) }}
          </DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            variant="tonal"
            size="sm"
            icon="trash"
            :loading="flushingNs === row.name"
            @click="flushNamespace(row.name)"
          >
            {{ t('site.ops.sre.flushNs') }}
          </DkButton>
        </template>
      </DkDataTable>
    </template>

    <!-- Panel 6: Break-Glass Offline CLI Runbook -->
    <template v-else>
      <DkBanner tone="info" icon="terminal">
        {{ t('site.ops.cli.readOnlyNotice') }}
        <template #actions>
          <DkBadge tone="info" size="sm">CLI-only</DkBadge>
        </template>
      </DkBanner>

      <DkSection
        v-for="tool in CLI_TOOLS"
        :key="tool.id"
        padding="lg"
        :description="t(tool.descKey)"
      >
        <template #header>
          <DkStack direction="row" align="center" gap="sm">
            <DkIcon name="terminal" :size="17" />
            <DkText as="h3" variant="section-title">{{ t(tool.titleKey) }}</DkText>
          </DkStack>
        </template>
        <template #actions>
          <DkBadge tone="neutral" size="sm">{{ tool.workdir }}</DkBadge>
        </template>

        <DkCodeBlock :code="tool.command" :copy-label="t('site.common.copy')" />
      </DkSection>
    </template>

    <!-- High-Sec Confirmation Dialogs -->
    <DkConfirmDangerDialog
      v-model:open="replayDialogOpen"
      :title="t('site.ops.sre.replayConfirmTitle')"
      :impact-summary="t('site.ops.sre.replayConfirmImpact')"
      :require-reason="false"
      :confirm-label="t('site.ops.sre.replayDeadLetters')"
      :cancel-label="t('site.common.cancel')"
      :loading="replayingOutbox"
      @confirm="confirmReplayOutbox"
    />

    <DkConfirmDangerDialog
      v-model:open="maintApplyDialogOpen"
      :title="t('site.ops.sre.maintApplyTitle')"
      :impact-summary="t('site.ops.sre.maintApplyImpact', { target: maintTargetId || t('site.ops.sre.allTargets') })"
      confirm-keyword="APPLY"
      :require-reason="false"
      :confirm-label="t('site.ops.sre.runMaintAction')"
      :cancel-label="t('site.common.cancel')"
      :loading="runningMaint"
      @confirm="executeMaintenance"
    />

    <DkConfirmDangerDialog
      v-model:open="flushAllDialogOpen"
      :title="t('site.ops.sre.flushAllTitle')"
      :impact-summary="t('site.ops.sre.flushAllImpact')"
      :require-reason="false"
      :confirm-label="t('site.ops.sre.flushAllCache')"
      :cancel-label="t('site.common.cancel')"
      :loading="flushingAll"
      @confirm="confirmFlushAllCache"
    />
  </DkStack>
</template>
