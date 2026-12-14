<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkCopyable,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkGrid,
  DkOptionCard,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { HighSecCancelledError, useSiteApi } from '../composables/useSiteApi.ts'
import type {
  StorageBackupRecord,
  StorageCloneMode,
  StorageCloneStatus,
  StorageKind,
  StorageLocality,
  StorageTopologyView,
} from '../types/site.ts'

const props = defineProps<{
  topology: StorageTopologyView
  canWrite: boolean
}>()

const emit = defineEmits<{
  refreshed: []
}>()

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const policyQ = useQuery({
  queryKey: ['site', 'topology', 'backup-policy'],
  queryFn: ({ signal }) => api.getBackupPolicy(signal),
})

const backupsQ = useQuery({
  queryKey: ['site', 'topology', 'backups'],
  queryFn: ({ signal }) => api.listStorageBackups({ limit: 50 }, signal),
})

const clonesQ = useQuery({
  queryKey: ['site', 'topology', 'clones'],
  queryFn: ({ signal }) => api.listStorageClones({ limit: 50 }, signal),
})

const blobStoreOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.unassigned'), value: '' },
  ...props.topology.stores
    .filter(s => s.kind === 'blob')
    .map(s => ({ label: `${s.id} (${s.driver})`, value: s.id })),
])

// --- Backup Policy Editor ---
const savingPolicy = ref(false)
const policyForm = reactive({
  enabled: false,
  cronSchedule: '0 3 * * *',
  includeBlobs: true,
  verifyAfterBackup: true,
  walStreamEnabled: false,
  walStreamIntervalMs: '15000',
  targetBlobStoreId: '',
  retainCount: '14',
  preUpdateHook: true,
  changeNote: '',
})

watch(
  () => policyQ.data.value,
  (p) => {
    if (!p) return
    policyForm.enabled = p.enabled
    policyForm.cronSchedule = p.cronSchedule || '0 3 * * *'
    policyForm.includeBlobs = p.includeBlobs
    policyForm.verifyAfterBackup = p.verifyAfterBackup
    policyForm.walStreamEnabled = p.walStreamEnabled
    policyForm.walStreamIntervalMs = String(p.walStreamIntervalMs || 15000)
    policyForm.targetBlobStoreId = p.targetBlobStoreId ?? ''
    policyForm.retainCount = String(p.retainCount || 14)
    policyForm.preUpdateHook = p.preUpdateHook
  },
  { immediate: true },
)

async function saveBackupPolicy() {
  if (!props.canWrite) return
  savingPolicy.value = true
  try {
    await api.updateBackupPolicy({
      policy: {
        enabled: policyForm.enabled,
        cronSchedule: policyForm.cronSchedule.trim() || '0 3 * * *',
        includeBlobs: policyForm.includeBlobs,
        verifyAfterBackup: policyForm.verifyAfterBackup,
        walStreamEnabled: policyForm.walStreamEnabled,
        walStreamIntervalMs: Number.parseInt(policyForm.walStreamIntervalMs, 10) || 15000,
        targetBlobStoreId: policyForm.targetBlobStoreId || undefined,
        retainCount: Number.parseInt(policyForm.retainCount, 10) || 14,
        preUpdateHook: policyForm.preUpdateHook,
      },
      changeNote: policyForm.changeNote.trim() || undefined,
    })
    toast.success(t('site.lifecycle.policySaved'))
    policyForm.changeNote = ''
    await policyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.lifecycle.policySaveFailed'))
  } finally {
    savingPolicy.value = false
  }
}

// --- Create & Restore Panoramic Backup ---
const createBackupOpen = ref(false)
const creatingBackup = ref(false)
const backupForm = reactive({
  label: '',
  includeBlobs: true,
  verifyRestore: true,
  targetBlobStoreId: '',
})

