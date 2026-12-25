<script setup lang="ts">
import { HighSecSessionBanner, useHighSec } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkActorBadge,
  DkBadge,
  DkBanner,
  DkButton,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkText,
  DkWorkPage,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import type { AuditOutcome, AuditQueryFactRecord } from '../../types/site.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const route = useRoute()
const highSec = useHighSec()
const toast = useToast()
const api = useSiteApi()
const queryClient = useQueryClient()

const { state: tableState, hasActiveFilters, reset: resetFilters } = useUrlTableState({
  pageSize: 50,
  filters: {
    action: '',
    actor: '',
    object: '',
    outcome: '',
    from: '',
    to: '',
    id: '',
    correlationId: '',
  },
})

const actorPickerUid = ref<number | null>(null)
watch(actorPickerUid, (uid) => {
  if (uid && uid > 0) {
    tableState.filters.actor = String(uid)
  }
})

// Keep highlighted deep-link ?id= synced from entityRoutes resolution
watch(
  () => route.query.id,
  (val) => {
    const idStr = Array.isArray(val) ? String(val[0] ?? '') : String(val ?? '')
    if (idStr && tableState.filters.id !== idStr) {
      tableState.filters.id = idStr
    }
  },
  { immediate: true },
)

watch(
  () => [
    tableState.filters.action,
    tableState.filters.actor,
    tableState.filters.object,
    tableState.filters.outcome,
    tableState.filters.from,
    tableState.filters.to,
    tableState.filters.id,
    tableState.filters.correlationId,
  ],
  () => {
    tableState.page = 1
  },
)

const auditQ = useQuery({
  queryKey: [
    'site',
    'audit-logs',
    () => highSec.elevated.value,
    () => tableState.page,
    () => tableState.pageSize,
    () => tableState.filters.action,
    () => tableState.filters.actor,
    () => tableState.filters.object,
    () => tableState.filters.outcome,
    () => tableState.filters.from,
    () => tableState.filters.to,
    () => tableState.filters.id,
    () => tableState.filters.correlationId,
  ],
  enabled: () => highSec.elevated.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAuditLogs(
      {
        id: tableState.filters.id.trim() || undefined,
        correlationId: tableState.filters.correlationId.trim() || undefined,
        action: tableState.filters.action.trim() || undefined,
        actor: tableState.filters.actor.trim() || undefined,
        object: tableState.filters.object.trim() || undefined,
        outcome: tableState.filters.outcome || undefined,
        from: tableState.filters.from ? new Date(tableState.filters.from).toISOString() : undefined,
        to: tableState.filters.to ? new Date(tableState.filters.to).toISOString() : undefined,
        page: tableState.page,
        pageSize: tableState.pageSize,
      },
      signal,
    ),
})

const rows = computed<readonly AuditQueryFactRecord[]>(() => auditQ.data.value?.items ?? [])

const tablePageMeta = computed(() =>
  auditQ.data.value
    ? {
      page: auditQ.data.value.page,
      pageSize: auditQ.data.value.pageSize,
      total: auditQ.data.value.total,
      hasMore: auditQ.data.value.hasMore,
    }
    : null,
)

function filterByCorrelation(cid: string) {
  if (!cid) return
  tableState.filters.correlationId = cid
}

const outcomeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.audit.outcomeAll'), value: '' },
  { label: t('site.audit.outcome_allowed'), value: 'allowed' },
  { label: t('site.audit.outcome_succeeded'), value: 'succeeded' },
  { label: t('site.audit.outcome_denied'), value: 'denied' },
  { label: t('site.audit.outcome_failed'), value: 'failed' },
  { label: t('site.audit.outcome_unchanged'), value: 'unchanged' },
  { label: t('site.audit.outcome_unconfirmed'), value: 'unconfirmed' },
])

const columns = computed<DkTableColumn<AuditQueryFactRecord>[]>(() => [
  { key: 'occurredAt', label: t('site.audit.colOccurredAt'), width: '165px' },
  { key: 'action', label: t('site.audit.colAction'), minWidth: '180px' },
  { key: 'outcome', label: t('site.audit.colOutcome'), width: '115px' },
  { key: 'actor', label: t('site.audit.colActor'), minWidth: '170px' },
  { key: 'object', label: t('site.audit.colObject'), minWidth: '170px' },
  { key: 'correlationId', label: t('site.audit.colCorrelation'), width: '150px' },
])

