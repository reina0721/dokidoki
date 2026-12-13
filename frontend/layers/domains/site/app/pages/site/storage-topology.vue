<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useRouteQueryState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkGrid,
  DkIcon,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import SiteMappingEditor from '../../components/SiteMappingEditor.vue'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import { mappingRows, mappingValues, validMapping, type MappingRow } from '../../types/mapping.ts'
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

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const { has } = usePermission()
const canWrite = computed(() => has('admin.runtimeconfig.write'))
const activeTab = useRouteQueryState('tab', 'bindings', {
  allowed: ['bindings', 'stores', 'migrations'] as const,
})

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
const clusterMode = computed(() => topology.value?.clusterMode)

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
const overrideLabels = {
  groups: 'site.topology.groupOverridesLabel',
  extensions: 'site.topology.extensionOverridesLabel',
  domainBlobs: 'site.topology.domainBlobsLabel',
  domainSearch: 'site.topology.domainSearchLabel',
} as const
const overrideKeys = Object.keys(overrideLabels) as (keyof typeof overrideLabels)[]
const overrides = reactive<Record<keyof typeof overrideLabels, MappingRow[]>>({
  groups: [],
  extensions: [],
  domainBlobs: [],
  domainSearch: [],
})
const overridesValid = computed(() => overrideKeys.every(key => validMapping(overrides[key])))
const reviewBindingsOpen = ref(false)
const bindingChanges = computed(() => {
  const original = topology.value?.bindings
  if (!original) return []
  const changes: Array<{ label: string; before: string; after: string }> = []
  const compare = (label: string, before = '', after = '') => {
    if (before !== after) changes.push({ label, before: before || '—', after: after || '—' })
  }
  for (const role of STORAGE_BINDING_ROLES) compare(role, original[role], bindingDraft[role])
  for (const key of overrideKeys) {
    const previous = original[key] ?? {}
    if (!validMapping(overrides[key])) continue
    const next = mappingValues(overrides[key]) ?? {}
    for (const name of new Set([...Object.keys(previous), ...Object.keys(next)])) {
      compare(`${t(overrideLabels[key])} · ${name}`, previous[name], next[name])
    }
  }
  return changes
})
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
    for (const key of overrideKeys) overrides[key] = mappingRows(topo.bindings[key])
  },
  { immediate: true },
)

function storeOptions(scope: string): DkSelectOption[] {
  const kind = ({ blob: 'blob', domainBlobs: 'blob', cache: 'ephemeral', pubsub: 'ephemeral', search: 'search', domainSearch: 'search' } as Record<string, string>)[scope]
  return stores.value.filter(s => (kind ? s.kind === kind : ['document', 'relational'].includes(s.kind))
    && !(clusterMode.value === 'stateless_ha' && s.locality === 'embedded_local'))
    .map(s => ({ label: `${s.id} (${s.driver} · ${s.kind})`, value: s.id }))
}

function storeDetailItems(store: StorageStoreSummary): DkKeyValueItem[] {
  const items: DkKeyValueItem[] = []
  if (store.target) {
    items.push({ key: 'target', label: t('site.topology.fieldTarget'), value: store.target, mono: true })
  }
  if (store.database) {
    items.push({ key: 'database', label: t('site.topology.fieldDatabase'), value: store.database, mono: true })
  }
  items.push({
    key: 'usedBy',
    label: t('site.topology.fieldUsedBy'),
    value: store.usedBy?.length ? store.usedBy.join(', ') : t('site.topology.unused'),
  })
  return items
}

async function saveBindings() {
  if (!canWrite.value || !topology.value || !overridesValid.value || !bindingChanges.value.length) return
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
      groups: mappingValues(overrides.groups),
      extensions: mappingValues(overrides.extensions),
      domainBlobs: mappingValues(overrides.domainBlobs),
      domainSearch: mappingValues(overrides.domainSearch),
    }
    await api.updateStorageBindings({
      bindings,
      forceNonEmpty: forceNonEmpty.value || undefined,
      expectedVersion: topology.value.version,
      changeNote: bindingsChangeNote.value.trim() || undefined,
    })
    toast.success(t('site.topology.bindingsSaved'))
    reviewBindingsOpen.value = false
    forceNonEmpty.value = false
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
  options: [] as MappingRow[],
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
  storeForm.options = []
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
  const localPath = store.driver === 'sqlite' || store.driver === 'local_fs'
  storeForm.uri = !localPath && store.target !== '<redacted>' ? store.target ?? '' : ''
  storeForm.path = localPath ? store.target ?? '' : ''
  storeForm.database = store.database ?? ''
  storeForm.username = ''
  storeForm.password = ''
  storeForm.tlsCa = ''
  storeForm.tlsCert = ''
  storeForm.tlsKey = ''
  storeForm.maxPoolSize = store.maxPoolSize ? String(store.maxPoolSize) : ''
  storeForm.timeout = store.timeout ?? ''
  storeForm.options = mappingRows(store.options)
  storeForm.changeNote = ''
  probeResult.value = null
  storeDrawerOpen.value = true
}

