<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSelect,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import {
  STORAGE_BINDING_ROLES,
  type MigrationScopeKind,
  type StorageBindings,
  type StorageEndpointInput,
  type StorageKind,
  type StorageLocality,
  type StorageMigrationStatus,
  type StorageProbeResult,
  type StorageStoreSummary,
} from '../../types/site.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const activeTab = ref('bindings')

const topologyQ = useQuery({
  queryKey: ['site', 'topology'],
  queryFn: ({ signal }) => api.getStorageTopology(signal),
})

const migrationsQ = useQuery({
  queryKey: ['site', 'topology', 'migrations'],
  queryFn: ({ signal }) => api.listStorageMigrations({ limit: 50 }, signal),
})

const topology = computed(() => topologyQ.data.value?.topology ?? null)
const cluster = computed(() => topologyQ.data.value?.cluster ?? null)
const stores = computed<StorageStoreSummary[]>(() => topology.value?.stores ?? [])
const slots = computed(() => topology.value?.slots ?? [])
const clusterMode = computed(() => topology.value?.clusterMode ?? 'single_node')

const tabs = computed<DkTabItem[]>(() => [
  { id: 'bindings', label: t('site.topology.tabBindings'), icon: 'layers' },
  { id: 'stores', label: t('site.topology.tabStores'), icon: 'hard-drive', badge: stores.value.length },
  {
    id: 'migrations',
    label: t('site.topology.tabMigrations'),
    icon: 'refresh',
    badge: (migrationsQ.data.value ?? []).length,
  },
])

// --- Bindings editor state ---
const bindingDraft = reactive<Record<string, string>>({
  config: '',
  audit: '',
  jobs: '',
  blob: '',
  cache: '',
  pubsub: '',
  search: '',
  default: '',
})
const groupsOverridesJson = ref('{}')
const extensionsOverridesJson = ref('{}')
const domainBlobsJson = ref('{}')
const domainSearchJson = ref('{}')
const forceNonEmpty = ref(false)
const bindingsChangeNote = ref('')
const savingBindings = ref(false)

watch(
  topology,
  (topo) => {
    if (!topo) return
    for (const role of STORAGE_BINDING_ROLES) {
      bindingDraft[role] = topo.bindings[role] ?? ''
    }
    groupsOverridesJson.value = JSON.stringify(topo.bindings.groups ?? {}, null, 2)
    extensionsOverridesJson.value = JSON.stringify(topo.bindings.extensions ?? {}, null, 2)
    domainBlobsJson.value = JSON.stringify(topo.bindings.domainBlobs ?? {}, null, 2)
    domainSearchJson.value = JSON.stringify(topo.bindings.domainSearch ?? {}, null, 2)
  },
  { immediate: true },
)

const storeSelectOptions = computed<DkSelectOption[]>(() =>
  stores.value.map(s => ({
    label: `${s.id} (${s.driver} · ${s.kind})`,
    value: s.id,
  })),
)

function parseStringMap(raw: string): Record<string, string> | undefined {
  const trimmed = raw.trim()
  if (!trimmed || trimmed === '{}') return undefined
  const parsed = JSON.parse(trimmed) as Record<string, unknown>
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(parsed)) {
    if (typeof v === 'string' && v.trim()) {
      out[k] = v.trim()
    }
  }
  return Object.keys(out).length > 0 ? out : undefined
}

async function saveBindings() {
  if (!topology.value) return
  savingBindings.value = true
  try {
    const bindings: StorageBindings = {
      config: bindingDraft.config || topology.value.bindings.config,
      audit: bindingDraft.audit || undefined,
      jobs: bindingDraft.jobs || undefined,
      blob: bindingDraft.blob || undefined,
      cache: bindingDraft.cache || undefined,
      pubsub: bindingDraft.pubsub || undefined,
      search: bindingDraft.search || undefined,
      default: bindingDraft.default || undefined,
      groups: parseStringMap(groupsOverridesJson.value),
      extensions: parseStringMap(extensionsOverridesJson.value),
      domainBlobs: parseStringMap(domainBlobsJson.value),
      domainSearch: parseStringMap(domainSearchJson.value),
    }
    await api.updateStorageBindings({
      bindings,
      forceNonEmpty: forceNonEmpty.value || undefined,
      expectedVersion: topology.value.version,
      changeNote: bindingsChangeNote.value.trim() || undefined,
    })
    toast.success(t('site.topology.bindingsSaved'))
    bindingsChangeNote.value = ''
    await topologyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.bindingsSaveFailed'))
  } finally {
    savingBindings.value = false
  }
}