function outcomeTone(outcome: AuditOutcome): 'success' | 'danger' | 'warning' | 'neutral' {
  if (outcome === 'allowed' || outcome === 'succeeded') return 'success'
  if (outcome === 'denied' || outcome === 'failed') return 'danger'
  if (outcome === 'unconfirmed') return 'warning'
  return 'neutral'
}

// Detail inspection drawer
const selectedRecord = ref<AuditQueryFactRecord | null>(null)
const detailDrawerOpen = ref(false)

const detailItems = computed<DkKeyValueItem[]>(() => {
  const rec = selectedRecord.value
  if (!rec) return []
  return [
    { key: 'id', label: 'ID', value: rec.id, mono: true },
    { key: 'correlationId', label: t('site.audit.colCorrelation'), value: rec.correlationId, mono: true },
    { key: 'domain', label: t('site.audit.colDomain'), value: rec.domain || '—', mono: true },
    { key: 'action', label: t('site.audit.colAction'), value: rec.action, mono: true },
    { key: 'summary', label: t('site.audit.colSummary'), value: rec.summary || '—' },
    { key: 'outcome', label: t('site.audit.colOutcome'), value: rec.outcome },
    { key: 'occurredAt', label: t('site.audit.colOccurredAt'), value: formatDateTime(rec.occurredAt), tabular: true },
    { key: 'actor', label: t('site.audit.colActor'), value: `${rec.actorKind ? `[${rec.actorKind}] ` : ''}${rec.actor}`, mono: true },
    { key: 'object', label: t('site.audit.colObject'), value: `${rec.objectKind ? `[${rec.objectKind}] ` : ''}${rec.object}`, mono: true },
  ]
})

function openDetail(row: AuditQueryFactRecord) {
  selectedRecord.value = row
  detailDrawerOpen.value = true
}

// Verified SHA-256 export dialog
const exportDialogOpen = ref(false)
const exporting = ref(false)
const exportForm = reactive({
  format: 'ndjson' as 'ndjson' | 'csv',
  maxRecords: '5000',
  reason: '',
})
const lastVerifiedExport = ref<{
  filename: string
  sha256: string | null
  sha256Verified: boolean
  count: number | null
  exportedAt: string
} | null>(null)

const formatOptions: readonly DkSelectOption[] = [
  { label: 'NDJSON (application/x-ndjson)', value: 'ndjson' },
  { label: 'RFC 4180 CSV (text/csv)', value: 'csv' },
]

watch(highSec.explicitLockCount, () => {
  detailDrawerOpen.value = false
  selectedRecord.value = null
  lastVerifiedExport.value = null
  queryClient.removeQueries({ queryKey: ['site', 'audit-logs'] })
})

async function runVerifiedExport() {
  exporting.value = true
  try {
    const maxRec = Number.parseInt(exportForm.maxRecords, 10)
    const result = await api.exportAuditLogs({
      format: exportForm.format,
      action: tableState.filters.action.trim() || undefined,
      actor: tableState.filters.actor.trim() || undefined,
      object: tableState.filters.object.trim() || undefined,
      outcome: (tableState.filters.outcome || undefined) as AuditOutcome | undefined,
      from: tableState.filters.from ? new Date(tableState.filters.from).toISOString() : undefined,
      to: tableState.filters.to ? new Date(tableState.filters.to).toISOString() : undefined,
      maxRecords: Number.isFinite(maxRec) && maxRec > 0 ? maxRec : undefined,
      reason: exportForm.reason.trim() || undefined,
    })

    // Trigger verified blob download (even if High-Sec stepped up in-place during request replay)
    const url = URL.createObjectURL(result.blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = result.filename
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    URL.revokeObjectURL(url)

    lastVerifiedExport.value = {
      filename: result.filename,
      sha256: result.sha256,
      sha256Verified: result.sha256Verified,
      count: result.count,
      exportedAt: new Date().toISOString(),
    }
    toast.success(
      t('site.audit.exportVerifiedSuccess', {
        filename: result.filename,
        count: result.count ?? 0,
      }),
    )
    exportDialogOpen.value = false
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.audit.exportFailed'))
  } finally {
    exporting.value = false
  }
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(t('site.common.copied'))
  } catch {
    toast.warning(t('site.common.copyFailed'))
  }
}
</script>

