<script setup lang="ts">
import { useHighSec } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkIcon,
  DkSelect,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { HighSecSessionBanner } from '@dokidoki/platform-auth'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import type { AuditOutcome, AuditQueryFactRecord } from '../../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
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
  },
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
  ],
  enabled: () => highSec.elevated.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAuditLogs(
      {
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

const rows = computed<AuditQueryFactRecord[]>(() => {
  const all = [...(auditQ.data.value?.items ?? [])]
  const idFilter = tableState.filters.id.trim()
  if (!idFilter) return all
  return all.filter(r => r.id === idFilter || r.correlationId === idFilter)
})

const outcomeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.audit.outcomeAll'), value: '' },
  { label: 'allowed', value: 'allowed' },
  { label: 'succeeded', value: 'succeeded' },
  { label: 'denied', value: 'denied' },
  { label: 'failed', value: 'failed' },
  { label: 'unchanged', value: 'unchanged' },
  { label: 'unconfirmed', value: 'unconfirmed' },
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

let exportRevision = 0
watch(highSec.elevated, elevated => {
  if (elevated) return
  exportRevision++
  detailDrawerOpen.value = false
  selectedRecord.value = null
  exportDialogOpen.value = false
  lastVerifiedExport.value = null
  exportForm.reason = ''
  queryClient.removeQueries({ queryKey: ['site', 'audit-logs'] })
}, { flush: 'sync' })

async function runVerifiedExport() {
  const revision = exportRevision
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

    if (!highSec.elevated.value || revision !== exportRevision) return
    // Trigger verified blob download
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
    <DkElevatedCard v-if="lastVerifiedExport" padding="md">
      <div class="dk-export-receipt">
        <div class="dk-export-receipt__head">
          <div class="dk-export-receipt__title">
            <DkIcon name="shield-check" :size="17" />
            <span>{{ t('site.audit.exportReceiptTitle') }}</span>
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
          </div>
          <DkButton
            v-if="lastVerifiedExport.sha256"
            variant="text"
            size="sm"
            icon="copy"
            @click="copyText(lastVerifiedExport.sha256)"
          >
            {{ t('site.audit.copySha256') }}
          </DkButton>
        </div>

        <DkTonalRow>
          <span class="dk-muted">{{ lastVerifiedExport.filename }} · {{ lastVerifiedExport.count ?? 0 }} rows</span>
          <code class="dk-code-sm">{{ lastVerifiedExport.sha256 || '—' }}</code>
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <DkFilterBar
      :show-search="false"
      :show-reset="hasActiveFilters"
      :loading="auditQ.isFetching.value"
      :reset-label="t('site.common.reset')"
      :refresh-label="t('site.common.refresh')"
      @reset="resetFilters"
      @refresh="() => { if (highSec.elevated.value) void auditQ.refetch(); else void highSec.ensureElevated() }"
    >
      <div class="dk-audit-filters">
        <DkField
          v-model="tableState.filters.action"
          :label="t('site.audit.filterAction')"
          placeholder="account.login"
        />
        <DkField
          v-model="tableState.filters.actor"
          :label="t('site.audit.filterActor')"
          placeholder="uid:10001"
        />
        <DkField
          v-model="tableState.filters.object"
          :label="t('site.audit.filterObject')"
          placeholder="uuid:..."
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
      </div>
    </DkFilterBar>

    <DkTonalRow v-if="tableState.filters.id">
      <div class="dk-inline">
        <DkIcon name="filter" :size="14" />
        <span>{{ t('site.audit.deepLinkFilter', { id: tableState.filters.id }) }}</span>
      </div>
      <DkButton variant="text" size="sm" icon="x" @click="tableState.filters.id = ''">
        {{ t('site.common.clear') }}
      </DkButton>
    </DkTonalRow>

    <DkElevatedCard v-if="!highSec.elevated.value" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('site.audit.lockedEmptyTitle')"
        :description="t('site.audit.lockedEmptyDesc')"
        :action-label="t('site.highSec.unlockButton')"
        @action="highSec.ensureElevated()"
      />
    </DkElevatedCard>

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
      :page-meta="
        auditQ.data.value
          ? {
            page: auditQ.data.value.page,
            pageSize: auditQ.data.value.pageSize,
            total: auditQ.data.value.total,
            hasMore: auditQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.audit.empty')"
      @update:page="p => { tableState.page = p }"
      @update:page-size="s => { tableState.pageSize = s; tableState.page = 1 }"
      :row-action-label="t('site.common.inspect')"
      @row-click="openDetail"
    >
      <template #cell-occurredAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.occurredAt) }}</span>
      </template>
      <template #cell-action="{ row }">
        <code class="dk-code-sm">{{ row.action }}</code>
      </template>
      <template #cell-outcome="{ row }">
        <DkBadge :tone="outcomeTone(row.outcome)" size="sm">{{ row.outcome }}</DkBadge>
      </template>
      <template #cell-actor="{ row }">
        <code class="dk-code-sm dk-truncate">{{ row.actor }}</code>
      </template>
      <template #cell-object="{ row }">
        <code class="dk-code-sm dk-truncate">{{ row.object }}</code>
      </template>
      <template #cell-correlationId="{ row }">
        <code class="dk-code-sm dk-truncate">{{ row.correlationId }}</code>
      </template>
    </DkDataTable>

    <!-- Audit Record Detail Drawer -->
    <DkDrawer
      v-model:open="detailDrawerOpen"
      :title="t('site.audit.detailTitle')"
      :subtitle="selectedRecord?.id"
      width="md"
    >
      <div v-if="selectedRecord" class="dk-stack-sm">
        <DkTonalRow>
          <span class="dk-muted">ID</span>
          <code class="dk-code-sm">{{ selectedRecord.id }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colCorrelation') }}</span>
          <code class="dk-code-sm">{{ selectedRecord.correlationId }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colAction') }}</span>
          <code class="dk-code-sm">{{ selectedRecord.action }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colOutcome') }}</span>
          <DkBadge :tone="outcomeTone(selectedRecord.outcome)" size="sm">
            {{ selectedRecord.outcome }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colOccurredAt') }}</span>
          <span class="dk-tabular">{{ formatDateTime(selectedRecord.occurredAt) }}</span>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colActor') }}</span>
          <code class="dk-code-sm dk-break">{{ selectedRecord.actor }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted">{{ t('site.audit.colObject') }}</span>
          <code class="dk-code-sm dk-break">{{ selectedRecord.object }}</code>
        </DkTonalRow>
      </div>
    </DkDrawer>

    <!-- Verified Stream Export Dialog -->
    <DkDialog
      v-model:open="exportDialogOpen"
      :title="t('site.audit.exportDialogTitle')"
      :description="t('site.audit.exportDialogDesc')"
      size="md"
    >
      <div class="dk-form-stack">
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
      </div>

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

<style scoped>

.dk-audit-filters {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(165px, 1fr));
  gap: 10px;
  width: 100%;
}

.dk-export-receipt {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-export-receipt__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-export-receipt__title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 600;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-code-sm {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-break {
  word-break: break-all;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