async function submitCreateBackup() {
  if (!props.canWrite) return
  creatingBackup.value = true
  try {
    const rec = await api.createStorageBackup({
      label: backupForm.label.trim() || undefined,
      includeBlobs: backupForm.includeBlobs,
      verifyRestore: backupForm.verifyRestore,
      targetBlobStoreId: backupForm.targetBlobStoreId || undefined,
    })
    toast.success(t('site.lifecycle.backupCreated', { id: rec.id }))
    createBackupOpen.value = false
    backupForm.label = ''
    await backupsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.lifecycle.backupCreateFailed'))
  } finally {
    creatingBackup.value = false
  }
}

const restoreDialogOpen = ref(false)
const restoreTarget = ref<StorageBackupRecord | null>(null)
const restoringBackup = ref(false)

function openRestoreBackup(rec: StorageBackupRecord) {
  restoreTarget.value = rec
  restoreDialogOpen.value = true
}

async function confirmRestoreBackup() {
  if (!props.canWrite || !restoreTarget.value) return
  restoringBackup.value = true
  try {
    const rec = await api.restoreStorageBackup(restoreTarget.value.id)
    toast.success(t('site.lifecycle.backupRestored', { id: rec.id }))
    restoreDialogOpen.value = false
    restoreTarget.value = null
    await backupsQ.refetch()
    emit('refreshed')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.lifecycle.backupRestoreFailed'))
  } finally {
    restoringBackup.value = false
  }
}

const backupColumns = computed<DkTableColumn<StorageBackupRecord>[]>(() => [
  { key: 'id', label: t('site.lifecycle.colBackupId'), width: '165px' },
  { key: 'trigger', label: t('site.lifecycle.colTrigger'), width: '120px' },
  { key: 'state', label: t('site.lifecycle.colState'), width: '125px' },
  { key: 'totalDocuments', label: t('site.lifecycle.colDataset'), width: '170px' },
  { key: 'checksumSha256', label: 'SHA-256', minWidth: '180px' },
  { key: 'createdAt', label: t('site.lifecycle.colCreatedAt'), width: '155px' },
  { key: 'actions', label: t('site.common.actions'), width: '130px' },
])

// --- 3-Mode Sanitized Environment Clone (High-Sec) ---
const cloneDrawerOpen = ref(false)
const startingClone = ref(false)
const cloneDrivers: readonly DkSelectOption[] = [
  { label: 'SQLite (sqlite)', value: 'sqlite' },
  { label: 'PostgreSQL (postgres)', value: 'postgres' },
  { label: 'MongoDB (mongo)', value: 'mongo' },
]

const cloneForm = reactive({
  mode: 'sliced' as StorageCloneMode,
  driver: 'sqlite',
  path: '/tmp/dokidoki-staging-clone.db',
  uri: '',
  database: 'dokidoki_staging',
  username: '',
  password: '',
  sliceDays: '30',
  samplePercent: '25',
  sanitizePii: true,
  quarantineSideEffects: true,
  note: '',
})

async function submitStartClone() {
  if (!props.canWrite) return
  startingClone.value = true
  try {
    const isSqlite = cloneForm.driver === 'sqlite'
    const kind: StorageKind = cloneForm.driver === 'mongo' ? 'document' : 'relational'
    const locality: StorageLocality = isSqlite ? 'embedded_local' : 'network_shared'
    const res = await api.startStorageClone({
      mode: cloneForm.mode,
      targetEndpoint: {
        id: 'clone_target',
        driver: cloneForm.driver,
        kind,
        locality,
        path: isSqlite ? cloneForm.path.trim() : undefined,
        uri: isSqlite ? undefined : cloneForm.uri.trim(),
        database: isSqlite ? undefined : cloneForm.database.trim() || undefined,
        username: cloneForm.username.trim() || undefined,
        password: cloneForm.password || undefined,
      },
      sliceDays: cloneForm.mode === 'sliced' ? Number.parseInt(cloneForm.sliceDays, 10) || 30 : undefined,
      samplePercent: cloneForm.mode === 'sliced' ? Number.parseInt(cloneForm.samplePercent, 10) || 25 : undefined,
      sanitizePii: cloneForm.sanitizePii,
      quarantineSideEffects: cloneForm.quarantineSideEffects,
      note: cloneForm.note.trim() || undefined,
    })
    toast.success(t('site.lifecycle.cloneStarted', { id: res.id }))
    cloneDrawerOpen.value = false
    await clonesQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.lifecycle.cloneStartFailed'))
  } finally {
    startingClone.value = false
  }
}

