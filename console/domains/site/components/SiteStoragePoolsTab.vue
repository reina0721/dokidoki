<script setup lang="ts">
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDialog,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkGrid,
  DkIcon,
  DkKeyValue,
  DkMeter,
  DkSection,
  DkSelect,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { HighSecCancelledError, useSiteApi } from '../composables/useSiteApi.ts'
import type {
  StorageControlMigrationResult,
  StorageKind,
  StorageLocality,
  StorageNodeHealthView,
  StoragePoolSpec,
  StorageProbeResult,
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

const keyringQ = useQuery({
  queryKey: ['site', 'topology', 'keyring'],
  queryFn: ({ signal }) => api.getKeyringStatus(signal),
})

const pools = computed<StoragePoolSpec[]>(() => props.topology.pools ?? [])
const nodeHealth = computed<StorageNodeHealthView[]>(() => props.topology.nodeHealth ?? [])

const kindOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.catRelational'), value: 'relational' },
  { label: t('site.topology.catDocument'), value: 'document' },
  { label: t('site.topology.catBlob'), value: 'blob' },
  { label: t('site.topology.catEphemeral'), value: 'ephemeral' },
  { label: t('site.topology.catSearch'), value: 'search' },
])

const controlDrivers: readonly DkSelectOption[] = [
  { label: 'PostgreSQL (postgres)', value: 'postgres' },
  { label: 'MongoDB (mongo)', value: 'mongo' },
  { label: 'SQLite (sqlite)', value: 'sqlite' },
]

function compatibleStores(kind: StorageKind): DkSelectOption[] {
  const isData = kind === 'relational' || kind === 'document'
  return props.topology.stores
    .filter(s => (isData ? s.kind === 'relational' || s.kind === 'document' : s.kind === kind))
    .map(s => ({ label: `${s.id} (${s.driver})`, value: s.id }))
}

// --- Autonomous Pool Drawer ---
const poolDrawerOpen = ref(false)
const editingPool = ref(false)
const savingPool = ref(false)
const poolForm = reactive({
  id: '',
  kind: 'relational' as StorageKind,
  primary: '',
  readReplicasCsv: '',
  standbysCsv: '',
  coldStoreId: '',
  fallbackReadStoreId: '',
  changeNote: '',
})

function openCreatePool() {
  editingPool.value = false
  poolForm.id = ''
  poolForm.kind = 'relational'
  poolForm.primary = ''
  poolForm.readReplicasCsv = ''
  poolForm.standbysCsv = ''
  poolForm.coldStoreId = ''
  poolForm.fallbackReadStoreId = ''
  poolForm.changeNote = ''
  poolDrawerOpen.value = true
}

function openEditPool(pool: StoragePoolSpec) {
  editingPool.value = true
  poolForm.id = pool.id
  poolForm.kind = pool.kind
  poolForm.primary = pool.primary
  poolForm.readReplicasCsv = (pool.readReplicas ?? []).join(', ')
  poolForm.standbysCsv = (pool.standbys ?? []).join(', ')
  poolForm.coldStoreId = pool.coldStoreId ?? ''
  poolForm.fallbackReadStoreId = pool.fallbackReadStoreId ?? ''
  poolForm.changeNote = ''
  poolDrawerOpen.value = true
}

function parseCsvIds(raw: string): string[] | undefined {
  const list = raw
    .split(',')
    .map(v => v.trim())
    .filter(Boolean)
  return list.length > 0 ? list : undefined
}

function togglePoolListMember(field: 'readReplicasCsv' | 'standbysCsv', storeId: string) {
  const current = parseCsvIds(poolForm[field]) ?? []
  const next = current.includes(storeId)
    ? current.filter(id => id !== storeId)
    : [...current, storeId]
  poolForm[field] = next.join(', ')
}

function poolListHas(field: 'readReplicasCsv' | 'standbysCsv', storeId: string): boolean {
  return (parseCsvIds(poolForm[field]) ?? []).includes(storeId)
}