// --- Store editor drawer + live connectivity probe ---
const storeDrawerOpen = ref(false)
const storeEditingExisting = ref(false)
const storeForm = reactive({
  id: '',
  driver: 'sqlite',
  kind: 'relational' as StorageKind,
  locality: 'embedded_local' as StorageLocality,
  uri: '',
  path: '',
  database: '',
  username: '',
  password: '',
  tlsCa: '',
  tlsCert: '',
  tlsKey: '',
  maxPoolSize: '',
  timeout: '',
  optionsJson: '{}',
  changeNote: '',
})
const probingStore = ref(false)
const savingStore = ref(false)
const probeResult = ref<StorageProbeResult | null>(null)

const driverOptions: readonly DkSelectOption[] = [
  { label: 'SQLite (sqlite)', value: 'sqlite' },
  { label: 'PostgreSQL (postgres)', value: 'postgres' },
  { label: 'MongoDB (mongo)', value: 'mongo' },
  { label: 'Local Filesystem (local_fs)', value: 'local_fs' },
  { label: 'S3 / Object Storage (s3)', value: 's3' },
  { label: 'Redis (redis)', value: 'redis' },
  { label: 'NATS (nats)', value: 'nats' },
  { label: 'Meilisearch / OpenSearch (meilisearch)', value: 'meilisearch' },
]

const kindOptions: readonly DkSelectOption[] = [
  { label: 'relational', value: 'relational' },
  { label: 'document', value: 'document' },
  { label: 'blob', value: 'blob' },
  { label: 'ephemeral', value: 'ephemeral' },
  { label: 'search', value: 'search' },
]

const localityOptions: readonly DkSelectOption[] = [
  { label: 'embedded_local', value: 'embedded_local' },
  { label: 'network_shared', value: 'network_shared' },
]

function openCreateStore() {
  storeEditingExisting.value = false
  storeForm.id = ''
  storeForm.driver = 'postgres'
  storeForm.kind = 'relational'
  storeForm.locality = 'network_shared'
  storeForm.uri = ''
  storeForm.path = ''
  storeForm.database = ''
  storeForm.username = ''
  storeForm.password = ''
  storeForm.tlsCa = ''
  storeForm.tlsCert = ''
  storeForm.tlsKey = ''
  storeForm.maxPoolSize = ''
  storeForm.timeout = '5s'
  storeForm.optionsJson = '{}'
  storeForm.changeNote = ''
  probeResult.value = null
  storeDrawerOpen.value = true
}

function openEditStore(store: StorageStoreSummary) {
  storeEditingExisting.value = true
  storeForm.id = store.id
  storeForm.driver = store.driver
  storeForm.kind = store.kind
  storeForm.locality = store.locality
  storeForm.uri = store.target ?? ''
  storeForm.path = ''
  storeForm.database = store.database ?? ''
  storeForm.username = ''
  storeForm.password = ''
  storeForm.tlsCa = ''
  storeForm.tlsCert = ''
  storeForm.tlsKey = ''
  storeForm.maxPoolSize = store.maxPoolSize ? String(store.maxPoolSize) : ''
  storeForm.timeout = store.timeout ?? ''
  storeForm.optionsJson = JSON.stringify(store.options ?? {}, null, 2)
  storeForm.changeNote = ''
  probeResult.value = null
  storeDrawerOpen.value = true
}

