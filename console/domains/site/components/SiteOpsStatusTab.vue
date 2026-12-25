<script setup lang="ts">
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkFilterChips,
  DkGrid,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type {
  ComponentHealthStatus,
  IncidentSeverity,
  IncidentStatus,
  SiteOperationsStatusIncident,
  StatusComponentName,
} from '../types/site.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const incidentPage = ref(1)
const incidentPageSize = ref(20)
const filterIncidentStatus = ref('')

const statusSummaryQ = useQuery({
  queryKey: ['site', 'ops', 'status-summary'],
  queryFn: ({ signal }) => api.getStatusSummary(signal),
})

const incidentsQ = useQuery({
  queryKey: ['site', 'ops', 'status-incidents', incidentPage, incidentPageSize, filterIncidentStatus],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listStatusIncidents(
      {
        status: filterIncidentStatus.value || undefined,
        page: incidentPage.value,
        pageSize: incidentPageSize.value,
      },
      signal,
    ),
})

const sampling = ref(false)
async function runHealthSample() {
  sampling.value = true
  try {
    const samples = await api.triggerHealthSample()
    toast.success(t('site.ops.status.sampleSuccess', { count: samples.length }))
    await statusSummaryQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.status.sampleFailed'))
  } finally {
    sampling.value = false
  }
}

function healthTone(s?: ComponentHealthStatus): 'success' | 'warning' | 'danger' | 'neutral' {
  if (s === 'operational') return 'success'
  if (s === 'degraded') return 'warning'
  if (s === 'outage') return 'danger'
  return 'neutral'
}

function severityTone(s: IncidentSeverity): 'danger' | 'warning' | 'info' | 'neutral' {
  if (s === 'critical') return 'danger'
  if (s === 'major') return 'warning'
  if (s === 'maintenance') return 'info'
  return 'neutral'
}

const ALL_COMPONENTS: readonly StatusComponentName[] = [
  'database',
  'object_storage',
  'search',
  'jobs',
  'realtime',
  'overall',
]

const severityOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.ops.status.severity_minor'), value: 'minor' },
  { label: t('site.ops.status.severity_major'), value: 'major' },
  { label: t('site.ops.status.severity_critical'), value: 'critical' },
  { label: t('site.ops.status.severity_maintenance'), value: 'maintenance' },
])

const incidentStatusOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.ops.status.status_investigating'), value: 'investigating' },
  { label: t('site.ops.status.status_identified'), value: 'identified' },
  { label: t('site.ops.status.status_monitoring'), value: 'monitoring' },
  { label: t('site.ops.status.status_resolved'), value: 'resolved' },
])

const incidentStatusFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  ...incidentStatusOptions.value,
])

const selectedIncident = ref<SiteOperationsStatusIncident | null>(null)
const timelineDrawerOpen = ref(false)
const criticalConfirmOpen = ref(false)

function openIncidentTimeline(inc: SiteOperationsStatusIncident) {
  selectedIncident.value = inc
  timelineDrawerOpen.value = true
}

const incidentColumns = computed<DkTableColumn<SiteOperationsStatusIncident>[]>(() => [
  { key: 'title', label: t('site.ops.status.colTitle'), minWidth: '200px' },
  { key: 'severity', label: t('site.ops.status.colSeverity'), width: '115px' },
  { key: 'status', label: t('site.ops.status.colStatus'), width: '120px' },
  { key: 'affectedComponents', label: t('site.ops.status.colComponents'), minWidth: '160px' },
  { key: 'updatedAt', label: t('site.ops.status.colUpdatedAt'), width: '160px' },
  { key: 'actions', label: t('site.common.actions'), width: '190px', align: 'right' },
])

// Create / Edit Incident Dialog
const incidentDialogOpen = ref(false)
const editingIncidentId = ref<string | null>(null)
const savingIncident = ref(false)
const incidentForm = reactive({
  title: '',
  severity: 'minor' as IncidentSeverity,
  status: 'investigating' as IncidentStatus,
  affectedComponents: ['overall'] as StatusComponentName[],
  message: '',
})

function openCreateIncident() {
  editingIncidentId.value = null
  incidentForm.title = ''
  incidentForm.severity = 'minor'
  incidentForm.status = 'investigating'
  incidentForm.affectedComponents = ['overall']
  incidentForm.message = ''
  incidentDialogOpen.value = true
}

function openEditIncident(inc: SiteOperationsStatusIncident) {
  editingIncidentId.value = inc.id
  incidentForm.title = inc.title
  incidentForm.severity = inc.severity
  incidentForm.status = inc.status
  incidentForm.affectedComponents = [...inc.affectedComponents]
  incidentForm.message = ''
  incidentDialogOpen.value = true
}

function requestSaveIncident() {
  if (!incidentForm.title.trim()) return
  if (incidentForm.severity === 'critical') {
    criticalConfirmOpen.value = true
    return
  }
  void saveIncident()
}