<template>
  <DkWorkPage class="dk-site-page" :title="t('site.audit.title')" :description="t('site.audit.subtitle')">
    <template #actions>
      <DkButton
        variant="filled"
        size="sm"
        icon="download"
        @click="exportDialogOpen = true"
      >
        {{ t('site.audit.exportButton') }}
      </DkButton>
    </template>

    <HighSecSessionBanner
      :description="t('site.audit.highSecDesc')"
      @elevated="auditQ.refetch()"
    />

    <!-- Verified SHA-256 export receipt -->
    <DkBanner
      v-if="lastVerifiedExport"
      :tone="lastVerifiedExport.sha256Verified ? 'success' : 'danger'"
      icon="shield-check"
      :title="t('site.audit.exportReceiptTitle')"
    >
      <DkStack gap="xs">
        <DkStack direction="row" align="center" gap="sm" wrap>
          <DkBadge
            :tone="lastVerifiedExport.sha256Verified ? 'success' : 'danger'"
            size="sm"
          >
            {{
              lastVerifiedExport.sha256Verified
                ? t('site.audit.shaVerified')
                : t('site.audit.shaUnverified')
            }}
          </DkBadge>
          <DkText variant="caption" tone="muted" tabular>
            {{ lastVerifiedExport.filename }} · {{ lastVerifiedExport.count ?? 0 }} rows
          </DkText>
        </DkStack>
        <DkText as="code" variant="mono">{{ lastVerifiedExport.sha256 || '—' }}</DkText>
      </DkStack>
      <template v-if="lastVerifiedExport.sha256" #actions>
        <DkButton
          variant="text"
          size="sm"
          icon="copy"
          @click="copyText(lastVerifiedExport.sha256)"
        >
          {{ t('site.audit.copySha256') }}
        </DkButton>
      </template>
    </DkBanner>

    <DkFilterBar
      :show-search="false"
      :show-reset="hasActiveFilters"
      :loading="auditQ.isFetching.value"
      :reset-label="t('site.common.reset')"
      :refresh-label="t('site.common.refresh')"
      @reset="resetFilters"
      @refresh="() => { if (highSec.elevated.value) void auditQ.refetch(); else void highSec.ensureElevated() }"
    >
      <DkGrid cols="auto" min-item-width="165px" gap="sm" style="width: 100%">
        <DkField
          v-model="tableState.filters.action"
          :label="t('site.audit.filterAction')"
          placeholder="account.login"
        />
        <DkField
          v-model="tableState.filters.actor"
          :label="t('site.audit.filterActor')"
          placeholder="10001 / hash"
        />
        <AdminUserPicker
          v-model="actorPickerUid"
          :label="t('site.audit.quickActorPicker')"
        />
        <DkField
          v-model="tableState.filters.object"
          :label="t('site.audit.filterObject')"
          placeholder="uuid:..."
        />
        <DkField
          v-model="tableState.filters.correlationId"
          :label="t('site.audit.colCorrelation')"
          placeholder="req-..."
        />
        <DkSelect
          v-model="tableState.filters.outcome"
          :label="t('site.audit.filterOutcome')"
          :options="outcomeOptions"
        />
        <DkField
          v-model="tableState.filters.from"
          type="datetime-local"
          :label="t('site.audit.filterFrom')"
        />
        <DkField
          v-model="tableState.filters.to"
          type="datetime-local"
          :label="t('site.audit.filterTo')"
        />
      </DkGrid>
    </DkFilterBar>

    <DkBanner v-if="tableState.filters.id" tone="info" icon="filter">
      {{ t('site.audit.deepLinkFilter', { id: tableState.filters.id }) }}
      <template #actions>
        <DkButton variant="text" size="sm" icon="x" @click="tableState.filters.id = ''">
          {{ t('site.common.clear') }}
        </DkButton>
      </template>
    </DkBanner>

    <DkSection v-if="!highSec.elevated.value" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('site.audit.lockedEmptyTitle')"
        :description="t('site.audit.lockedEmptyDesc')"
        :action-label="t('site.highSec.unlockButton')"
        @action="highSec.ensureElevated()"
      />
    </DkSection>

    <DkDataTable
      v-else
      :rows="rows"
      :columns="columns"
      row-key="id"
      :active-key="tableState.filters.id || selectedRecord?.id || null"
      :loading="auditQ.isFetching.value"
      :stale="auditQ.isPlaceholderData.value"
      :failed="auditQ.isError.value"
      @retry="auditQ.refetch()"
      :page="tableState.page"
      :page-size="tableState.pageSize"
      :page-size-options="[20, 50, 100]"
      :page-meta="tablePageMeta"
      :empty-title="t('site.audit.empty')"
      @update:page="p => { tableState.page = p }"
      @update:page-size="s => { tableState.pageSize = s; tableState.page = 1 }"
      :row-action-label="t('site.common.inspect')"
      @row-click="openDetail"
    >
      <template #cell-occurredAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.occurredAt) }}</DkText>
      </template>
      <template #cell-action="{ row }">
        <DkStack gap="xs">
          <DkStack direction="row" align="center" gap="xs">
            <DkBadge v-if="row.domain" tone="neutral" size="sm">{{ te(null, row.domain) }}</DkBadge>
            <DkText as="code" variant="mono" truncate>{{ row.action }}</DkText>
          </DkStack>
          <DkText v-if="row.summary" variant="caption" tone="muted" truncate>{{ row.summary }}</DkText>
        </DkStack>
      </template>
      <template #cell-outcome="{ row }">
        <DkBadge :tone="outcomeTone(row.outcome)" size="sm">{{ te(null, row.outcome) }}</DkBadge>
      </template>
      <template #cell-actor="{ row }">
        <DkActorBadge
          :actor="row.actor"
          :system-label="t('site.runtimeConfig.systemActor')"
          :copy-label="t('site.common.copy')"
          :copied-toast="t('site.common.copied')"
        />
      </template>
      <template #cell-object="{ row }">
        <DkText as="code" variant="mono" truncate>{{ row.object }}</DkText>
      </template>
      <template #cell-correlationId="{ row }">
        <DkButton
          v-if="row.correlationId"
          variant="text"
          size="sm"
          @click.stop="filterByCorrelation(row.correlationId)"
        >
          <DkText as="code" variant="mono" truncate>{{ row.correlationId }}</DkText>
        </DkButton>
        <DkText v-else variant="caption" tone="muted">—</DkText>
      </template>
    </DkDataTable>

    <!-- Audit Record Detail Drawer -->
    <DkDrawer
      v-model:open="detailDrawerOpen"
      :title="t('site.audit.detailTitle')"
      :subtitle="selectedRecord?.id"
      width="md"
    >
      <DkKeyValue v-if="selectedRecord" :items="detailItems">
        <template #value-outcome>
          <DkBadge :tone="outcomeTone(selectedRecord.outcome)" size="sm">
            {{ te(null, selectedRecord.outcome) }}
          </DkBadge>
        </template>
      </DkKeyValue>
    </DkDrawer>

    <!-- Verified Stream Export Dialog -->
    <DkDialog
      v-model:open="exportDialogOpen"
      :title="t('site.audit.exportDialogTitle')"
      :description="t('site.audit.exportDialogDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="exportForm.format"
          :label="t('site.audit.exportFormat')"
          :options="formatOptions"
        />
        <DkField
          v-model="exportForm.maxRecords"
          type="number"
          :label="t('site.audit.exportMaxRecords')"
        />
        <DkField
          v-model="exportForm.reason"
          type="textarea"
          :rows="3"
          :label="t('site.common.auditReason')"
          :placeholder="t('site.audit.exportReasonPlaceholder')"
          :maxlength="500"
        />
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="exportDialogOpen = false">
          {{ t('site.common.cancel') }}
        </DkButton>
        <DkButton
          variant="filled"
          icon="download"
          :loading="exporting"
          @click="runVerifiedExport"
        >
          {{ t('site.audit.exportConfirm') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>