function buildEndpointPayload(): StorageEndpointInput {
  const options = parseStringMap(storeForm.optionsJson)
  const poolSize = storeForm.maxPoolSize.trim() ? Number.parseInt(storeForm.maxPoolSize, 10) : undefined
  return {
    id: storeForm.id.trim() || undefined,
    driver: storeForm.driver,
    kind: storeForm.kind,
    locality: storeForm.locality,
    uri: storeForm.uri.trim() || undefined,
    path: storeForm.path.trim() || undefined,
    database: storeForm.database.trim() || undefined,
    username: storeForm.username.trim() || undefined,
    password: storeForm.password || undefined,
    tlsCa: storeForm.tlsCa.trim() || undefined,
    tlsCert: storeForm.tlsCert.trim() || undefined,
    tlsKey: storeForm.tlsKey.trim() || undefined,
    maxPoolSize: Number.isFinite(poolSize) ? poolSize : undefined,
    timeout: storeForm.timeout.trim() || undefined,
    options,
  }
}

async function runProbeEndpoint() {
  probingStore.value = true
  probeResult.value = null
  try {
    const res = await api.probeStorageEndpoint(buildEndpointPayload())
    probeResult.value = res
    if (res.reachable) {
      toast.success(t('site.topology.probeReachable', { ms: res.latencyMs }))
    } else {
      toast.warning(t('site.topology.probeUnreachable'), res.error)
    }
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.probeFailed'))
  } finally {
    probingStore.value = false
  }
}

async function saveStore() {
  const storeId = storeForm.id.trim()
  if (!storeId) {
    toast.warning(t('site.topology.storeIdRequired'))
    return
  }
  savingStore.value = true
  try {
    await api.upsertStorageEndpoint(storeId, {
      endpoint: buildEndpointPayload(),
      expectedVersion: topology.value?.version,
      changeNote: storeForm.changeNote.trim() || undefined,
    })
    toast.success(t('site.topology.storeSaved', { storeId }))
    storeDrawerOpen.value = false
    await topologyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.storeSaveFailed'))
  } finally {
    savingStore.value = false
  }
}

// --- Delete store danger dialog ---
const deleteStoreOpen = ref(false)
const deleteStoreTarget = ref<StorageStoreSummary | null>(null)
const deletingStore = ref(false)

function openDeleteStore(store: StorageStoreSummary) {
  deleteStoreTarget.value = store
  deleteStoreOpen.value = true
}

async function confirmDeleteStore(payload: { reason: string }) {
  if (!deleteStoreTarget.value) return
  deletingStore.value = true
  try {
    await api.deleteStorageEndpoint(deleteStoreTarget.value.id, {
      expectedVersion: topology.value?.version,
      changeNote: payload.reason,
    })
    toast.success(t('site.topology.storeDeleted', { storeId: deleteStoreTarget.value.id }))
    deleteStoreOpen.value = false
    deleteStoreTarget.value = null
    await topologyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.storeDeleteFailed'))
  } finally {
    deletingStore.value = false
  }
}

// --- Migrations start + live detail polling ---
const startMigrationOpen = ref(false)
const migrationForm = reactive({
  scopeKind: 'role' as MigrationScopeKind,
  target: 'default',
  targetStoreId: '',
  copyOnly: false,
})
const startingMigration = ref(false)
const inspectedMigrationId = ref<string | null>(null)
const inspectedMigration = ref<StorageMigrationStatus | null>(null)
let pollTimer: ReturnType<typeof setInterval> | null = null

const ACTIVE_MIGRATION_STATES = new Set([
  'pending',
  'preparing',
  'copying',
  'freezing',
  'verifying',
  'cutting_over',
])

function stopMigrationPoll() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

async function refreshInspectedMigration(id: string) {
  try {
    const status = await api.getStorageMigration(id)
    inspectedMigration.value = status
    if (!ACTIVE_MIGRATION_STATES.has(status.state)) {
      stopMigrationPoll()
      await Promise.all([migrationsQ.refetch(), topologyQ.refetch()])
    }
  } catch (err) {
    stopMigrationPoll()
    reportApiErrorToast(err, t('site.topology.migrationPollFailed'))
  }
}