async function saveIncident() {
  if (!incidentForm.title.trim()) return
  savingIncident.value = true
  try {
    if (editingIncidentId.value) {
      await api.updateStatusIncident(editingIncidentId.value, {
        title: incidentForm.title.trim(),
        severity: incidentForm.severity,
        status: incidentForm.status,
        affectedComponents: incidentForm.affectedComponents,
      })
      toast.success(t('site.ops.status.incidentUpdated'))
    } else {
      await api.createStatusIncident({
        title: incidentForm.title.trim(),
        severity: incidentForm.severity,
        status: incidentForm.status,
        affectedComponents: incidentForm.affectedComponents,
        message: incidentForm.message.trim(),
      })
      toast.success(t('site.ops.status.incidentCreated'))
    }
    criticalConfirmOpen.value = false
    incidentDialogOpen.value = false
    await Promise.all([incidentsQ.refetch(), statusSummaryQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.status.incidentSaveFailed'))
  } finally {
    savingIncident.value = false
  }
}

// Append timeline update dialog
const updateDialogOpen = ref(false)
const updateTarget = ref<SiteOperationsStatusIncident | null>(null)
const updateForm = reactive({
  status: 'monitoring' as IncidentStatus,
  message: '',
})
const addingUpdate = ref(false)

function openAddUpdate(inc: SiteOperationsStatusIncident) {
  updateTarget.value = inc
  updateForm.status = inc.status === 'resolved' ? 'resolved' : 'monitoring'
  updateForm.message = ''
  updateDialogOpen.value = true
}

async function submitIncidentUpdate() {
  if (!updateTarget.value || !updateForm.message.trim()) return
  addingUpdate.value = true
  try {
    await api.addStatusIncidentUpdate(updateTarget.value.id, {
      status: updateForm.status,
      message: updateForm.message.trim(),
    })
    toast.success(t('site.ops.status.updateAdded'))
    updateDialogOpen.value = false
    await Promise.all([incidentsQ.refetch(), statusSummaryQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.status.updateAddFailed'))
  } finally {
    addingUpdate.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <!-- Live Subsystem Health Summary -->
    <DkSection padding="lg" :busy="statusSummaryQ.isFetching.value && statusSummaryQ.isFetched.value">
      <template #header>
        <DkStack direction="row" align="center" gap="sm" wrap>
          <DkText as="h2" variant="section-title">{{ t('site.ops.status.summaryTitle') }}</DkText>
          <DkSkeleton
            v-if="statusSummaryQ.isPending.value && !statusSummaryQ.isFetched.value"
            variant="pill"
            width="76px"
            height="22px"
          />
          <DkBadge v-else :tone="healthTone(statusSummaryQ.data.value?.overallStatus)">
            {{ statusSummaryQ.data.value?.overallStatus ?? '—' }}
          </DkBadge>
        </DkStack>
      </template>
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="activity" :loading="sampling" @click="runHealthSample">
          {{ t('site.ops.status.sampleButton') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="plus" @click="openCreateIncident">
          {{ t('site.ops.status.createIncidentButton') }}
        </DkButton>
      </template>

      <DkAsyncBoundary
        :loading="statusSummaryQ.isFetching.value"
        :failed="statusSummaryQ.isError.value"
        :has-data="(statusSummaryQ.data.value?.components.length ?? 0) > 0"
        :resolved="statusSummaryQ.isSuccess.value"
        :show-progress="false"
        @retry="statusSummaryQ.refetch()"
      >
        <template #skeleton>
          <DkGrid cols="auto" min-item-width="220px" gap="sm">
            <DkSkeleton v-for="n in 6" :key="n" variant="rect" height="54px" />
          </DkGrid>
        </template>

        <DkGrid cols="auto" min-item-width="220px" gap="sm">
          <DkTonalRow v-for="comp in statusSummaryQ.data.value?.components ?? []" :key="comp.component">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ comp.component }}</DkText>
              <DkText variant="caption" tone="muted" tabular>
                24h {{ comp.uptime24hPercent.toFixed(2) }}% · {{ comp.latestLatencyMs }} ms
              </DkText>
            </DkStack>
            <DkBadge :tone="healthTone(comp.status)" size="sm">{{ te(null, comp.status) }}</DkBadge>
          </DkTonalRow>
        </DkGrid>
      </DkAsyncBoundary>
    </DkSection>

    <!-- Incidents Table -->
    <DkDataTable
      :rows="incidentsQ.data.value?.items ?? []"
      :columns="incidentColumns"
      row-key="id"
      :loading="incidentsQ.isFetching.value"
      :stale="incidentsQ.isPlaceholderData.value"
      :failed="incidentsQ.isError.value"
      @retry="incidentsQ.refetch()"
      :page="incidentPage"
      :page-size="incidentPageSize"
      :page-meta="
        incidentsQ.data.value
          ? {
            page: incidentsQ.data.value.page,
            pageSize: incidentsQ.data.value.pageSize,
            total: incidentsQ.data.value.total,
            hasMore: incidentsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.ops.status.noIncidents')"
      :row-action-label="t('site.ops.status.timelineButton')"
      @row-click="openIncidentTimeline"
      @update:page="p => { incidentPage = p }"
      @update:page-size="s => { incidentPageSize = s; incidentPage = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :show-reset="Boolean(filterIncidentStatus)"
          :loading="incidentsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { filterIncidentStatus = ''; incidentPage = 1 }"
          @refresh="incidentsQ.refetch()"
        >
          <DkSelect
            v-model="filterIncidentStatus"
            :label="t('site.ops.status.colStatus')"
            :options="incidentStatusFilterOptions"
            @update:model-value="incidentPage = 1"
          />
        </DkFilterBar>
      </template>
      <template #cell-severity="{ row }">
        <DkBadge :tone="severityTone(row.severity)" size="sm">{{ te(null, row.severity) }}</DkBadge>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'resolved' ? 'success' : 'warning'" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>
      <template #cell-affectedComponents="{ row }">
        <DkText variant="caption" tone="muted" truncate>{{ row.affectedComponents.join(', ') }}</DkText>
      </template>
      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" align="center" justify="end" gap="xs" @click.stop>
          <DkButton variant="tonal" size="sm" icon="message-square" @click="openAddUpdate(row)">
            {{ t('site.ops.status.addUpdateButton') }}
          </DkButton>
          <DkButton variant="text" size="sm" icon="sliders" @click="openEditIncident(row)">
            {{ t('site.common.edit') }}
          </DkButton>
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Create / Edit Incident Dialog -->
    <DkDialog
      v-model:open="incidentDialogOpen"
      :title="editingIncidentId ? t('site.ops.status.editIncidentTitle') : t('site.ops.status.createIncidentButton')"
      size="md"
    >
      <DkStack gap="md">
        <DkField v-model="incidentForm.title" :label="t('site.ops.status.colTitle')" :required="true" />
        <DkGrid cols="auto" min-item-width="160px" gap="md">
          <DkSelect v-model="incidentForm.severity" :label="t('site.ops.status.colSeverity')" :options="severityOptions" />
          <DkSelect v-model="incidentForm.status" :label="t('site.ops.status.colStatus')" :options="incidentStatusOptions" />
        </DkGrid>
        <DkFilterChips
          v-model="incidentForm.affectedComponents"
          :label="t('site.ops.status.colComponents')"
          :options="ALL_COMPONENTS"
        />
        <DkField
          v-if="!editingIncidentId"
          v-model="incidentForm.message"
          type="textarea"
          :rows="4"
          :label="t('site.ops.status.fieldInitialMessage')"
          :required="true"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="incidentDialogOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="savingIncident"
          :disabled="!incidentForm.title.trim() || (!editingIncidentId && !incidentForm.message.trim())"
          @click="requestSaveIncident"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Incident Timeline Drawer -->
    <DkDrawer
      v-model:open="timelineDrawerOpen"
      :title="selectedIncident?.title ?? t('site.ops.status.timelineTitle')"
      :subtitle="selectedIncident ? `${selectedIncident.severity} · ${selectedIncident.status}` : undefined"
      width="md"
    >
      <template #header-actions>
        <DkButton
          v-if="selectedIncident"
          variant="filled"
          size="sm"
          icon="message-square"
          @click="openAddUpdate(selectedIncident)"
        >
          {{ t('site.ops.status.addUpdateButton') }}
        </DkButton>
      </template>
      <DkStack v-if="selectedIncident" gap="sm">
        <DkTonalRow v-for="(upd, idx) in selectedIncident.updates" :key="idx">
          <DkStack gap="xs">
            <DkStack direction="row" align="center" gap="xs">
              <DkBadge :tone="upd.status === 'resolved' ? 'success' : 'warning'" size="sm">
                {{ te(null, upd.status) }}
              </DkBadge>
              <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(upd.createdAt) }}</DkText>
            </DkStack>
            <DkText>{{ upd.message }}</DkText>
          </DkStack>
        </DkTonalRow>
      </DkStack>
    </DkDrawer>

    <!-- Critical Outage Broadcast Guard -->
    <DkConfirmDangerDialog
      v-model:open="criticalConfirmOpen"
      :title="t('site.ops.status.criticalConfirmTitle')"
      :impact-summary="t('site.ops.status.criticalConfirmImpact', { title: incidentForm.title.trim() })"
      confirm-keyword="OUTAGE"
      :require-reason="false"
      :confirm-label="t('site.common.save')"
      :cancel-label="t('site.common.cancel')"
      :loading="savingIncident"
      @confirm="saveIncident"
    />

    <!-- Append Incident Timeline Update Dialog -->
    <DkDialog
      v-model:open="updateDialogOpen"
      :title="t('site.ops.status.addUpdateTitle')"
      :description="updateTarget?.title"
      size="md"
    >
      <DkStack gap="md">
        <DkSelect v-model="updateForm.status" :label="t('site.ops.status.colStatus')" :options="incidentStatusOptions" />
        <DkField
          v-model="updateForm.message"
          type="textarea"
          :rows="4"
          :label="t('site.ops.status.fieldUpdateMessage')"
          :required="true"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="updateDialogOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="addingUpdate"
          :disabled="!updateForm.message.trim()"
          @click="submitIncidentUpdate"
        >
          {{ t('site.ops.status.addUpdateButton') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkStack>
</template>