const cloneColumns = computed<DkTableColumn<StorageCloneStatus>[]>(() => [
  { key: 'id', label: t('site.lifecycle.colCloneId'), width: '155px' },
  { key: 'mode', label: t('site.lifecycle.colMode'), width: '120px' },
  { key: 'state', label: t('site.lifecycle.colState'), width: '120px' },
  { key: 'targetSummary', label: t('site.topology.fieldTarget'), minWidth: '180px' },
  { key: 'clonedDocuments', label: t('site.lifecycle.colClonedSummary'), width: '190px' },
  { key: 'startedAt', label: t('site.topology.colStartedAt'), width: '155px' },
])

function stateTone(state: string): 'success' | 'warning' | 'danger' | 'info' {
  if (state === 'completed') return 'success'
  if (state === 'failed') return 'danger'
  if (state === 'verifying') return 'warning'
  return 'info'
}
</script>

<template>
  <DkStack gap="lg">
    <!-- 1. Automated Backup Schedule & Pre-Update Safety Policy -->
    <DkSection
      padding="lg"
      :title="t('site.lifecycle.policyTitle')"
      :description="t('site.lifecycle.policyDesc')"
      :busy="policyQ.isFetching.value"
    >
      <DkStack gap="md">
        <DkGrid cols="auto" min-item-width="200px" gap="md">
          <DkField
            v-model="policyForm.cronSchedule"
            :label="t('site.lifecycle.cronLabel')"
            placeholder="0 3 * * *"
            :disabled="!canWrite"
          />
          <DkField
            v-model="policyForm.retainCount"
            type="number"
            :label="t('site.lifecycle.retainCountLabel')"
            :disabled="!canWrite"
          />
          <DkSelect
            v-model="policyForm.targetBlobStoreId"
            :label="t('site.lifecycle.targetBlobStoreLabel')"
            :options="blobStoreOptions"
            :disabled="!canWrite"
          />
        </DkGrid>

        <DkStack direction="row" gap="lg" wrap>
          <DkSwitch v-model="policyForm.enabled" :label="t('site.lifecycle.policyEnabledLabel')" :disabled="!canWrite" />
          <DkSwitch v-model="policyForm.includeBlobs" :label="t('site.lifecycle.includeBlobsLabel')" :disabled="!canWrite" />
          <DkSwitch v-model="policyForm.verifyAfterBackup" :label="t('site.lifecycle.verifyRestoreLabel')" :disabled="!canWrite" />
          <DkSwitch v-model="policyForm.preUpdateHook" :label="t('site.lifecycle.preUpdateHookLabel')" :disabled="!canWrite" />
        </DkStack>

        <DkStack v-if="canWrite" direction="row" align="end" justify="between" gap="md" wrap>
          <DkField v-model="policyForm.changeNote" :label="t('site.common.auditReason')" :maxlength="300" />
          <DkButton variant="filled" icon="check" :loading="savingPolicy" @click="saveBackupPolicy">
            {{ t('site.common.save') }}
          </DkButton>
        </DkStack>
      </DkStack>
    </DkSection>

    <!-- 2. Panoramic Snapshots Table -->
    <DkSection
      padding="lg"
      :title="t('site.lifecycle.backupsTitle')"
      :description="t('site.lifecycle.backupsDesc')"
    >
      <template #actions>
        <DkButton
          v-if="canWrite"
          variant="maintenance"
          size="sm"
          icon="archive"
          @click="createBackupOpen = true"
        >
          {{ t('site.lifecycle.createBackupBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="[...(backupsQ.data.value ?? [])]"
        :columns="backupColumns"
        row-key="id"
        :loading="backupsQ.isFetching.value"
        :failed="backupsQ.isError.value"
        :empty-title="t('site.lifecycle.emptyBackups')"
        @retry="backupsQ.refetch()"
      >
        <template #cell-trigger="{ row }">
          <DkBadge tone="neutral" size="sm">{{ te(null, row.trigger) }}</DkBadge>
        </template>
        <template #cell-state="{ row }">
          <DkStack direction="row" align="center" gap="xs">
            <DkBadge :tone="stateTone(row.state)" size="sm">{{ te(null, row.state) }}</DkBadge>
            <DkBadge v-if="row.verifiedRestore" tone="success" size="sm" icon="shield-check">
              {{ t('site.lifecycle.verifiedBadge') }}
            </DkBadge>
          </DkStack>
        </template>
        <template #cell-totalDocuments="{ row }">
          <DkText tabular>
            {{ formatNumber(row.totalDocuments) }} docs · {{ formatNumber(row.blobObjects) }} blobs
          </DkText>
        </template>
        <template #cell-checksumSha256="{ row }">
          <DkCopyable v-if="row.checksumSha256" :value="row.checksumSha256" />
          <DkText v-else tone="muted">—</DkText>
        </template>
        <template #cell-createdAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            v-if="canWrite && row.state === 'completed'"
            variant="tonal"
            size="sm"
            icon="rotate-ccw"
            @click="openRestoreBackup(row)"
          >
            {{ t('site.lifecycle.restoreBtn') }}
          </DkButton>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- 3. Sanitized Environment Cloning -->
    <DkSection
      padding="lg"
      :title="t('site.lifecycle.clonesTitle')"
      :description="t('site.lifecycle.clonesDesc')"
    >
      <template #actions>
        <DkButton
          v-if="canWrite"
          variant="tonal"
          size="sm"
          icon="copy"
          @click="cloneDrawerOpen = true"
        >
          {{ t('site.lifecycle.startCloneBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="[...(clonesQ.data.value ?? [])]"
        :columns="cloneColumns"
        row-key="id"
        :loading="clonesQ.isFetching.value"
        :failed="clonesQ.isError.value"
        :empty-title="t('site.lifecycle.emptyClones')"
        @retry="clonesQ.refetch()"
      >
        <template #cell-mode="{ row }">
          <DkBadge tone="primary" size="sm">{{ te(null, row.mode) }}</DkBadge>
        </template>
        <template #cell-state="{ row }">
          <DkBadge :tone="stateTone(row.state)" size="sm">{{ te(null, row.state) }}</DkBadge>
        </template>
        <template #cell-targetSummary="{ row }">
          <DkText as="code" variant="mono">{{ row.targetDriver }} · {{ row.targetSummary }}</DkText>
        </template>
        <template #cell-clonedDocuments="{ row }">
          <DkText tabular>
            {{ formatNumber(row.clonedDocuments) }} docs ({{ formatNumber(row.anonymizedRecords) }} masked)
          </DkText>
        </template>
        <template #cell-startedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.startedAt) }}</DkText>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Create Panoramic Backup Dialog -->
    <DkDialog v-model:open="createBackupOpen" :title="t('site.lifecycle.createBackupTitle')" size="md">
      <DkStack gap="md">
        <DkField v-model="backupForm.label" :label="t('site.lifecycle.fieldBackupLabel')" placeholder="before-schema-upgrade" />
        <DkSelect
          v-model="backupForm.targetBlobStoreId"
          :label="t('site.lifecycle.targetBlobStoreLabel')"
          :options="blobStoreOptions"
        />
        <DkSwitch v-model="backupForm.includeBlobs" :label="t('site.lifecycle.includeBlobsLabel')" />
        <DkSwitch v-model="backupForm.verifyRestore" :label="t('site.lifecycle.verifyRestoreLabel')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="createBackupOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="maintenance" icon="archive" :loading="creatingBackup" @click="submitCreateBackup">
          {{ t('site.lifecycle.createBackupBtn') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Restore Backup High-Sec Danger Confirm -->
    <DkConfirmDangerDialog
      v-model:open="restoreDialogOpen"
      :title="t('site.lifecycle.restoreConfirmTitle')"
      :impact-summary="restoreTarget ? t('site.lifecycle.restoreConfirmImpact', { id: restoreTarget.id }) : undefined"
      :confirm-label="t('site.lifecycle.restoreBtn')"
      :cancel-label="t('site.common.cancel')"
      :require-reason="false"
      :loading="restoringBackup"
      @confirm="confirmRestoreBackup"
    />

    <!-- Start Sanitized Clone Drawer (High-Sec) -->
    <DkDrawer v-model:open="cloneDrawerOpen" :title="t('site.lifecycle.startCloneTitle')" width="lg">
      <DkStack gap="md">
        <DkBanner tone="info" icon="shield-check">
          {{ t('site.lifecycle.cloneSafetyBanner') }}
        </DkBanner>

        <DkGrid :cols="3" gap="sm">
          <DkOptionCard
            name="clone-mode"
            value="skeleton"
            icon="layers"
            :title="t('site.lifecycle.modeSkeletonTitle')"
            :description="t('site.lifecycle.modeSkeletonDesc')"
            :model-value="cloneForm.mode"
            @update:model-value="cloneForm.mode = 'skeleton'"
          />
          <DkOptionCard
            name="clone-mode"
            value="sliced"
            icon="filter"
            :title="t('site.lifecycle.modeSlicedTitle')"
            :description="t('site.lifecycle.modeSlicedDesc')"
            :model-value="cloneForm.mode"
            @update:model-value="cloneForm.mode = 'sliced'"
          />
          <DkOptionCard
            name="clone-mode"
            value="full"
            icon="database"
            :title="t('site.lifecycle.modeFullTitle')"
            :description="t('site.lifecycle.modeFullDesc')"
            :model-value="cloneForm.mode"
            @update:model-value="cloneForm.mode = 'full'"
          />
        </DkGrid>

        <DkGrid v-if="cloneForm.mode === 'sliced'" :cols="2" gap="md">
          <DkField v-model="cloneForm.sliceDays" type="number" :label="t('site.lifecycle.sliceDaysLabel')" />
          <DkField v-model="cloneForm.samplePercent" type="number" :label="t('site.lifecycle.samplePercentLabel')" />
        </DkGrid>

        <DkSelect v-model="cloneForm.driver" :label="t('site.topology.fieldDriver')" :options="cloneDrivers" />
        <DkField
          v-if="cloneForm.driver === 'sqlite'"
          v-model="cloneForm.path"
          :label="t('site.topology.fieldPath')"
          placeholder="/tmp/dokidoki-staging.db"
        />
        <template v-else>
          <DkField
            v-model="cloneForm.uri"
            :label="t('site.topology.fieldUri')"
            placeholder="postgres://staging:pass@staging-db:5432/dokidoki_staging"
          />
          <DkField v-model="cloneForm.database" :label="t('site.topology.fieldDatabase')" />
          <DkGrid :cols="2" gap="md">
            <DkField v-model="cloneForm.username" :label="t('site.topology.fieldUsername')" />
            <DkField v-model="cloneForm.password" type="password" :label="t('site.topology.fieldPassword')" />
          </DkGrid>
        </template>

        <DkSwitch v-model="cloneForm.sanitizePii" :label="t('site.lifecycle.sanitizePiiLabel')" />
        <DkSwitch v-model="cloneForm.quarantineSideEffects" :label="t('site.lifecycle.quarantineSideEffectsLabel')" />
        <DkField v-model="cloneForm.note" :label="t('site.common.auditReason')" :maxlength="300" />
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="cloneDrawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="copy"
          :loading="startingClone"
          :disabled="cloneForm.driver === 'sqlite' ? !cloneForm.path.trim() : !cloneForm.uri.trim()"
          @click="submitStartClone"
        >
          {{ t('site.lifecycle.startCloneBtn') }}
        </DkButton>
      </template>
    </DkDrawer>
  </DkStack>
</template>