function inspectMigration(mig: StorageMigrationStatus) {
  inspectedMigrationId.value = mig.id
  inspectedMigration.value = mig
  stopMigrationPoll()
  void refreshInspectedMigration(mig.id)
  if (ACTIVE_MIGRATION_STATES.has(mig.state)) {
    pollTimer = setInterval(() => {
      if (inspectedMigrationId.value) {
        void refreshInspectedMigration(inspectedMigrationId.value)
      }
    }, 2000)
  }
}

onBeforeUnmount(() => {
  stopMigrationPoll()
})

async function submitStartMigration() {
  if (!migrationForm.target.trim() || !migrationForm.targetStoreId) return
  startingMigration.value = true
  try {
    const created = await api.startStorageMigration({
      scopeKind: migrationForm.scopeKind,
      target: migrationForm.target.trim(),
      targetStoreId: migrationForm.targetStoreId,
      copyOnly: migrationForm.copyOnly,
    })
    toast.success(t('site.topology.migrationStarted', { id: created.id }))
    startMigrationOpen.value = false
    await migrationsQ.refetch()
    inspectMigration(created)
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.migrationStartFailed'))
  } finally {
    startingMigration.value = false
  }
}

function migrationTone(state: string): 'success' | 'danger' | 'warning' | 'info' {
  if (state === 'completed') return 'success'
  if (state === 'failed') return 'danger'
  if (state === 'freezing' || state === 'cutting_over') return 'warning'
  return 'info'
}

const migrationColumns = computed<DkTableColumn<StorageMigrationStatus>[]>(() => [
  { key: 'id', label: t('site.topology.colMigId'), width: '160px' },
  { key: 'scopeKind', label: t('site.topology.colScope'), width: '140px' },
  { key: 'sourceStoreId', label: t('site.topology.colFlow'), minWidth: '180px' },
  { key: 'state', label: t('site.topology.colState'), width: '130px' },
  { key: 'copiedDocuments', label: t('site.topology.colProgress'), width: '160px' },
  { key: 'startedAt', label: t('site.topology.colStartedAt'), width: '160px' },
])

const scopeKindOptions: readonly DkSelectOption[] = [
  { label: 'role', value: 'role' },
  { label: 'group', value: 'group' },
  { label: 'extension', value: 'extension' },
]
</script>

