<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkSelect,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type {
  ComponentHealthStatus,
  IncidentSeverity,
  IncidentStatus,
  SiteOperationsStatusIncident,
  StatusComponentName,
} from '../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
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

const severityOptions: readonly DkSelectOption[] = [
  { label: 'minor', value: 'minor' },
  { label: 'major', value: 'major' },
  { label: 'critical', value: 'critical' },
  { label: 'maintenance', value: 'maintenance' },
]

const incidentStatusOptions: readonly DkSelectOption[] = [
  { label: 'investigating', value: 'investigating' },
  { label: 'identified', value: 'identified' },
  { label: 'monitoring', value: 'monitoring' },
  { label: 'resolved', value: 'resolved' },
]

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

function toggleComponent(comp: StatusComponentName) {
  const idx = incidentForm.affectedComponents.indexOf(comp)
  if (idx >= 0) {
    incidentForm.affectedComponents.splice(idx, 1)
  } else {
    incidentForm.affectedComponents.push(comp)
  }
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
  <div class="dk-tab-pane">
    <!-- Live Subsystem Health Summary -->
    <DkElevatedCard padding="lg">
      <div class="dk-section-head">
        <div class="dk-inline">
          <h2 class="dk-section-title">{{ t('site.ops.status.summaryTitle') }}</h2>
          <DkBadge :tone="healthTone(statusSummaryQ.data.value?.overallStatus)">
            {{ statusSummaryQ.data.value?.overallStatus ?? '—' }}
          </DkBadge>
        </div>
        <div class="dk-inline">
          <DkButton variant="tonal" size="sm" icon="activity" :loading="sampling" @click="runHealthSample">
            {{ t('site.ops.status.sampleButton') }}
          </DkButton>
          <DkButton variant="filled" size="sm" icon="plus" @click="openCreateIncident">
            {{ t('site.ops.status.createIncidentButton') }}
          </DkButton>
        </div>
      </div>

      <div class="dk-components-grid">
        <DkTonalRow v-for="comp in statusSummaryQ.data.value?.components ?? []" :key="comp.component">
          <div class="dk-col">
            <code class="dk-code">{{ comp.component }}</code>
            <span class="dk-muted dk-tabular">
              24h {{ comp.uptime24hPercent.toFixed(2) }}% · {{ comp.latestLatencyMs }} ms
            </span>
          </div>
          <DkBadge :tone="healthTone(comp.status)" size="sm">{{ comp.status }}</DkBadge>
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <!-- Incidents Table -->
    <DkDataTable
      :rows="[...(incidentsQ.data.value?.items ?? [])]"
      :columns="incidentColumns"
      row-key="id"
      :loading="incidentsQ.isFetching.value"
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
      @update:page="p => { incidentPage = p }"
      @update:page-size="s => { incidentPageSize = s; incidentPage = 1 }"
    >
      <template #cell-severity="{ row }">
        <DkBadge :tone="severityTone(row.severity)" size="sm">{{ row.severity }}</DkBadge>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'resolved' ? 'success' : 'warning'" size="sm">{{ row.status }}</DkBadge>
      </template>
      <template #cell-affectedComponents="{ row }">
        <span class="dk-muted">{{ row.affectedComponents.join(', ') }}</span>
      </template>
      <template #cell-updatedAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div class="dk-row-actions" @click.stop>
          <DkButton variant="tonal" size="sm" icon="message-square" @click="openAddUpdate(row)">
            {{ t('site.ops.status.addUpdateButton') }}
          </DkButton>
          <DkButton variant="text" size="sm" icon="sliders" @click="openEditIncident(row)">
            {{ t('site.common.edit') }}
          </DkButton>
        </div>
      </template>
    </DkDataTable>

    <!-- Create / Edit Incident Dialog -->
    <DkDialog
      v-model:open="incidentDialogOpen"
      :title="editingIncidentId ? t('site.ops.status.editIncidentTitle') : t('site.ops.status.createIncidentButton')"
      size="md"
    >
      <div class="dk-form-stack">
        <DkField v-model="incidentForm.title" :label="t('site.ops.status.colTitle')" :required="true" />
        <div class="dk-form-row">
          <DkSelect v-model="incidentForm.severity" :label="t('site.ops.status.colSeverity')" :options="severityOptions" />
          <DkSelect v-model="incidentForm.status" :label="t('site.ops.status.colStatus')" :options="incidentStatusOptions" />
        </div>
        <div class="dk-comp-picker">
          <span class="dk-muted">{{ t('site.ops.status.colComponents') }}</span>
          <div class="dk-comp-chips">
            <button
              v-for="comp in ALL_COMPONENTS"
              :key="comp"
              type="button"
              class="dk-chip"
              :class="{ 'dk-chip--active': incidentForm.affectedComponents.includes(comp) }"
              @click="toggleComponent(comp)"
            >
              {{ comp }}
            </button>
          </div>
        </div>
        <DkField
          v-if="!editingIncidentId"
          v-model="incidentForm.message"
          type="textarea"
          :rows="4"
          :label="t('site.ops.status.fieldInitialMessage')"
          :required="true"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="incidentDialogOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="savingIncident"
          :disabled="!incidentForm.title.trim() || (!editingIncidentId && !incidentForm.message.trim())"
          @click="saveIncident"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Append Incident Timeline Update Dialog -->
    <DkDialog
      v-model:open="updateDialogOpen"
      :title="t('site.ops.status.addUpdateTitle')"
      :description="updateTarget?.title"
      size="md"
    >
      <div class="dk-form-stack">
        <DkSelect v-model="updateForm.status" :label="t('site.ops.status.colStatus')" :options="incidentStatusOptions" />
        <DkField
          v-model="updateForm.message"
          type="textarea"
          :rows="4"
          :label="t('site.ops.status.fieldUpdateMessage')"
          :required="true"
        />
      </div>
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
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.dk-section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.dk-components-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 10px;
}

.dk-col {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dk-inline {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 10px;
}

.dk-comp-picker {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-comp-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dk-chip {
  height: 30px;
  padding: 0 11px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  cursor: pointer;
}

.dk-chip--active {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-weight: 600;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 600;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