async function savePool() {
  const id = poolForm.id.trim()
  if (!props.canWrite || !id || !poolForm.primary) return
  savingPool.value = true
  try {
    await api.upsertStoragePool(id, {
      pool: {
        id,
        kind: poolForm.kind,
        primary: poolForm.primary,
        readReplicas: parseCsvIds(poolForm.readReplicasCsv),
        standbys: parseCsvIds(poolForm.standbysCsv),
        coldStoreId: poolForm.coldStoreId.trim() || undefined,
        fallbackReadStoreId: poolForm.fallbackReadStoreId.trim() || undefined,
      },
      expectedVersion: props.topology.version,
      changeNote: poolForm.changeNote.trim() || undefined,
    })
    toast.success(t('site.pools.poolSaved', { id }))
    poolDrawerOpen.value = false
    emit('refreshed')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.pools.poolSaveFailed'))
  } finally {
    savingPool.value = false
  }
}

const deletePoolOpen = ref(false)
const deletePoolTarget = ref<StoragePoolSpec | null>(null)
const deletingPool = ref(false)

function openDeletePool(pool: StoragePoolSpec) {
  deletePoolTarget.value = pool
  deletePoolOpen.value = true
}

async function confirmDeletePool(payload: { reason: string }) {
  if (!props.canWrite || !deletePoolTarget.value) return
  deletingPool.value = true
  try {
    await api.deleteStoragePool(deletePoolTarget.value.id, {
      expectedVersion: props.topology.version,
      changeNote: payload.reason,
    })
    toast.success(t('site.pools.poolDeleted', { id: deletePoolTarget.value.id }))
    deletePoolOpen.value = false
    deletePoolTarget.value = null
    emit('refreshed')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.pools.poolDeleteFailed'))
  } finally {
    deletingPool.value = false
  }
}

function poolDetailItems(pool: StoragePoolSpec): DkKeyValueItem[] {
  const items: DkKeyValueItem[] = [
    { key: 'primary', label: t('site.pools.fieldPrimary'), value: pool.primary, mono: true },
  ]
  if (pool.readReplicas?.length) {
    items.push({
      key: 'replicas',
      label: t('site.pools.fieldReadReplicas'),
      value: pool.readReplicas.join(', '),
      mono: true,
    })
  }
  if (pool.standbys?.length) {
    items.push({
      key: 'standbys',
      label: t('site.pools.fieldStandbys'),
      value: pool.standbys.join(', '),
      mono: true,
    })
  }
  if (pool.coldStoreId) {
    items.push({
      key: 'cold',
      label: t('site.pools.fieldColdStore'),
      value: pool.coldStoreId,
      mono: true,
    })
  }
  if (pool.fallbackReadStoreId) {
    items.push({
      key: 'fallback',
      label: t('site.pools.fieldFallbackRead'),
      value: pool.fallbackReadStoreId,
      mono: true,
    })
  }
  return items
}

// --- Node Health & Cordon ---
const cordoningStoreId = ref<string | null>(null)
const cordonDialogOpen = ref(false)
const cordonTarget = ref<StorageNodeHealthView | null>(null)
const cordonNextState = ref(true)

function healthTone(state: string): 'success' | 'warning' | 'danger' | 'info' {
  if (state === 'healthy') return 'success'
  if (state === 'degraded') return 'warning'
  if (state === 'cordoned') return 'danger'
  return 'info'
}

function diskTone(pct = 0): 'success' | 'warning' | 'danger' {
  if (pct >= 90) return 'danger'
  if (pct >= 75) return 'warning'
  return 'success'
}

function requestToggleCordon(node: StorageNodeHealthView) {
  if (!props.canWrite) return
  cordonTarget.value = node
  cordonNextState.value = node.state !== 'cordoned' && !node.manualCordon
  cordonDialogOpen.value = true
}