<template>
  <div class="dk-site-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('site.topology.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('site.topology.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkButton
          variant="tonal"
          size="sm"
          icon="refresh"
          :loading="topologyQ.isFetching.value || migrationsQ.isFetching.value"
          @click="() => { void topologyQ.refetch(); void migrationsQ.refetch() }"
        >
          {{ t('site.common.refresh') }}
        </DkButton>
        <DkButton variant="tonal" size="sm" icon="plus" @click="openCreateStore">
          {{ t('site.topology.addStore') }}
        </DkButton>
        <DkButton
          variant="filled"
          size="sm"
          icon="zap"
          :disabled="clusterMode === 'stateless_ha'"
          @click="startMigrationOpen = true"
        >
          {{ t('site.topology.startMigration') }}
        </DkButton>
      </div>
    </header>

    <div class="dk-kpi-grid">
      <DkStatCard
        :label="t('site.topology.statClusterMode')"
        :value="clusterMode"
        icon="server"
        :tone="clusterMode === 'stateless_ha' ? 'primary' : 'default'"
      />
      <DkStatCard
        :label="t('site.topology.statStoreCount')"
        :value="formatNumber(stores.length)"
        icon="hard-drive"
      />
      <DkStatCard
        :label="t('site.topology.statTopologyVersion')"
        :value="`v${topology?.version ?? 0}`"
        icon="layers"
      />
      <DkStatCard
        :label="t('site.topology.statAppliedSeq')"
        :value="formatNumber(cluster?.appliedSeq ?? 0)"
        icon="activity"
        :tone="cluster?.restartRequired ? 'warning' : 'success'"
        :hint="cluster?.driver ? `${cluster.storeId} (${cluster.driver})` : undefined"
      />
    </div>

    <DkTabs v-model="activeTab" :items="tabs" />

    <!-- Tab 1: 8-Role Bindings Matrix & Overrides -->
    <template v-if="activeTab === 'bindings'">
      <DkElevatedCard padding="lg">
        <div class="dk-section-head">
          <div>
            <h2 class="dk-section-title">{{ t('site.topology.rolesMatrixTitle') }}</h2>
            <p class="dk-section-desc">{{ t('site.topology.rolesMatrixDesc') }}</p>
          </div>
          <DkBadge v-if="clusterMode === 'stateless_ha'" tone="warning" icon="shield-alert">
            {{ t('site.topology.haNoLocalBadge') }}
          </DkBadge>
        </div>

        <div class="dk-role-grid">
          <div v-for="role in STORAGE_BINDING_ROLES" :key="role" class="dk-role-card">
            <div class="dk-role-card__top">
              <code class="dk-code">{{ role }}</code>
              <DkBadge v-if="role === 'config'" tone="primary" size="sm">
                {{ t('site.topology.requiredRole') }}
              </DkBadge>
            </div>
            <DkSelect
              :model-value="bindingDraft[role]"
              :options="storeSelectOptions"
              :placeholder="t('site.topology.unassigned')"
              @update:model-value="v => { bindingDraft[role] = v }"
            />
          </div>
        </div>

        <div class="dk-overrides-grid">
          <DkField
            v-model="groupsOverridesJson"
            type="textarea"
            :rows="4"
            :label="t('site.topology.groupOverridesLabel')"
          />
          <DkField
            v-model="extensionsOverridesJson"
            type="textarea"
            :rows="4"
            :label="t('site.topology.extensionOverridesLabel')"
          />
          <DkField
            v-model="domainBlobsJson"
            type="textarea"
            :rows="3"
            :label="t('site.topology.domainBlobsLabel')"
          />
          <DkField
            v-model="domainSearchJson"
            type="textarea"
            :rows="3"
            :label="t('site.topology.domainSearchLabel')"
          />
        </div>

        <div class="dk-save-panel">
          <div class="dk-save-panel__inputs">
            <DkField
              v-model="bindingsChangeNote"
              :label="t('site.common.auditReason')"
              :placeholder="t('site.topology.bindingsNotePlaceholder')"
              :maxlength="300"
            />
            <DkSwitch
              v-model="forceNonEmpty"
              :label="t('site.topology.forceNonEmptyLabel')"
            />
          </div>
          <DkButton variant="filled" icon="check" :loading="savingBindings" @click="saveBindings">
            {{ t('site.topology.saveBindings') }}
          </DkButton>
        </div>
      </DkElevatedCard>

      <!-- Active Slot Generations -->
      <DkElevatedCard v-if="slots.length > 0" padding="lg">
        <h2 class="dk-section-title">{{ t('site.topology.liveSlotsTitle') }}</h2>
        <div class="dk-stack-sm">
          <DkTonalRow v-for="slot in slots" :key="`${slot.slot}:${slot.scope ?? ''}`">
            <div class="dk-slot-info">
              <span class="dk-code">{{ slot.slot }}<template v-if="slot.scope"> · {{ slot.scope }}</template></span>
              <span class="dk-muted">{{ slot.storeId }} ({{ slot.driver }})</span>
            </div>
            <div class="dk-slot-badges">
              <DkBadge tone="primary" size="sm">gen {{ slot.activeGeneration }}</DkBadge>
              <DkBadge
                v-if="slot.drainingGenerations > 0"
                tone="warning"
                size="sm"
              >
                draining {{ slot.drainingGenerations }}
              </DkBadge>
              <DkBadge v-if="slot.lastSwapError" tone="danger" size="sm">
                {{ slot.lastSwapError }}
              </DkBadge>
            </div>
          </DkTonalRow>
        </div>
      </DkElevatedCard>
    </template>

    <!-- Tab 2: Physical Stores -->
    <template v-else-if="activeTab === 'stores'">
      <div class="dk-store-grid">
        <DkElevatedCard v-for="store in stores" :key="store.id" padding="md" class="dk-store-card">
          <div class="dk-store-card__head">
            <div class="dk-store-card__id">
              <DkIcon name="database" :size="16" />
              <span class="dk-code">{{ store.id }}</span>
            </div>
            <div class="dk-store-card__badges">
              <DkBadge tone="primary" size="sm">{{ store.driver }}</DkBadge>
              <DkBadge tone="neutral" size="sm">{{ store.kind }}</DkBadge>
              <DkBadge
                :tone="store.locality === 'embedded_local' ? 'warning' : 'success'"
                size="sm"
              >
                {{ store.locality }}
              </DkBadge>
            </div>
          </div>

          <div class="dk-store-card__details">
            <div v-if="store.target" class="dk-kv">
              <span class="dk-muted">{{ t('site.topology.fieldTarget') }}</span>
              <code class="dk-code-sm">{{ store.target }}</code>
            </div>
            <div v-if="store.database" class="dk-kv">
              <span class="dk-muted">{{ t('site.topology.fieldDatabase') }}</span>
              <code class="dk-code-sm">{{ store.database }}</code>
            </div>
            <div class="dk-kv">
              <span class="dk-muted">{{ t('site.topology.fieldUsedBy') }}</span>
              <span>{{ store.usedBy?.length ? store.usedBy.join(', ') : t('site.topology.unused') }}</span>
            </div>
          </div>

          <div class="dk-store-card__actions">
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditStore(store)">
              {{ t('site.common.edit') }}
            </DkButton>
            <DkButton
              variant="text"
              size="sm"
              icon="trash"
              :disabled="Boolean(store.usedBy && store.usedBy.length > 0)"
              @click="openDeleteStore(store)"
            >
              {{ t('site.common.delete') }}
            </DkButton>
          </div>
        </DkElevatedCard>
      </div>

      <DkElevatedCard v-if="!topologyQ.isLoading.value && stores.length === 0" padding="lg">
        <DkEmptyState icon="hard-drive" :title="t('site.topology.noStores')" />
      </DkElevatedCard>
    </template>

    <!-- Tab 3: Cross-Engine Migrations -->
    <template v-else>
      <DkTonalRow v-if="clusterMode === 'stateless_ha'">
        <div class="dk-slot-info">
          <span class="dk-strong">{{ t('site.topology.migrationHaBlockedTitle') }}</span>
          <span class="dk-muted">{{ t('site.topology.migrationHaBlockedDesc') }}</span>
        </div>
        <DkBadge tone="warning" icon="shield-alert">stateless_ha</DkBadge>
      </DkTonalRow>

      <!-- Live inspected migration progress card -->
      <DkElevatedCard v-if="inspectedMigration" padding="lg">
        <div class="dk-section-head">
          <div class="dk-store-card__id">
            <DkIcon name="activity" :size="17" />
            <h2 class="dk-section-title">
              {{ t('site.topology.liveMigrationTitle', { id: inspectedMigration.id }) }}
            </h2>
            <DkBadge :tone="migrationTone(inspectedMigration.state)">
              {{ inspectedMigration.state }}
            </DkBadge>
            <DkBadge v-if="inspectedMigration.copyOnly" tone="info" size="sm">copyOnly</DkBadge>
          </div>
          <DkButton
            variant="tonal"
            size="sm"
            icon="refresh"
            @click="refreshInspectedMigration(inspectedMigration.id)"
          >
            {{ t('site.common.refresh') }}
          </DkButton>
        </div>

        <div class="dk-mig-grid">
          <DkTonalRow>
            <span class="dk-muted">{{ t('site.topology.colScope') }}</span>
            <code class="dk-code">{{ inspectedMigration.scopeKind }}:{{ inspectedMigration.target }}</code>
          </DkTonalRow>
          <DkTonalRow>
            <span class="dk-muted">{{ t('site.topology.colFlow') }}</span>
            <code class="dk-code">{{ inspectedMigration.sourceStoreId }} → {{ inspectedMigration.targetStoreId }}</code>
          </DkTonalRow>
          <DkTonalRow>
            <span class="dk-muted">{{ t('site.topology.colCollections') }}</span>
            <span class="dk-tabular dk-strong">
              {{ inspectedMigration.completedCollections }} / {{ inspectedMigration.totalCollections }}
            </span>
          </DkTonalRow>
          <DkTonalRow>
            <span class="dk-muted">{{ t('site.topology.colCopiedDocs') }}</span>
            <span class="dk-tabular dk-strong">{{ formatNumber(inspectedMigration.copiedDocuments) }}</span>
          </DkTonalRow>
        </div>

        <DkTonalRow v-if="inspectedMigration.verifiedChecksum" class="dk-mt-sm">
          <span class="dk-muted">SHA-256</span>
          <code class="dk-code-sm">{{ inspectedMigration.verifiedChecksum }}</code>
        </DkTonalRow>

        <DkTonalRow v-if="inspectedMigration.error" class="dk-mt-sm">
          <span class="dk-muted">{{ t('site.common.error') }}</span>
          <DkBadge tone="danger">{{ inspectedMigration.error }}</DkBadge>
        </DkTonalRow>
      </DkElevatedCard>

      <DkDataTable
        :rows="[...(migrationsQ.data.value ?? [])]"
        :columns="migrationColumns"
        row-key="id"
        :active-key="inspectedMigrationId"
        :loading="migrationsQ.isFetching.value"
        :empty-title="t('site.topology.noMigrations')"
        :row-action-label="t('site.common.inspect')"
        @row-click="inspectMigration"
      >
        <template #cell-scopeKind="{ row }">
          <code class="dk-code-sm">{{ row.scopeKind }}:{{ row.target }}</code>
        </template>
        <template #cell-sourceStoreId="{ row }">
          <span class="dk-code-sm">{{ row.sourceStoreId }} → {{ row.targetStoreId }}</span>
        </template>
        <template #cell-state="{ row }">
          <DkBadge :tone="migrationTone(row.state)" size="sm">{{ row.state }}</DkBadge>
        </template>
        <template #cell-copiedDocuments="{ row }">
          <span class="dk-tabular">
            {{ row.completedCollections }}/{{ row.totalCollections }} ({{ formatNumber(row.copiedDocuments) }})
          </span>
        </template>
        <template #cell-startedAt="{ row }">
          <span class="dk-tabular">{{ formatDateTime(row.startedAt) }}</span>
        </template>
      </DkDataTable>
    </template>

    <!-- Upsert Store Drawer with Live Connectivity Probe -->
    <DkDrawer
      v-model:open="storeDrawerOpen"
      :title="storeEditingExisting ? t('site.topology.editStoreTitle', { id: storeForm.id }) : t('site.topology.addStore')"
      width="lg"
    >
      <div class="dk-form-stack">
        <DkField
          v-model="storeForm.id"
          :label="t('site.topology.fieldStoreId')"
          :disabled="storeEditingExisting"
          placeholder="pg_primary"
          :required="true"
        />

        <div class="dk-form-row">
          <DkSelect v-model="storeForm.driver" :label="t('site.topology.fieldDriver')" :options="driverOptions" />
          <DkSelect v-model="storeForm.kind" :label="t('site.topology.fieldKind')" :options="kindOptions" />
          <DkSelect v-model="storeForm.locality" :label="t('site.topology.fieldLocality')" :options="localityOptions" />
        </div>

        <DkField v-model="storeForm.uri" :label="t('site.topology.fieldUri')" placeholder="postgres://host:5432/dokidoki" />
        <DkField v-model="storeForm.path" :label="t('site.topology.fieldPath')" placeholder="/var/lib/dokidoki/data.db" />

        <div class="dk-form-row">
          <DkField v-model="storeForm.database" :label="t('site.topology.fieldDatabase')" />
          <DkField v-model="storeForm.maxPoolSize" type="number" :label="t('site.topology.fieldMaxPoolSize')" />
          <DkField v-model="storeForm.timeout" :label="t('site.topology.fieldTimeout')" placeholder="5s" />
        </div>

        <div class="dk-form-row">
          <DkField v-model="storeForm.username" :label="t('site.topology.fieldUsername')" />
          <DkField v-model="storeForm.password" type="password" :label="t('site.topology.fieldPassword')" />
        </div>

        <DkField
          v-model="storeForm.optionsJson"
          type="textarea"
          :rows="4"
          :label="t('site.topology.fieldOptionsJson')"
        />

        <DkField
          v-model="storeForm.changeNote"
          :label="t('site.common.auditReason')"
          :maxlength="300"
        />

        <!-- Live Connectivity Probe Result -->
        <DkTonalRow v-if="probeResult">
          <div class="dk-slot-info">
            <span class="dk-strong">
              {{ probeResult.reachable ? t('site.topology.probeOk') : t('site.topology.probeFail') }}
            </span>
            <span class="dk-muted">
              {{ probeResult.driver }} · {{ probeResult.kind }} · {{ probeResult.latencyMs }} ms
              <template v-if="probeResult.error"> · {{ probeResult.error }}</template>
            </span>
          </div>
          <DkBadge :tone="probeResult.reachable ? 'success' : 'danger'" size="sm">
            {{ probeResult.reachable ? 'OK' : 'FAIL' }}
          </DkBadge>
        </DkTonalRow>
      </div>

      <template #footer>
        <DkButton variant="tonal" icon="activity" :loading="probingStore" @click="runProbeEndpoint">
          {{ t('site.topology.probeConnectivity') }}
        </DkButton>
        <DkButton variant="text" @click="storeDrawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="savingStore" @click="saveStore">
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Delete Unused Store Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteStoreOpen"
      :title="t('site.topology.deleteStoreTitle')"
      :impact-summary="
        deleteStoreTarget
          ? t('site.topology.deleteStoreImpact', { storeId: deleteStoreTarget.id })
          : undefined
      "
      :confirm-label="t('site.common.delete')"
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :loading="deletingStore"
      @confirm="confirmDeleteStore"
    />

    <!-- Start Cross-Engine Migration Dialog -->
    <DkDialog v-model:open="startMigrationOpen" :title="t('site.topology.startMigration')" size="md">
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect
            v-model="migrationForm.scopeKind"
            :label="t('site.topology.fieldScopeKind')"
            :options="scopeKindOptions"
          />
          <DkField
            v-model="migrationForm.target"
            :label="t('site.topology.fieldMigrationTarget')"
            placeholder="default"
            :required="true"
          />
        </div>
        <DkSelect
          v-model="migrationForm.targetStoreId"
          :label="t('site.topology.fieldTargetStore')"
          :options="storeSelectOptions"
          :placeholder="t('site.topology.selectStorePlaceholder')"
        />
        <DkSwitch
          v-model="migrationForm.copyOnly"
          :label="t('site.topology.fieldCopyOnly')"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="startMigrationOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="zap"
          :loading="startingMigration"
          :disabled="!migrationForm.target.trim() || !migrationForm.targetStoreId"
          @click="submitStartMigration"
        >
          {{ t('site.topology.startMigration') }}
        </DkButton>
      </template>
    </DkDialog>
  </div>
</template>

<style scoped>
.dk-site-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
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
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.dk-section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.dk-section-desc {
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-role-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 18px;
}

.dk-role-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-role-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.dk-overrides-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.dk-save-panel {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 16px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-save-panel__inputs {
  flex: 1 1 320px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-store-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.dk-store-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-store-card__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-store-card__id {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.dk-store-card__badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dk-store-card__details {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-size: 12.5px;
}

.dk-kv {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

.dk-store-card__actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 12px;
}

.dk-slot-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dk-slot-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dk-mig-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.dk-mt-sm {
  margin-top: 10px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 600;
}

.dk-code-sm {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-strong {
  font-weight: 600;
}

@media (max-width: 1080px) {
  .dk-kpi-grid,
  .dk-role-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .dk-store-grid,
  .dk-overrides-grid,
  .dk-mig-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