function buildEndpointPayload(): StorageEndpointInput {
  const options = mappingValues(storeForm.options)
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

let probeRevision = 0
watch([storeForm, storeDrawerOpen], () => {
  probeRevision++
  probeResult.value = null
}, { deep: true, flush: 'sync' })

async function runProbeEndpoint() {
  if (!canWrite.value || !validMapping(storeForm.options)) return
  const revision = probeRevision
  probingStore.value = true
  probeResult.value = null
  try {
    const res = await api.probeStorageEndpoint(buildEndpointPayload())
    if (revision !== probeRevision || !storeDrawerOpen.value) return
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
  if (!canWrite.value || !validMapping(storeForm.options)) return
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
  if (!canWrite.value || !deleteStoreTarget.value || deleteStoreTarget.value.usedBy?.length) return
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
  copyOnly: true,
})
const roleTargets = ['default', 'jobs', 'audit'].map(value => ({ value, label: value }))
watch(() => migrationForm.scopeKind, kind => {
  migrationForm.target = kind === 'role' ? 'default' : ''
  migrationForm.targetStoreId = ''
})
const startingMigration = ref(false)
const inspectedMigrationId = ref<string | null>(null)
const inspectedMigration = ref<StorageMigrationStatus | null>(null)
let pollTimer: ReturnType<typeof setTimeout> | undefined
let migrationRead: AbortController | undefined
const ACTIVE_MIGRATION_STATES = new Set(['pending', 'preparing', 'copying', 'freezing', 'verifying', 'cutting_over'])

function stopMigrationPoll() {
  clearTimeout(pollTimer)
  pollTimer = undefined
  migrationRead?.abort()
  migrationRead = undefined
}

async function refreshInspectedMigration(id: string) {
  stopMigrationPoll()
  const request = new AbortController()
  migrationRead = request
  try {
    const status = await api.getStorageMigration(id, request.signal)
    if (request.signal.aborted || inspectedMigrationId.value !== id) return
    inspectedMigration.value = status
    if (ACTIVE_MIGRATION_STATES.has(status.state)) {
      pollTimer = setTimeout(() => { void refreshInspectedMigration(id) }, 2000)
    } else {
      await Promise.all([migrationsQ.refetch(), topologyQ.refetch()])
    }
  } catch (err) {
    if (!request.signal.aborted) reportApiErrorToast(err, t('site.topology.migrationPollFailed'))
  }
}

function inspectMigration(mig: StorageMigrationStatus) {
  inspectedMigrationId.value = mig.id
  inspectedMigration.value = mig
  void refreshInspectedMigration(mig.id)
}
watch(activeTab, tab => {
  if (tab !== 'migrations') stopMigrationPoll()
  else if (inspectedMigrationId.value) void refreshInspectedMigration(inspectedMigrationId.value)
})
onBeforeUnmount(stopMigrationPoll)

const confirmCutover = ref(false)
function reviewMigration() {
  if (migrationForm.copyOnly) void submitStartMigration()
  else confirmCutover.value = true
}
watch(startMigrationOpen, open => { if (!open) confirmCutover.value = false })

async function submitStartMigration() {
  if (!canWrite.value || !topology.value || clusterMode.value === 'stateless_ha' || !migrationForm.target.trim() || !migrationForm.targetStoreId) return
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
    confirmCutover.value = false
    activeTab.value = 'migrations'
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

const migrationStages = computed(() => {
  const row = inspectedMigration.value
  if (!row || row.state === 'failed') return []
  const stages = ['pending', 'preparing', 'copying', 'freezing', 'verifying', ...(row.copyOnly ? [] : ['cutting_over']), 'completed']
  const current = stages.indexOf(row.state)
  return stages.map((key, index) => ({ key, active: index === current, complete: index < current }))
})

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
  <DkWorkPage class="dk-site-page" :title="t('site.topology.title')" :description="t('site.topology.subtitle')">
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="refresh"
        :loading="topologyQ.isFetching.value || migrationsQ.isFetching.value"
        @click="() => { void topologyQ.refetch(); void migrationsQ.refetch() }"
      >
        {{ t('site.common.refresh') }}
      </DkButton>
    </template>

    <DkGrid cols="auto" min-item-width="210px" gap="md">
      <DkStatCard
        :label="t('site.topology.statClusterMode')"
        :value="clusterMode ? te(null, clusterMode) : '—'"
        icon="server"
        :tone="clusterMode === 'stateless_ha' ? 'primary' : 'default'"
        :loading="topologyQ.isPending.value && !topologyQ.isFetched.value"
        :refreshing="topologyQ.isFetching.value && topologyQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.topology.statStoreCount')"
        :value="topology ? formatNumber(stores.length) : '—'"
        icon="hard-drive"
        :loading="topologyQ.isPending.value && !topologyQ.isFetched.value"
        :refreshing="topologyQ.isFetching.value && topologyQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.topology.statTopologyVersion')"
        :value="topology ? `v${topology.version}` : '—'"
        icon="layers"
        :loading="topologyQ.isPending.value && !topologyQ.isFetched.value"
        :refreshing="topologyQ.isFetching.value && topologyQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.topology.statAppliedSeq')"
        :value="cluster ? formatNumber(cluster.appliedSeq) : '—'"
        icon="activity"
        :tone="cluster ? (cluster.restartRequired ? 'warning' : 'success') : 'default'"
        :hint="cluster?.driver ? `${cluster.storeId} (${cluster.driver})` : undefined"
        :loading="topologyQ.isPending.value && !topologyQ.isFetched.value"
        :refreshing="topologyQ.isFetching.value && topologyQ.isFetched.value"
      />
    </DkGrid>

    <DkTabs v-model="activeTab" :items="tabs" :label="t('site.topology.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: 8-Role Bindings Matrix & Overrides -->
      <template v-if="activeTab === 'bindings'">
        <DkAsyncBoundary
          :loading="topologyQ.isFetching.value"
          :failed="topologyQ.isError.value"
          :has-data="Boolean(topology)"
          :resolved="topologyQ.isSuccess.value"
          :empty="!topology"
          skeleton-variant="detail"
          :skeleton-lines="5"
          empty-icon="database"
          :empty-title="t('site.widget.topologyUnavailable')"
          :empty-action-label="t('site.common.refresh')"
          :show-progress="false"
          @retry="topologyQ.refetch()"
          @empty-action="topologyQ.refetch()"
        >
          <DkStack v-if="topology" gap="lg">
            <DkSection
              padding="lg"
              gap="lg"
              :title="t('site.topology.rolesMatrixTitle')"
              :description="t('site.topology.rolesMatrixDesc')"
              :busy="topologyQ.isFetching.value && topologyQ.isFetched.value"
            >
              <template v-if="clusterMode === 'stateless_ha'" #actions>
                <DkBadge tone="warning" icon="shield-alert">
                  {{ t('site.topology.haNoLocalBadge') }}
                </DkBadge>
              </template>

              <DkGrid cols="auto" min-item-width="200px" gap="md">
                <div v-for="role in STORAGE_BINDING_ROLES" :key="role" class="dk-role-card">
                  <DkStack direction="row" align="center" justify="between" gap="xs">
                    <DkText as="code" variant="mono">{{ role }}</DkText>
                    <DkBadge v-if="role === 'config'" tone="primary" size="sm">
                      {{ t('site.topology.requiredRole') }}
                    </DkBadge>
                  </DkStack>
                  <DkSelect
                    :model-value="bindingDraft[role]"
                    :disabled="!canWrite || role === 'config'"
                    :aria-label="role"
                    :options="role === 'config' ? storeOptions(role) : [{ label: t('site.topology.unassigned'), value: '' }, ...storeOptions(role)]"
                    :placeholder="t('site.topology.unassigned')"
                    @update:model-value="v => { bindingDraft[role] = v }"
                  />
                </div>
              </DkGrid>

              <DkGrid :cols="2" gap="md">
                <SiteMappingEditor
                  v-for="key in overrideKeys"
                  :key="key"
                  v-model="overrides[key]"
                  :label="t(overrideLabels[key])"
                  :readonly="!canWrite"
                  :options="storeOptions(key)"
                />
              </DkGrid>
              <DkText v-if="!overridesValid" as="p" variant="caption" tone="danger" role="alert">
                {{ t('site.topology.mappingInvalid') }}
              </DkText>

              <div v-if="canWrite" class="dk-save-panel">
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
                <DkButton variant="filled" icon="check" :disabled="!overridesValid || !bindingChanges.length" @click="reviewBindingsOpen = true">
                  {{ t('site.topology.saveBindings') }}
                </DkButton>
              </div>
            </DkSection>

            <!-- Active Slot Generations -->
            <DkSection v-if="slots.length > 0" padding="lg" :title="t('site.topology.liveSlotsTitle')">
              <DkStack gap="sm">
                <DkTonalRow v-for="slot in slots" :key="`${slot.slot}:${slot.scope ?? ''}`">
                  <DkStack gap="xs">
                    <DkText as="code" variant="mono">
                      {{ slot.slot }}<template v-if="slot.scope"> · {{ slot.scope }}</template>
                    </DkText>
                    <DkText variant="caption" tone="muted">{{ slot.storeId }} ({{ slot.driver }})</DkText>
                  </DkStack>
                  <DkStack direction="row" align="center" gap="xs" wrap>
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
                  </DkStack>
                </DkTonalRow>
              </DkStack>
            </DkSection>
          </DkStack>
        </DkAsyncBoundary>
      </template>

      <!-- Tab 2: Physical Stores -->
      <template v-else-if="activeTab === 'stores'">
        <DkStack as="header" direction="row" align="center" justify="between" gap="sm" wrap>
          <DkText as="h2" variant="section-title">{{ t('site.topology.tabStores') }}</DkText>
          <DkButton v-if="canWrite && topology" variant="maintenance" icon="plus" size="sm" @click="openCreateStore">
            {{ t('site.topology.addStore') }}
          </DkButton>
        </DkStack>

        <DkAsyncBoundary
          :loading="topologyQ.isFetching.value"
          :failed="topologyQ.isError.value"
          :has-data="Boolean(topology)"
          :resolved="topologyQ.isSuccess.value"
          :empty="!topology"
          skeleton-variant="detail"
          :skeleton-lines="4"
          empty-icon="database"
          :empty-title="t('site.widget.topologyUnavailable')"
          :empty-action-label="t('site.common.refresh')"
          @retry="topologyQ.refetch()"
          @empty-action="topologyQ.refetch()"
        >
          <DkGrid v-if="stores.length > 0" :cols="2" gap="md">
            <DkSection v-for="store in stores" :key="store.id" padding="md">
              <template #header>
                <DkStack direction="row" align="center" gap="xs">
                  <DkIcon name="database" :size="16" />
                  <DkText as="code" variant="mono">{{ store.id }}</DkText>
                </DkStack>
              </template>
              <template #actions>
                <DkBadge tone="primary" size="sm">{{ te(null, store.driver) }}</DkBadge>
                <DkBadge tone="neutral" size="sm">{{ te(null, store.kind) }}</DkBadge>
                <DkBadge
                  :tone="store.locality === 'embedded_local' ? 'warning' : 'success'"
                  size="sm"
                >
                  {{ te(null, store.locality) }}
                </DkBadge>
              </template>

              <DkKeyValue :items="storeDetailItems(store)" />

              <template v-if="canWrite && store.id !== topology?.bindings.config" #footer>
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
              </template>
            </DkSection>
          </DkGrid>

          <DkSection v-else-if="topology" padding="lg">
            <DkEmptyState icon="hard-drive" :title="t('site.topology.noStores')" />
          </DkSection>
        </DkAsyncBoundary>
      </template>

      <!-- Tab 3: Cross-Engine Migrations -->
      <template v-else-if="activeTab === 'migrations'">
        <DkStack as="header" direction="row" align="center" justify="between" gap="sm" wrap>
          <DkText as="h2" variant="section-title">{{ t('site.topology.tabMigrations') }}</DkText>
          <DkButton
            v-if="canWrite && topology"
            variant="maintenance"
            icon="arrow-right-left"
            size="sm"
            :disabled="clusterMode === 'stateless_ha'"
            @click="startMigrationOpen = true"
          >
            {{ t('site.topology.startMigration') }}
          </DkButton>
        </DkStack>

        <DkBanner
          v-if="clusterMode === 'stateless_ha'"
          tone="warning"
          icon="shield-alert"
          :title="t('site.topology.migrationHaBlockedTitle')"
        >
          {{ t('site.topology.migrationHaBlockedDesc') }}
          <template #actions>
            <DkBadge tone="warning" icon="shield-alert">{{ te(null, 'stateless_ha') }}</DkBadge>
          </template>
        </DkBanner>

        <!-- Live inspected migration progress card -->
        <DkSection v-if="inspectedMigration" padding="lg">
          <template #header>
            <DkStack direction="row" align="center" gap="sm" wrap>
              <DkIcon name="activity" :size="17" />
              <DkText as="h2" variant="section-title">
                {{ t('site.topology.liveMigrationTitle', { id: inspectedMigration.id }) }}
              </DkText>
              <DkBadge :tone="migrationTone(inspectedMigration.state)">
                {{ t(`site.topology.stage.${inspectedMigration.state}`) }}
              </DkBadge>
              <DkBadge v-if="inspectedMigration.copyOnly" tone="info" size="sm">
                {{ t('site.topology.copyOnlyBadge') }}
              </DkBadge>
            </DkStack>
          </template>
          <template #actions>
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              @click="refreshInspectedMigration(inspectedMigration.id)"
            >
              {{ t('site.common.refresh') }}
            </DkButton>
          </template>

          <ol v-if="migrationStages.length" class="dk-migration-stages" :aria-label="t('site.topology.colProgress')">
            <li v-for="stage in migrationStages" :key="stage.key" :aria-current="stage.active ? 'step' : undefined" :class="{ complete: stage.complete }">
              <DkIcon :name="stage.complete ? 'check' : stage.active ? 'activity' : 'circle'" :size="13" />
              {{ t(`site.topology.stage.${stage.key}`) }}
            </li>
          </ol>

          <DkGrid :cols="2" gap="sm">
            <DkTonalRow>
              <DkText variant="caption" tone="muted">{{ t('site.topology.colScope') }}</DkText>
              <DkText as="code" variant="mono">{{ inspectedMigration.scopeKind }}:{{ inspectedMigration.target }}</DkText>
            </DkTonalRow>
            <DkTonalRow>
              <DkText variant="caption" tone="muted">{{ t('site.topology.colFlow') }}</DkText>
              <DkText as="code" variant="mono">{{ inspectedMigration.sourceStoreId }} → {{ inspectedMigration.targetStoreId }}</DkText>
            </DkTonalRow>
            <DkTonalRow>
              <DkText variant="caption" tone="muted">{{ t('site.topology.colCollections') }}</DkText>
              <DkText variant="body-strong" tabular>
                {{ inspectedMigration.completedCollections }} / {{ inspectedMigration.totalCollections }}
              </DkText>
            </DkTonalRow>
            <DkTonalRow>
              <DkText variant="caption" tone="muted">{{ t('site.topology.colCopiedDocs') }}</DkText>
              <DkText variant="body-strong" tabular>{{ formatNumber(inspectedMigration.copiedDocuments) }}</DkText>
            </DkTonalRow>
          </DkGrid>

          <DkTonalRow v-if="inspectedMigration.verifiedChecksum">
            <DkText variant="caption" tone="muted">SHA-256</DkText>
            <DkText as="code" variant="mono">{{ inspectedMigration.verifiedChecksum }}</DkText>
          </DkTonalRow>

          <DkBanner v-if="inspectedMigration.error" tone="danger" :title="t('site.common.error')">
            {{ inspectedMigration.error }}
          </DkBanner>
        </DkSection>

        <DkDataTable
          :rows="[...(migrationsQ.data.value ?? [])]"
          :columns="migrationColumns"
          row-key="id"
          :active-key="inspectedMigrationId"
          :loading="migrationsQ.isFetching.value"
          :stale="migrationsQ.isPlaceholderData.value"
          :failed="migrationsQ.isError.value"
          @retry="migrationsQ.refetch()"
          :empty-title="t('site.topology.noMigrations')"
          :row-action-label="t('site.common.inspect')"
          @row-click="inspectMigration"
        >
          <template #cell-scopeKind="{ row }">
            <DkText as="code" variant="mono">{{ row.scopeKind }}:{{ row.target }}</DkText>
          </template>
          <template #cell-sourceStoreId="{ row }">
            <DkText as="code" variant="mono">{{ row.sourceStoreId }} → {{ row.targetStoreId }}</DkText>
          </template>
          <template #cell-state="{ row }">
            <DkBadge :tone="migrationTone(row.state)" size="sm">{{ t(`site.topology.stage.${row.state}`) }}</DkBadge>
          </template>
          <template #cell-copiedDocuments="{ row }">
            <DkText tabular>
              {{ row.completedCollections }}/{{ row.totalCollections }} ({{ formatNumber(row.copiedDocuments) }})
            </DkText>
          </template>
          <template #cell-startedAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.startedAt) }}</DkText>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- Upsert Store Drawer with Live Connectivity Probe -->
    <DkDrawer
      v-model:open="storeDrawerOpen"
      :title="storeEditingExisting ? t('site.topology.editStoreTitle', { id: storeForm.id }) : t('site.topology.addStore')"
      width="lg"
    >
      <DkStack gap="md">
        <DkField
          v-model="storeForm.id"
          :label="t('site.topology.fieldStoreId')"
          :disabled="storeEditingExisting"
          placeholder="pg_primary"
          :required="true"
        />

        <DkGrid cols="auto" min-item-width="150px" gap="md">
          <DkSelect v-model="storeForm.driver" :label="t('site.topology.fieldDriver')" :options="driverOptions" />
          <DkSelect v-model="storeForm.kind" :label="t('site.topology.fieldKind')" :options="kindOptions" />
          <DkSelect v-model="storeForm.locality" :label="t('site.topology.fieldLocality')" :options="localityOptions" />
        </DkGrid>

        <DkField v-model="storeForm.uri" :label="t('site.topology.fieldUri')" placeholder="postgres://host:5432/dokidoki" />
        <DkField v-model="storeForm.path" :label="t('site.topology.fieldPath')" placeholder="/var/lib/dokidoki/data.db" />

        <DkGrid cols="auto" min-item-width="150px" gap="md">
          <DkField v-model="storeForm.database" :label="t('site.topology.fieldDatabase')" />
          <DkField v-model="storeForm.maxPoolSize" type="number" :label="t('site.topology.fieldMaxPoolSize')" />
          <DkField v-model="storeForm.timeout" :label="t('site.topology.fieldTimeout')" placeholder="5s" />
        </DkGrid>

        <DkGrid cols="auto" min-item-width="150px" gap="md">
          <DkField v-model="storeForm.username" :label="t('site.topology.fieldUsername')" />
          <DkField v-model="storeForm.password" type="password" :label="t('site.topology.fieldPassword')" />
        </DkGrid>

        <details class="dk-tls-fields">
          <summary>{{ t('site.topology.tls') }}</summary>
          <DkStack gap="md" class="dk-tls-fields__body">
            <DkField v-model="storeForm.tlsCa" type="textarea" :rows="3" :label="t('site.topology.tlsCa')" />
            <DkField v-model="storeForm.tlsCert" type="textarea" :rows="3" :label="t('site.topology.tlsCert')" />
            <DkField v-model="storeForm.tlsKey" type="password" :label="t('site.topology.tlsKey')" autocomplete="off" />
          </DkStack>
        </details>
        <SiteMappingEditor v-model="storeForm.options" :label="t('site.topology.fieldOptionsJson')" />
        <DkText v-if="!validMapping(storeForm.options)" as="p" variant="caption" tone="danger" role="alert">
          {{ t('site.topology.mappingInvalid') }}
        </DkText>

        <DkField
          v-model="storeForm.changeNote"
          :label="t('site.common.auditReason')"
          :maxlength="300"
        />

        <!-- Live Connectivity Probe Result -->
        <DkBanner
          v-if="probeResult"
          :tone="probeResult.reachable ? 'success' : 'danger'"
          :title="probeResult.reachable ? t('site.topology.probeOk') : t('site.topology.probeFail')"
        >
          {{ probeResult.driver }} · {{ probeResult.kind }} · {{ probeResult.latencyMs }} ms
          <template v-if="probeResult.error"> · {{ probeResult.error }}</template>
          <template #actions>
            <DkBadge :tone="probeResult.reachable ? 'success' : 'danger'" size="sm">
              {{ probeResult.reachable ? 'OK' : 'FAIL' }}
            </DkBadge>
          </template>
        </DkBanner>
      </DkStack>

      <template #footer>
        <DkButton variant="tonal" icon="activity" :loading="probingStore" :disabled="!validMapping(storeForm.options)" @click="runProbeEndpoint">
          {{ t('site.topology.probeConnectivity') }}
        </DkButton>
        <DkButton variant="text" @click="storeDrawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="savingStore" :disabled="!storeForm.id.trim() || !validMapping(storeForm.options)" @click="saveStore">
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="reviewBindingsOpen"
      :title="t('site.topology.saveBindings')"
      :impact-summary="t('site.topology.reviewBindings', { version: topology?.version ?? '—' })"
      :confirm-label="t('site.common.save')"
      :cancel-label="t('site.common.cancel')"
      :require-reason="false"
      :loading="savingBindings"
      @confirm="saveBindings"
    >
      <ul class="dk-binding-changes">
        <li v-for="change in bindingChanges" :key="change.label">
          <DkText as="strong" variant="body-strong">{{ change.label }}</DkText>
          <DkText as="code" variant="mono">{{ change.before }} → {{ change.after }}</DkText>
        </li>
      </ul>
      <DkBadge v-if="forceNonEmpty" tone="danger" icon="shield-alert">{{ t('site.topology.forceNonEmptyLabel') }}</DkBadge>
    </DkConfirmDangerDialog>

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
      <DkBanner v-if="confirmCutover" tone="warning" icon="shield-alert">
        {{ t('site.topology.cutoverImpact', { target: migrationForm.target, store: migrationForm.targetStoreId }) }}
      </DkBanner>
      <DkStack v-else gap="md">
        <DkGrid cols="auto" min-item-width="150px" gap="md">
          <DkSelect
            v-model="migrationForm.scopeKind"
            :label="t('site.topology.fieldScopeKind')"
            :options="scopeKindOptions"
          />
          <DkSelect
            v-if="migrationForm.scopeKind === 'role'"
            v-model="migrationForm.target"
            :label="t('site.topology.fieldMigrationTarget')"
            :options="roleTargets"
          />
          <DkField
            v-else
            v-model="migrationForm.target"
            :label="t('site.topology.fieldMigrationTarget')"
            placeholder="default"
            :required="true"
          />
        </DkGrid>
        <DkSelect
          v-model="migrationForm.targetStoreId"
          :label="t('site.topology.fieldTargetStore')"
          :options="storeOptions('default')"
          :placeholder="t('site.topology.selectStorePlaceholder')"
        />
        <DkSwitch
          v-model="migrationForm.copyOnly"
          :label="t('site.topology.fieldCopyOnly')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="startMigrationOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          :variant="confirmCutover ? 'warning' : 'maintenance'"
          icon="arrow-right-left"
          :loading="startingMigration"
          :disabled="!migrationForm.target.trim() || !migrationForm.targetStoreId"
          @click="confirmCutover ? submitStartMigration() : reviewMigration()"
        >
          {{ t('site.topology.startMigration') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>

<style scoped>
.dk-binding-changes {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: var(--dk-space-2);
}

.dk-binding-changes li {
  display: flex;
  justify-content: space-between;
  gap: var(--dk-space-2);
  flex-wrap: wrap;
  overflow-wrap: anywhere;
  padding: var(--dk-space-2) var(--dk-space-3);
  background: var(--md-sys-color-surface-container-low);
  border-radius: var(--dk-radius-md);
}

.dk-migration-stages {
  display: flex;
  gap: var(--dk-space-2);
  flex-wrap: wrap;
  padding: 0;
  margin: 0;
  list-style: none;
}

.dk-migration-stages li {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 8px;
  border-radius: var(--dk-radius-md);
  font-size: var(--dk-text-xs);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-migration-stages li[aria-current] {
  color: var(--md-sys-color-on-secondary-container);
  background: var(--md-sys-color-secondary-container);
  font-weight: var(--dk-weight-semibold);
}

.dk-migration-stages li.complete {
  color: var(--dk-color-success);
}

.dk-role-card {
  display: flex;
  flex-direction: column;
  gap: var(--dk-space-3);
  padding: var(--dk-card-pad-sm);
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-save-panel {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--dk-space-4);
  padding: var(--dk-card-pad-md);
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-save-panel__inputs {
  flex: 1 1 320px;
  display: flex;
  flex-direction: column;
  gap: var(--dk-space-3);
}

.dk-tls-fields__body {
  margin-top: var(--dk-space-3);
}
</style>