async function confirmToggleCordon(payload: { reason: string }) {
  const node = cordonTarget.value
  if (!props.canWrite || !node) return
  cordoningStoreId.value = node.storeId
  const nextCordoned = cordonNextState.value
  try {
    await api.cordonStorageEndpoint(node.storeId, {
      cordoned: nextCordoned,
      changeNote: payload.reason.trim() || (nextCordoned ? 'manual cordon from console' : 'manual uncordon from console'),
    })
    toast.success(
      nextCordoned
        ? t('site.pools.nodeCordonedToast', { id: node.storeId })
        : t('site.pools.nodeUncordonedToast', { id: node.storeId }),
    )
    cordonDialogOpen.value = false
    cordonTarget.value = null
    emit('refreshed')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.pools.cordonFailed'))
  } finally {
    cordoningStoreId.value = null
  }
}

// --- Remote Control-Store Migration (High-Sec) ---
const controlDrawerOpen = ref(false)
const migratingControl = ref(false)
const probingControl = ref(false)
const controlProbeResult = ref<StorageProbeResult | null>(null)
const controlMigrationReceipt = ref<StorageControlMigrationResult | null>(null)
const controlForm = reactive({
  id: 'control_remote',
  driver: 'postgres',
  uri: '',
  path: '',
  database: 'dokidoki_control',
  username: '',
  password: '',
  tlsCa: '',
  changeNote: '',
})

function buildControlTargetEndpoint() {
  const isSqlite = controlForm.driver === 'sqlite'
  const kind: StorageKind = controlForm.driver === 'mongo' ? 'document' : 'relational'
  const locality: StorageLocality = isSqlite ? 'embedded_local' : 'network_shared'
  return {
    id: controlForm.id.trim() || 'control_remote',
    driver: controlForm.driver,
    kind,
    locality,
    uri: isSqlite ? undefined : controlForm.uri.trim(),
    path: isSqlite ? controlForm.path.trim() : undefined,
    database: isSqlite ? undefined : controlForm.database.trim() || undefined,
    username: controlForm.username.trim() || undefined,
    password: controlForm.password || undefined,
    tlsCa: controlForm.tlsCa.trim() || undefined,
  }
}

async function probeControlTarget() {
  if (!props.canWrite) return
  probingControl.value = true
  controlProbeResult.value = null
  try {
    const res = await api.probeStorageEndpoint(buildControlTargetEndpoint())
    controlProbeResult.value = res
    if (res.reachable) {
      toast.success(t('site.topology.probeReachable', { ms: res.latencyMs }))
    } else {
      toast.warning(t('site.topology.probeUnreachable'), res.error)
    }
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.topology.probeFailed'))
  } finally {
    probingControl.value = false
  }
}

async function submitControlMigration() {
  if (!props.canWrite) return
  migratingControl.value = true
  try {
    const res = await api.migrateControlStore({
      targetEndpoint: buildControlTargetEndpoint(),
      changeNote: controlForm.changeNote.trim() || undefined,
    })
    controlMigrationReceipt.value = res
    toast.success(t('site.pools.controlMigrateSuccess', { target: res.activeTarget }))
    controlDrawerOpen.value = false
    emit('refreshed')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.pools.controlMigrateFailed'))
  } finally {
    migratingControl.value = false
  }
}

// --- Master Keyring Rotation (High-Sec) ---
const rotateDialogOpen = ref(false)
const rotatingKey = ref(false)
const rotateForm = reactive({
  newKeyId: '',
  changeNote: '',
})

async function submitRotateKey() {
  if (!props.canWrite) return
  rotatingKey.value = true
  try {
    const res = await api.rotateMasterKey({
      newKeyId: rotateForm.newKeyId.trim() || undefined,
      changeNote: rotateForm.changeNote.trim() || undefined,
    })
    toast.success(
      t('site.pools.keyRotatedSuccess', {
        keyId: res.activeKeyId,
        count: res.reencryptedCount,
      }),
    )
    rotateDialogOpen.value = false
    rotateForm.newKeyId = ''
    rotateForm.changeNote = ''
    await keyringQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.pools.keyRotateFailed'))
  } finally {
    rotatingKey.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Section 1: Remote Control Plane & Master Keyring Security -->
    <DkGrid :cols="2" gap="md">
      <DkSection
        padding="lg"
        :title="t('site.pools.controlCardTitle')"
        :description="t('site.pools.controlCardDesc')"
      >
        <template #actions>
          <DkButton
            v-if="canWrite"
            variant="tonal"
            size="sm"
            icon="arrow-right-left"
            @click="controlDrawerOpen = true"
          >
            {{ t('site.pools.migrateControlBtn') }}
          </DkButton>
        </template>

        <DkStack gap="sm">
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('site.pools.activeControlBinding') }}</DkText>
            <DkText as="code" variant="mono">{{ topology.bindings.config }}</DkText>
          </DkTonalRow>
          <DkBanner
            v-if="controlMigrationReceipt"
            tone="success"
            icon="check-circle"
            :title="t('site.pools.controlReceiptTitle')"
          >
            {{
              t('site.pools.controlReceiptDesc', {
                driver: controlMigrationReceipt.activeDriver,
                namespaces: controlMigrationReceipt.migratedNamespaces,
                flags: controlMigrationReceipt.migratedFlags,
                beacon: controlMigrationReceipt.beaconPath,
              })
            }}
          </DkBanner>
        </DkStack>
      </DkSection>

      <DkSection
        padding="lg"
        :title="t('site.pools.keyringCardTitle')"
        :description="t('site.pools.keyringCardDesc')"
        :busy="keyringQ.isFetching.value"
      >
        <template #actions>
          <DkButton
            v-if="canWrite"
            variant="maintenance"
            size="sm"
            icon="key-round"
            @click="rotateDialogOpen = true"
          >
            {{ t('site.pools.rotateKeyBtn') }}
          </DkButton>
        </template>

        <DkStack v-if="keyringQ.data.value" gap="sm">
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('site.pools.activeKeyId') }}</DkText>
            <DkBadge tone="primary" size="sm">{{ keyringQ.data.value.activeKeyId }}</DkBadge>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('site.pools.loadedKeysCount') }}</DkText>
            <DkText tabular>{{ keyringQ.data.value.loadedKeyIds.join(', ') }}</DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('site.pools.encryptedNamespacesCount') }}</DkText>
            <DkText variant="body-strong" tabular>
              {{ formatNumber(keyringQ.data.value.encryptedNamespaces) }}
            </DkText>
          </DkTonalRow>
          <DkTonalRow v-if="keyringQ.data.value.lastRotatedAt">
            <DkText variant="caption" tone="muted">{{ t('site.pools.lastRotatedAt') }}</DkText>
            <DkText variant="caption" tabular>{{ formatDateTime(keyringQ.data.value.lastRotatedAt) }}</DkText>
          </DkTonalRow>
        </DkStack>
      </DkSection>
    </DkGrid>

    <!-- Section 2: Autonomous Storage Pools (Primary + Read Replicas + Cold/Fallback) -->
    <DkSection
      padding="lg"
      :title="t('site.pools.poolsSectionTitle')"
      :description="t('site.pools.poolsSectionDesc')"
    >
      <template #actions>
        <DkButton v-if="canWrite" variant="maintenance" size="sm" icon="plus" @click="openCreatePool">
          {{ t('site.pools.addPoolBtn') }}
        </DkButton>
      </template>

      <DkGrid v-if="pools.length > 0" :cols="2" gap="md">
        <DkSection v-for="pool in pools" :key="pool.id" padding="md">
          <template #header>
            <DkStack direction="row" align="center" gap="xs">
              <DkIcon name="layers" :size="16" />
              <DkText as="code" variant="mono">{{ pool.id }}</DkText>
            </DkStack>
          </template>
          <template #actions>
            <DkBadge tone="primary" size="sm">{{ te(null, pool.kind) }}</DkBadge>
          </template>

          <DkKeyValue :items="poolDetailItems(pool)" />

          <template v-if="canWrite" #footer>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditPool(pool)">
              {{ t('site.common.edit') }}
            </DkButton>
            <DkButton variant="text" size="sm" icon="trash" @click="openDeletePool(pool)">
              {{ t('site.common.delete') }}
            </DkButton>
          </template>
        </DkSection>
      </DkGrid>

      <DkEmptyState
        v-else
        icon="layers"
        :title="t('site.pools.emptyPoolsTitle')"
        :description="t('site.pools.emptyPoolsDesc')"
      />
    </DkSection>

    <!-- Section 3: Live Node Health, EWMA Latency & Cordon Controls -->
    <DkSection
      padding="lg"
      :title="t('site.pools.healthSectionTitle')"
      :description="t('site.pools.healthSectionDesc')"
    >
      <DkGrid v-if="nodeHealth.length > 0" :cols="2" gap="md">
        <DkSection v-for="node in nodeHealth" :key="node.storeId" padding="md">
          <template #header>
            <DkStack direction="row" align="center" gap="xs">
              <DkIcon name="hard-drive" :size="16" />
              <DkText as="code" variant="mono">{{ node.storeId }}</DkText>
            </DkStack>
          </template>
          <template #actions>
            <DkBadge tone="neutral" size="sm">{{ te(null, node.driver) }}</DkBadge>
            <DkBadge :tone="healthTone(node.state)" size="sm">
              {{ t(`site.pools.healthState.${node.state}`) }}
            </DkBadge>
          </template>

          <DkStack gap="sm">
            <DkGrid :cols="3" gap="sm">
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('site.pools.ewmaLatency') }}</DkText>
                <DkText variant="body-strong" tabular>{{ node.ewmaLatencyMs.toFixed(1) }} ms</DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('site.pools.errorRate') }}</DkText>
                <DkText variant="body-strong" tabular>{{ (node.errorRate * 100).toFixed(2) }}%</DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('site.pools.totalCalls') }}</DkText>
                <DkText variant="body-strong" tabular>{{ formatNumber(node.totalCalls) }}</DkText>
              </DkTonalRow>
            </DkGrid>

            <DkMeter
              v-if="typeof node.diskUsedPct === 'number' && node.diskUsedPct > 0"
              :value="node.diskUsedPct"
              :max="100"
              :tone="diskTone(node.diskUsedPct)"
              :label="t('site.pools.diskUsageLabel')"
              :value-text="`${node.diskUsedPct.toFixed(1)}%`"
            />

            <DkText v-if="node.lastError" variant="caption" tone="danger">
              {{ node.lastError }}
            </DkText>
          </DkStack>

          <template v-if="canWrite" #footer>
            <DkButton
              :variant="node.state === 'cordoned' || node.manualCordon ? 'filled' : 'tonal'"
              size="sm"
              :icon="node.state === 'cordoned' || node.manualCordon ? 'check-circle' : 'shield-alert'"
              :loading="cordoningStoreId === node.storeId"
              @click="requestToggleCordon(node)"
            >
              {{
                node.state === 'cordoned' || node.manualCordon
                  ? t('site.pools.uncordonBtn')
                  : t('site.pools.cordonBtn')
              }}
            </DkButton>
          </template>
        </DkSection>
      </DkGrid>

      <DkEmptyState v-else icon="activity" :title="t('site.pools.emptyHealthTitle')" />
    </DkSection>

    <!-- Upsert Pool Drawer -->
    <DkDrawer
      v-model:open="poolDrawerOpen"
      :title="editingPool ? t('site.pools.editPoolTitle', { id: poolForm.id }) : t('site.pools.addPoolBtn')"
      width="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="poolForm.id"
          :label="t('site.pools.fieldPoolId')"
          :disabled="editingPool"
          placeholder="main_db_pool"
          required
        />
        <DkSelect v-model="poolForm.kind" :label="t('site.topology.fieldKind')" :options="kindOptions" />
        <DkSelect
          v-model="poolForm.primary"
          :label="t('site.pools.fieldPrimary')"
          :options="compatibleStores(poolForm.kind)"
          :placeholder="t('site.topology.selectStorePlaceholder')"
        />
        <DkStack gap="xs">
          <DkText variant="caption" tone="muted">{{ t('site.pools.fieldReadReplicas') }}</DkText>
          <DkStack direction="row" gap="xs" wrap>
            <DkButton
              v-for="opt in compatibleStores(poolForm.kind).filter(o => o.value !== poolForm.primary)"
              :key="`rr-${opt.value}`"
              size="sm"
              :variant="poolListHas('readReplicasCsv', opt.value) ? 'filled' : 'tonal'"
              :icon="poolListHas('readReplicasCsv', opt.value) ? 'check' : 'plus'"
              @click="togglePoolListMember('readReplicasCsv', opt.value)"
            >
              {{ opt.label }}
            </DkButton>
          </DkStack>
          <DkField
            v-model="poolForm.readReplicasCsv"
            :label="t('site.pools.fieldReadReplicasCsv')"
            placeholder="pg_replica_1, pg_replica_2"
          />
        </DkStack>
        <DkStack gap="xs">
          <DkText variant="caption" tone="muted">{{ t('site.pools.fieldStandbys') }}</DkText>
          <DkStack direction="row" gap="xs" wrap>
            <DkButton
              v-for="opt in compatibleStores(poolForm.kind).filter(o => o.value !== poolForm.primary)"
              :key="`sb-${opt.value}`"
              size="sm"
              :variant="poolListHas('standbysCsv', opt.value) ? 'filled' : 'tonal'"
              :icon="poolListHas('standbysCsv', opt.value) ? 'check' : 'plus'"
              @click="togglePoolListMember('standbysCsv', opt.value)"
            >
              {{ opt.label }}
            </DkButton>
          </DkStack>
          <DkField
            v-model="poolForm.standbysCsv"
            :label="t('site.pools.fieldStandbysCsv')"
            placeholder="pg_standby_1"
          />
        </DkStack>
        <DkSelect
          v-if="poolForm.kind === 'blob'"
          v-model="poolForm.coldStoreId"
          :label="t('site.pools.fieldColdStore')"
          :options="[{ label: t('site.topology.unassigned'), value: '' }, ...compatibleStores('blob')]"
        />
        <DkSelect
          v-if="poolForm.kind === 'blob'"
          v-model="poolForm.fallbackReadStoreId"
          :label="t('site.pools.fieldFallbackRead')"
          :options="[{ label: t('site.topology.unassigned'), value: '' }, ...compatibleStores('blob')]"
        />
        <DkField v-model="poolForm.changeNote" :label="t('site.common.auditReason')" :maxlength="300" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="poolDrawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="savingPool"
          :disabled="!poolForm.id.trim() || !poolForm.primary"
          @click="savePool"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Delete Pool Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deletePoolOpen"
      :title="t('site.pools.deletePoolTitle')"
      :impact-summary="deletePoolTarget ? t('site.pools.deletePoolImpact', { id: deletePoolTarget.id }) : undefined"
      :confirm-label="t('site.common.delete')"
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :loading="deletingPool"
      @confirm="confirmDeletePool"
    />

    <!-- Remote Control-Store Migration Drawer (High-Sec) -->
    <DkDrawer
      v-model:open="controlDrawerOpen"
      :title="t('site.pools.migrateControlTitle')"
      width="md"
    >
      <DkStack gap="md">
        <DkBanner tone="warning" icon="shield-alert">
          {{ t('site.pools.migrateControlBanner') }}
        </DkBanner>
        <DkField v-model="controlForm.id" :label="t('site.topology.fieldStoreId')" placeholder="control_remote" />
        <DkSelect v-model="controlForm.driver" :label="t('site.topology.fieldDriver')" :options="controlDrivers" />
        <DkField
          v-if="controlForm.driver === 'sqlite'"
          v-model="controlForm.path"
          :label="t('site.topology.fieldPath')"
          placeholder="/data/control.db"
        />
        <template v-else>
          <DkField
            v-model="controlForm.uri"
            :label="t('site.topology.fieldUri')"
            placeholder="postgres://dokidoki:pass@postgres:5432/dokidoki_control?sslmode=disable"
          />
          <DkField v-model="controlForm.database" :label="t('site.topology.fieldDatabase')" />
          <DkGrid :cols="2" gap="md">
            <DkField v-model="controlForm.username" :label="t('site.topology.fieldUsername')" />
            <DkField v-model="controlForm.password" type="password" :label="t('site.topology.fieldPassword')" />
          </DkGrid>
          <DkField v-model="controlForm.tlsCa" type="textarea" :rows="2" :label="t('site.topology.tlsCa')" />
        </template>
        <DkField v-model="controlForm.changeNote" :label="t('site.common.auditReason')" :maxlength="300" />
        <DkBanner
          v-if="controlProbeResult"
          :tone="controlProbeResult.reachable ? 'success' : 'danger'"
          :title="controlProbeResult.reachable ? t('site.topology.probeOk') : t('site.topology.probeFail')"
        >
          {{ controlProbeResult.driver }} · {{ controlProbeResult.latencyMs }} ms
          <template v-if="controlProbeResult.hint"> — {{ controlProbeResult.hint }}</template>
          <template v-else-if="controlProbeResult.error"> — {{ controlProbeResult.error }}</template>
        </DkBanner>
      </DkStack>
      <template #footer>
        <DkButton
          variant="tonal"
          icon="activity"
          :loading="probingControl"
          :disabled="controlForm.driver === 'sqlite' ? !controlForm.path.trim() : !controlForm.uri.trim()"
          @click="probeControlTarget"
        >
          {{ t('site.topology.probeConnectivity') }}
        </DkButton>
        <DkButton variant="text" @click="controlDrawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="warning"
          icon="arrow-right-left"
          :loading="migratingControl"
          :disabled="controlForm.driver === 'sqlite' ? !controlForm.path.trim() : !controlForm.uri.trim()"
          @click="submitControlMigration"
        >
          {{ t('site.pools.migrateControlConfirmBtn') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Cordon / Uncordon Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="cordonDialogOpen"
      :title="cordonNextState ? t('site.pools.cordonConfirmTitle') : t('site.pools.uncordonConfirmTitle')"
      :impact-summary="
        cordonTarget
          ? (cordonNextState
              ? t('site.pools.cordonConfirmImpact', { id: cordonTarget.storeId })
              : t('site.pools.uncordonConfirmImpact', { id: cordonTarget.storeId }))
          : undefined
      "
      :confirm-label="cordonNextState ? t('site.pools.cordonBtn') : t('site.pools.uncordonBtn')"
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :require-reason="cordonNextState"
      :loading="Boolean(cordoningStoreId)"
      @confirm="confirmToggleCordon"
    />

    <!-- Rotate Master Key Dialog (High-Sec) -->
    <DkDialog v-model:open="rotateDialogOpen" :title="t('site.pools.rotateKeyTitle')" size="md">
      <DkStack gap="md">
        <DkBanner tone="info" icon="key-round">
          {{ t('site.pools.rotateKeyBanner') }}
        </DkBanner>
        <DkField
          v-model="rotateForm.newKeyId"
          :label="t('site.pools.fieldNewKeyId')"
          placeholder="k2026_q4 (optional)"
        />
        <DkField v-model="rotateForm.changeNote" :label="t('site.common.auditReason')" :maxlength="300" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="rotateDialogOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="maintenance" icon="key-round" :loading="rotatingKey" @click="submitRotateKey">
          {{ t('site.pools.rotateKeyBtn') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkStack>
</template>
