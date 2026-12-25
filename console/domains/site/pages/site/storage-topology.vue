<script setup lang="ts">
import { HighSecSessionBanner, usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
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
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import SiteDataExplorerTab from '../../components/SiteDataExplorerTab.vue'
import SiteDataLifecycleTab from '../../components/SiteDataLifecycleTab.vue'
import SiteMappingEditor from '../../components/SiteMappingEditor.vue'
import SiteQuotaGovernanceTab from '../../components/SiteQuotaGovernanceTab.vue'
import SiteStoragePoolsTab from '../../components/SiteStoragePoolsTab.vue'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import { mappingRows, mappingValues, validMapping, type MappingRow } from '../../types/mapping.ts'
import {
  STORAGE_BINDING_ROLES,
  type MigrationScopeKind,
  type StorageBindings,
  type StorageEndpointInput,
  type StorageKind,
  type StorageLocality,
  type StorageMigrationAction,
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
  allowed: ['bindings', 'stores', 'pools', 'quotas', 'migrations', 'lifecycle', 'explorer'] as const,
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
const pools = computed(() => topology.value?.pools ?? [])
const slots = computed(() => topology.value?.slots ?? [])
const clusterMode = computed(() => topology.value?.clusterMode)

const tabs = computed<DkTabItem[]>(() => [
  { id: 'bindings', label: t('site.topology.tabBindings'), icon: 'layers' },
  { id: 'stores', label: t('site.topology.tabStores'), icon: 'hard-drive', badge: stores.value.length },
  { id: 'pools', label: t('site.topology.tabPools'), icon: 'server', badge: pools.value.length },
  { id: 'quotas', label: t('site.topology.tabQuotas'), icon: 'sliders' },
  {
    id: 'migrations',
    label: t('site.topology.tabMigrations'),
    icon: 'refresh',
    badge: (migrationsQ.data.value ?? []).length,
  },
  { id: 'lifecycle', label: t('site.topology.tabLifecycle'), icon: 'archive' },
  { id: 'explorer', label: t('site.topology.tabExplorer'), icon: 'search' },
])

// --- Bindings editor state ---
const bindingDraft = reactive<Record<string, string>>({
  config: '',
  audit: '',
  jobs: '',
  blob: '',
  cache: '',
  ratelimit: '',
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
  const kind = ({
    blob: 'blob',
    domainBlobs: 'blob',
    cache: 'ephemeral',
    ratelimit: 'ephemeral',
    pubsub: 'ephemeral',
    search: 'search',
    domainSearch: 'search',
  } as Record<string, string>)[scope]
  const storeOpts = stores.value
    .filter(
      s =>
        (kind ? s.kind === kind : ['document', 'relational'].includes(s.kind))
        && !(clusterMode.value === 'stateless_ha' && s.locality === 'embedded_local'),
    )
    .map(s => ({ label: `${s.id} (${s.driver} · ${s.kind})`, value: s.id }))
  const poolOpts = pools.value
    .filter(p => (kind ? p.kind === kind : ['document', 'relational'].includes(p.kind)))
    .map(p => ({ label: `[Pool] ${p.id} (${p.kind})`, value: p.id }))
  return [...poolOpts, ...storeOpts]
}

function storeDetailItems(store: StorageStoreSummary): DkKeyValueItem[] {
  const items: DkKeyValueItem[] = []
  if (store.target) {
    items.push({ key: 'target', label: t('site.topology.fieldTarget'), value: store.target, mono: true })
  }
  if (store.database) {
    items.push({ key: 'database', label: t('site.topology.fieldDatabase'), value: store.database, mono: true })
  }
  if (store.username || store.options?.accessKeyId) {
    items.push({
      key: 'username',
      label: store.kind === 'blob' ? 'Access Key ID' : t('site.topology.fieldUsername'),
      value: store.username || store.options?.accessKeyId || '—',
      mono: true,
    })
  }
  if (store.options?.pathStyle) {
    items.push({ key: 'pathStyle', label: 'Path-Style', value: store.options.pathStyle, mono: true })
  }
  if (store.options?.uploadMode) {
    items.push({ key: 'uploadMode', label: t('site.topology.fieldUploadMode'), value: store.options.uploadMode, mono: true })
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
      ratelimit: bindingDraft.ratelimit || undefined,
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
type StoreCategoryKey = 'relational' | 'document' | 'blob' | 'ephemeral' | 'search'

const MANAGED_OPTION_KEYS = new Set([
  'label',
  'bucket',
  'region',
  'accessKeyId',
  'secretAccessKey',
  'pathStyle',
  'autoCreateBucket',
  'uploadMode',
  'publicBaseUrl',
  'softQuotaGb',
  'sse',
  'tlsMode',
])

function inferSmartPathStyle(driver: string, rawEndpoint: string): boolean {
  const drv = driver.trim().toLowerCase()
  if (drv === 'minio' || drv === 'rustfs') return true
  const trimmed = rawEndpoint.trim()
  if (!trimmed) return false
  try {
    const parsed = new URL(trimmed.includes('://') ? trimmed : `http://${trimmed}`)
    const host = parsed.hostname.toLowerCase()
    if (!host) return false
    if (parsed.port && parsed.port !== '80' && parsed.port !== '443') return true
    if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(host) || host.includes(':') || !host.includes('.')) return true
    if (
      host.endsWith('.amazonaws.com')
      || host.endsWith('.amazonaws.com.cn')
      || host.endsWith('.r2.cloudflarestorage.com')
      || host.endsWith('.digitaloceanspaces.com')
      || host.endsWith('.aliyuncs.com')
      || host.endsWith('.myqcloud.com')
    ) {
      return false
    }
    return true
  } catch {
    return true
  }
}

function classifyDriverMeta(rawDriver: string): { canonical: string; kind: StorageKind; locality: StorageLocality } {
  switch (rawDriver.trim().toLowerCase()) {
    case 'sqlite':
      return { canonical: 'sqlite', kind: 'relational', locality: 'embedded_local' }
    case 'postgres':
    case 'postgresql':
    case 'pg':
      return { canonical: 'postgres', kind: 'relational', locality: 'network_shared' }
    case 'mongodb':
    case 'mongo':
      return { canonical: 'mongodb', kind: 'document', locality: 'network_shared' }
    case 'local':
    case 'local_fs':
    case 'filesystem':
      return { canonical: 'local', kind: 'blob', locality: 'embedded_local' }
    case 'r2':
      return { canonical: 'r2', kind: 'blob', locality: 'network_shared' }
    case 'minio':
      return { canonical: 'minio', kind: 'blob', locality: 'network_shared' }
    case 's3':
    case 'rustfs':
      return { canonical: 's3', kind: 'blob', locality: 'network_shared' }
    case 'memory':
    case 'inmemory':
      return { canonical: 'memory', kind: 'ephemeral', locality: 'embedded_local' }
    case 'valkey':
      return { canonical: 'valkey', kind: 'ephemeral', locality: 'network_shared' }
    case 'nats':
      return { canonical: 'nats', kind: 'ephemeral', locality: 'network_shared' }
    case 'redis':
      return { canonical: 'redis', kind: 'ephemeral', locality: 'network_shared' }
    case 'embedded':
      return { canonical: 'embedded', kind: 'search', locality: 'embedded_local' }
    case 'opensearch':
    case 'elasticsearch':
      return { canonical: 'opensearch', kind: 'search', locality: 'network_shared' }
    case 'meilisearch':
      return { canonical: 'meilisearch', kind: 'search', locality: 'network_shared' }
    default:
      return { canonical: rawDriver.trim().toLowerCase() || 'postgres', kind: 'relational', locality: 'network_shared' }
  }
}

const storeDrawerOpen = ref(false)
const storeEditingExisting = ref(false)
const storeForm = reactive({
  id: '',
  label: '',
  category: 'blob' as StoreCategoryKey,
  driver: 's3',
  kind: 'blob' as StorageKind,
  locality: 'network_shared' as StorageLocality,
  uri: '',
  path: '',
  database: '',
  region: 'auto',
  username: '',
  password: '',
  hasSavedSecret: false,
  hasSavedTlsKey: false,
  pathStyle: true,
  pathStyleTouched: false,
  autoCreateBucket: true,
  uploadMode: '' as '' | 'auto' | 'proxy' | 'direct',
  publicBaseUrl: '',
  softQuotaGb: '',
  sse: '' as '' | 'AES256' | 'aws:kms',
  tlsMode: 'auto' as 'auto' | 'disable' | 'insecure' | 'verify-full',
  tlsCa: '',
  tlsCert: '',
  tlsKey: '',
  maxPoolSize: '',
  timeout: '5s',
  options: [] as MappingRow[],
  changeNote: '',
})
const probingStore = ref(false)
const savingStore = ref(false)
const probeResult = ref<StorageProbeResult | null>(null)

const storeCategoryOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.catBlob'), value: 'blob' },
  { label: t('site.topology.catRelational'), value: 'relational' },
  { label: t('site.topology.catDocument'), value: 'document' },
  { label: t('site.topology.catEphemeral'), value: 'ephemeral' },
  { label: t('site.topology.catSearch'), value: 'search' },
])

const driversByCategory: Record<StoreCategoryKey, readonly DkSelectOption[]> = {
  blob: [
    { label: 'S3 / R2 / MinIO / RustFS (s3)', value: 's3' },
    { label: 'Cloudflare R2 (r2)', value: 'r2' },
    { label: 'MinIO / RustFS (minio)', value: 'minio' },
    { label: 'Local Filesystem (local)', value: 'local' },
  ],
  relational: [
    { label: 'PostgreSQL (postgres)', value: 'postgres' },
    { label: 'SQLite Embedded (sqlite)', value: 'sqlite' },
  ],
  document: [
    { label: 'MongoDB (mongodb)', value: 'mongodb' },
  ],
  ephemeral: [
    { label: 'Redis (redis)', value: 'redis' },
    { label: 'Valkey (valkey)', value: 'valkey' },
    { label: 'NATS (nats)', value: 'nats' },
    { label: 'In-Process Memory (memory)', value: 'memory' },
  ],
  search: [
    { label: 'Meilisearch (meilisearch)', value: 'meilisearch' },
    { label: 'OpenSearch / Elasticsearch (opensearch)', value: 'opensearch' },
    { label: 'Embedded Index (embedded)', value: 'embedded' },
  ],
}

const filteredDriverOptions = computed<readonly DkSelectOption[]>(() => driversByCategory[storeForm.category])

const tlsModeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.tlsModeAuto'), value: 'auto' },
  { label: t('site.topology.tlsModeDisable'), value: 'disable' },
  { label: t('site.topology.tlsModeInsecure'), value: 'insecure' },
  { label: t('site.topology.tlsModeVerifyFull'), value: 'verify-full' },
])

const storeUploadModeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.uploadModeInherit'), value: '' },
  { label: t('site.topology.uploadModeAuto'), value: 'auto' },
  { label: t('site.topology.uploadModeProxy'), value: 'proxy' },
  { label: t('site.topology.uploadModeDirect'), value: 'direct' },
])

const storeSseOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.sseNone'), value: '' },
  { label: 'SSE-S3 (AES256)', value: 'AES256' },
  { label: 'AWS KMS (aws:kms)', value: 'aws:kms' },
])

const isFormS3 = computed(() => ['s3', 'r2', 'minio'].includes(storeForm.driver))
const isFormLocalPath = computed(() => ['sqlite', 'local', 'embedded'].includes(storeForm.driver))
const isFormMemory = computed(() => storeForm.driver === 'memory')

function applyCategorySelection(cat: StoreCategoryKey) {
  storeForm.category = cat
  const list = driversByCategory[cat]
  const first = list[0]?.value ?? 's3'
  if (!list.some(item => item.value === storeForm.driver)) {
    applyDriverSelection(first)
  }
}

function applyDriverSelection(drv: string) {
  const meta = classifyDriverMeta(drv)
  storeForm.driver = meta.canonical
  storeForm.kind = meta.kind
  storeForm.locality = meta.locality
  storeForm.category = meta.kind
  if (['s3', 'r2', 'minio'].includes(meta.canonical) && !storeForm.pathStyleTouched) {
    storeForm.pathStyle = inferSmartPathStyle(meta.canonical, storeForm.uri)
  }
}

function onStoreUriChanged(val: string) {
  storeForm.uri = val
  if (isFormS3.value && !storeForm.pathStyleTouched) {
    storeForm.pathStyle = inferSmartPathStyle(storeForm.driver, val)
  }
}

function openCreateStore() {
  storeEditingExisting.value = false
  storeForm.id = ''
  storeForm.label = ''
  storeForm.category = 'blob'
  storeForm.driver = 's3'
  storeForm.kind = 'blob'
  storeForm.locality = 'network_shared'
  storeForm.uri = ''
  storeForm.path = ''
  storeForm.database = ''
  storeForm.region = 'auto'
  storeForm.username = ''
  storeForm.password = ''
  storeForm.hasSavedSecret = false
  storeForm.hasSavedTlsKey = false
  storeForm.pathStyle = true
  storeForm.pathStyleTouched = false
  storeForm.autoCreateBucket = true
  storeForm.uploadMode = ''
  storeForm.publicBaseUrl = ''
  storeForm.softQuotaGb = ''
  storeForm.sse = ''
  storeForm.tlsMode = 'auto'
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
  const meta = classifyDriverMeta(store.driver)
  const opts = store.options ?? {}
  storeForm.id = store.id
  storeForm.label = opts.label ?? ''
  storeForm.category = store.kind
  storeForm.driver = meta.canonical
  storeForm.kind = store.kind
  storeForm.locality = store.locality
  const localPath = ['sqlite', 'local', 'embedded'].includes(meta.canonical)
  storeForm.uri = !localPath && store.target !== '<redacted>' ? store.target ?? '' : ''
  storeForm.path = localPath ? store.target ?? '' : ''
  storeForm.database = store.database || opts.bucket || ''
  storeForm.region = opts.region || 'auto'
  storeForm.username = store.username || opts.accessKeyId || ''
  storeForm.password = ''
  storeForm.hasSavedSecret = Boolean(store.hasSecret)
  storeForm.hasSavedTlsKey = Boolean(store.hasTlsKey)
  storeForm.pathStyleTouched = typeof opts.pathStyle === 'string'
  storeForm.pathStyle = opts.pathStyle
    ? opts.pathStyle === 'true' || opts.pathStyle === '1'
    : inferSmartPathStyle(meta.canonical, storeForm.uri)
  storeForm.autoCreateBucket = opts.autoCreateBucket ? opts.autoCreateBucket === 'true' : false
  const rawUploadMode = opts.uploadMode ?? ''
  storeForm.uploadMode = rawUploadMode === 'auto' || rawUploadMode === 'proxy' || rawUploadMode === 'direct' ? rawUploadMode : ''
  storeForm.publicBaseUrl = opts.publicBaseUrl ?? ''
  storeForm.softQuotaGb = opts.softQuotaGb ?? ''
  const rawSse = opts.sse ?? ''
  storeForm.sse = rawSse === 'AES256' || rawSse === 'aws:kms' ? rawSse : ''
  const rawTls = opts.tlsMode ?? 'auto'
  storeForm.tlsMode = rawTls === 'disable' || rawTls === 'insecure' || rawTls === 'verify-full' ? rawTls : 'auto'
  storeForm.tlsCa = ''
  storeForm.tlsCert = ''
  storeForm.tlsKey = ''
  storeForm.maxPoolSize = store.maxPoolSize ? String(store.maxPoolSize) : ''
  storeForm.timeout = store.timeout ?? ''
  const extraOpts: Record<string, string> = {}
  for (const [k, v] of Object.entries(opts)) {
    if (!MANAGED_OPTION_KEYS.has(k) && v !== '********') {
      extraOpts[k] = v
    }
  }
  storeForm.options = mappingRows(extraOpts)
  storeForm.changeNote = ''
  probeResult.value = null
  storeDrawerOpen.value = true
}

function buildEndpointPayload(): StorageEndpointInput {
  const extraOptions = mappingValues(storeForm.options) ?? {}
  const options: Record<string, string> = { ...extraOptions }
  if (storeForm.label.trim()) {
    options.label = storeForm.label.trim()
  }
  if (!isFormLocalPath.value && !isFormMemory.value && storeForm.tlsMode !== 'auto') {
    options.tlsMode = storeForm.tlsMode
  }
  if (isFormS3.value) {
    const bucket = storeForm.database.trim()
    const region = storeForm.region.trim() || 'auto'
    if (bucket) options.bucket = bucket
    if (region) options.region = region
    if (storeForm.username.trim()) options.accessKeyId = storeForm.username.trim()
    options.pathStyle = String(storeForm.pathStyle)
    if (storeForm.autoCreateBucket) options.autoCreateBucket = 'true'
    if (storeForm.uploadMode) options.uploadMode = storeForm.uploadMode
    if (storeForm.publicBaseUrl.trim()) options.publicBaseUrl = storeForm.publicBaseUrl.trim()
    if (storeForm.softQuotaGb.trim()) options.softQuotaGb = storeForm.softQuotaGb.trim()
    if (storeForm.sse) options.sse = storeForm.sse
  }
  const poolSize = storeForm.maxPoolSize.trim() ? Number.parseInt(storeForm.maxPoolSize, 10) : undefined
  return {
    id: storeForm.id.trim() || undefined,
    driver: storeForm.driver,
    kind: storeForm.kind,
    locality: storeForm.locality,
    uri: !isFormLocalPath.value && !isFormMemory.value ? (storeForm.uri.trim() || undefined) : undefined,
    path: isFormLocalPath.value ? (storeForm.path.trim() || undefined) : undefined,
    database: !isFormLocalPath.value && !isFormMemory.value ? (storeForm.database.trim() || undefined) : undefined,
    username: !isFormLocalPath.value && !isFormMemory.value ? (storeForm.username.trim() || undefined) : undefined,
    password: storeForm.password || undefined,
    tlsCa: storeForm.tlsCa.trim() || undefined,
    tlsCert: storeForm.tlsCert.trim() || undefined,
    tlsKey: storeForm.tlsKey.trim() || undefined,
    maxPoolSize: Number.isFinite(poolSize) ? poolSize : undefined,
    timeout: storeForm.timeout.trim() || undefined,
    options: Object.keys(options).length > 0 ? options : undefined,
  }
}

const editingStoreTarget = computed<StorageStoreSummary | null>(() => {
  if (!storeEditingExisting.value) return null
  return topology.value?.stores.find(s => s.id === storeForm.id) ?? null
})
const editingStoreInUse = computed(() => (editingStoreTarget.value?.usedBy?.length ?? 0) > 0)
const editingStoreIsControl = computed(
  () => storeEditingExisting.value && Boolean(topology.value?.bindings?.config) && storeForm.id === topology.value?.bindings?.config,
)

function jumpToControlMigration() {
  storeDrawerOpen.value = false
  activeTab.value = 'pools'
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
    if (err instanceof HighSecCancelledError) return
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
    if (err instanceof HighSecCancelledError) return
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
    if (err instanceof HighSecCancelledError) return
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
  shadowVerify: true,
  includeBlobs: false,
  throttleMiBps: '',
})
const roleTargets = computed<DkSelectOption[]>(() => [
  { value: 'default', label: t('site.topology.roleTarget_default') },
  { value: 'jobs', label: t('site.topology.roleTarget_jobs') },
  { value: 'audit', label: t('site.topology.roleTarget_audit') },
  { value: 'blob', label: t('site.topology.roleTarget_blob') },
])
const isBlobMigrationScope = computed(() =>
  (migrationForm.scopeKind === 'role' && migrationForm.target === 'blob')
  || migrationForm.scopeKind === 'domain_blob',
)
watch(() => [migrationForm.scopeKind, migrationForm.target], ([kind, prevTarget], [oldKind]) => {
  if (kind !== oldKind) {
    migrationForm.target = kind === 'role' ? 'default' : ''
  } else if (!prevTarget) {
    return
  }
  migrationForm.targetStoreId = ''
})
const startingMigration = ref(false)
const controllingMigration = ref(false)
const inspectedMigrationId = ref<string | null>(null)
const inspectedMigration = ref<StorageMigrationStatus | null>(null)
let pollTimer: ReturnType<typeof setTimeout> | undefined
let migrationRead: AbortController | undefined
const ACTIVE_MIGRATION_STATES = new Set([
  'pending',
  'preparing',
  'copying',
  'catching_up',
  'freezing',
  'verifying',
  'cutting_over',
])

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
  if (!canWrite.value || !topology.value || !migrationForm.target.trim() || !migrationForm.targetStoreId) return
  startingMigration.value = true
  try {
    const throttleNum = migrationForm.throttleMiBps.trim() ? Number.parseFloat(migrationForm.throttleMiBps.trim()) : 0
    const throttleBytesPerSec = Number.isFinite(throttleNum) && throttleNum > 0
      ? Math.round(throttleNum * 1024 * 1024)
      : undefined
    const created = await api.startStorageMigration({
      scopeKind: migrationForm.scopeKind,
      target: migrationForm.target.trim(),
      targetStoreId: migrationForm.targetStoreId,
      copyOnly: migrationForm.copyOnly,
      shadowVerify: migrationForm.shadowVerify,
      includeBlobs: migrationForm.includeBlobs,
      throttleBytesPerSec,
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

async function runMigrationControl(action: StorageMigrationAction) {
  if (!canWrite.value || !inspectedMigration.value) return
  controllingMigration.value = true
  try {
    const updated = await api.controlStorageMigration(inspectedMigration.value.id, { action })
    inspectedMigration.value = updated
    toast.success(t('site.topology.migrationControlSuccess', { action }))
    await Promise.all([migrationsQ.refetch(), topologyQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.topology.migrationControlFailed'))
  } finally {
    controllingMigration.value = false
  }
}

function migrationTone(state: string): 'success' | 'danger' | 'warning' | 'info' {
  if (state === 'completed') return 'success'
  if (state === 'failed' || state === 'canceled') return 'danger'
  if (state === 'freezing' || state === 'cutting_over' || state === 'paused' || state === 'rolled_back') return 'warning'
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

const scopeKindOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.topology.scope_role'), value: 'role' },
  { label: t('site.topology.scope_group'), value: 'group' },
  { label: t('site.topology.scope_extension'), value: 'extension' },
  { label: t('site.topology.scope_domain_blob'), value: 'domain_blob' },
])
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

    <HighSecSessionBanner :description="t('site.topology.highSecDesc')" />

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

      <!-- Tab 3: Autonomous Storage Pools, Node Health & Keyring -->
      <template v-else-if="activeTab === 'pools'">
        <SiteStoragePoolsTab
          v-if="topology"
          :topology="topology"
          :can-write="canWrite"
          @refreshed="topologyQ.refetch()"
        />
      </template>

      <!-- Tab 4: Dynamic Cache, Upload & Async Quota Governance -->
      <template v-else-if="activeTab === 'quotas'">
        <SiteQuotaGovernanceTab :can-write="canWrite" />
      </template>

      <!-- Tab 5: Cross-Engine Migrations v2 -->
      <template v-else-if="activeTab === 'migrations'">
        <DkStack as="header" direction="row" align="center" justify="between" gap="sm" wrap>
          <DkText as="h2" variant="section-title">{{ t('site.topology.tabMigrations') }}</DkText>
          <DkButton
            v-if="canWrite && topology"
            variant="maintenance"
            icon="arrow-right-left"
            size="sm"
            @click="startMigrationOpen = true"
          >
            {{ t('site.topology.startMigration') }}
          </DkButton>
        </DkStack>

        <DkBanner
          v-if="clusterMode === 'stateless_ha'"
          tone="info"
          icon="shield-check"
          :title="t('site.topology.migrationHaFencedTitle')"
        >
          {{ t('site.topology.migrationHaFencedDesc') }}
          <template #actions>
            <DkBadge tone="primary" icon="shield-check">{{ te(null, 'stateless_ha') }}</DkBadge>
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
              v-if="canWrite && ACTIVE_MIGRATION_STATES.has(inspectedMigration.state)"
              variant="tonal"
              size="sm"
              :loading="controllingMigration"
              @click="runMigrationControl('pause')"
            >
              {{ t('site.topology.actionPause') }}
            </DkButton>
            <DkButton
              v-if="canWrite && inspectedMigration.state === 'paused'"
              variant="filled"
              size="sm"
              :loading="controllingMigration"
              @click="runMigrationControl('resume')"
            >
              {{ t('site.topology.actionResume') }}
            </DkButton>
            <DkButton
              v-if="canWrite && (ACTIVE_MIGRATION_STATES.has(inspectedMigration.state) || inspectedMigration.state === 'paused')"
              variant="text"
              size="sm"
              :loading="controllingMigration"
              @click="runMigrationControl('cancel')"
            >
              {{ t('site.topology.actionCancel') }}
            </DkButton>
            <DkButton
              v-if="canWrite && inspectedMigration.canRollback"
              variant="warning"
              size="sm"
              icon="rotate-ccw"
              :loading="controllingMigration"
              @click="runMigrationControl('rollback')"
            >
              {{ t('site.topology.actionRollback') }}
            </DkButton>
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

      <!-- Tab 6: Panoramic Backups & Sanitized Environment Cloning -->
      <template v-else-if="activeTab === 'lifecycle'">
        <SiteDataLifecycleTab
          v-if="topology"
          :topology="topology"
          :can-write="canWrite"
          @refreshed="topologyQ.refetch()"
        />
      </template>

      <!-- Tab 7: High-Sec Read-Only Data Explorer -->
      <template v-else-if="activeTab === 'explorer'">
        <SiteDataExplorerTab />
      </template>
    </DkStageTransition>

    <!-- Upsert Store Drawer with Smart Driver Form & 5-Stage Diagnostic Probe -->
    <DkDrawer
      v-model:open="storeDrawerOpen"
      :title="storeEditingExisting ? t('site.topology.editStoreTitle', { id: storeForm.id }) : t('site.topology.addStore')"
      width="lg"
    >
      <DkStack gap="md">
        <DkBanner
          v-if="editingStoreIsControl"
          tone="warning"
          icon="shield-alert"
          :title="t('site.topology.controlStoreTier0Title')"
        >
          {{ t('site.topology.controlStoreTier0Desc') }}
          <template #actions>
            <DkButton variant="tonal" size="sm" icon="arrow-right-left" @click="jumpToControlMigration">
              {{ t('site.topology.jumpToControlMigration') }}
            </DkButton>
          </template>
        </DkBanner>

        <DkBanner
          v-else-if="editingStoreInUse && editingStoreTarget"
          tone="info"
          icon="lock"
        >
          {{ t('site.topology.storeInUseKindLocked', { bindings: (editingStoreTarget.usedBy ?? []).join(', ') }) }}
        </DkBanner>

        <DkGrid cols="auto" min-item-width="180px" gap="md">
          <DkField
            v-model="storeForm.id"
            :label="t('site.topology.fieldStoreId')"
            :disabled="storeEditingExisting"
            placeholder="ml-rustfs-s3"
            :required="true"
          />
          <DkField
            v-model="storeForm.label"
            :label="t('site.topology.fieldDisplayName')"
            :placeholder="t('site.topology.fieldDisplayNamePlaceholder')"
          />
        </DkGrid>

        <DkGrid cols="auto" min-item-width="180px" gap="md">
          <DkSelect
            :model-value="storeForm.category"
            :label="t('site.topology.fieldKind')"
            :disabled="editingStoreInUse"
            :options="storeCategoryOptions"
            @update:model-value="v => applyCategorySelection(v as StoreCategoryKey)"
          />
          <DkSelect
            :model-value="storeForm.driver"
            :label="t('site.topology.fieldDriver')"
            :options="[...filteredDriverOptions]"
            @update:model-value="v => applyDriverSelection(v)"
          />
        </DkGrid>

        <!-- Local Filesystem / SQLite / Embedded Search -->
        <template v-if="isFormLocalPath">
          <DkField
            v-model="storeForm.path"
            :label="t('site.topology.fieldPath')"
            placeholder="/data/blobs"
          />
        </template>

        <!-- S3 / R2 / MinIO / RustFS Dedicated Smart Panel -->
        <template v-else-if="isFormS3">
          <DkField
            :model-value="storeForm.uri"
            :label="t('site.topology.fieldS3Endpoint')"
            placeholder="http://nat1.materiallib.com:9000"
            @update:model-value="onStoreUriChanged"
          />
          <DkGrid cols="auto" min-item-width="160px" gap="md">
            <DkField
              v-model="storeForm.database"
              :label="t('site.topology.fieldBucket')"
              placeholder="dokidoki"
              :required="true"
            />
            <DkField
              v-model="storeForm.region"
              :label="t('site.topology.fieldRegion')"
              placeholder="auto"
            />
          </DkGrid>
          <DkGrid cols="auto" min-item-width="180px" gap="md">
            <DkField
              v-model="storeForm.username"
              label="Access Key ID"
              :required="true"
            />
            <DkStack gap="xs">
              <DkField
                v-model="storeForm.password"
                type="password"
                label="Secret Access Key"
                :placeholder="storeForm.hasSavedSecret ? t('site.topology.savedSecretPlaceholder') : ''"
              />
              <DkBadge v-if="storeForm.hasSavedSecret" tone="success" icon="lock" size="sm">
                {{ t('site.topology.savedSecretBadge') }}
              </DkBadge>
            </DkStack>
          </DkGrid>

          <DkSwitch
            :model-value="storeForm.pathStyle"
            :label="t('site.topology.fieldPathStyle')"
            @update:model-value="v => { storeForm.pathStyle = v; storeForm.pathStyleTouched = true }"
          />
          <DkSwitch
            v-model="storeForm.autoCreateBucket"
            :label="t('site.topology.fieldAutoCreateBucket')"
          />

          <DkSelect
            :model-value="storeForm.uploadMode"
            :label="t('site.topology.fieldUploadMode')"
            :options="storeUploadModeOptions"
            @update:model-value="v => { storeForm.uploadMode = (v === 'auto' || v === 'proxy' || v === 'direct' ? v : '') }"
          />
          <DkText as="p" variant="caption" tone="muted">
            {{ t('site.topology.uploadModeHelper') }}
          </DkText>

          <DkGrid cols="auto" min-item-width="160px" gap="md">
            <DkField
              v-model="storeForm.softQuotaGb"
              type="number"
              :label="t('site.topology.fieldSoftQuotaGb')"
              placeholder="500"
            />
            <DkField
              v-model="storeForm.publicBaseUrl"
              :label="t('site.topology.fieldPublicBaseUrl')"
              placeholder="https://cdn.example.com"
            />
            <DkSelect
              :model-value="storeForm.sse"
              :label="t('site.topology.fieldSse')"
              :options="storeSseOptions"
              @update:model-value="v => { storeForm.sse = (v === 'AES256' || v === 'aws:kms' ? v : '') }"
            />
          </DkGrid>
        </template>

        <!-- Network Databases, Cache, Event Bus & Search Engines -->
        <template v-else-if="!isFormMemory">
          <DkField
            v-model="storeForm.uri"
            :label="t('site.topology.fieldUri')"
            placeholder="postgres://host:5432/dokidoki"
          />
          <DkGrid cols="auto" min-item-width="160px" gap="md">
            <DkField
              v-if="storeForm.driver !== 'nats'"
              v-model="storeForm.database"
              :label="t('site.topology.fieldDatabase')"
            />
            <DkField
              v-if="storeForm.driver !== 'meilisearch'"
              v-model="storeForm.username"
              :label="t('site.topology.fieldUsername')"
            />
            <DkStack gap="xs">
              <DkField
                v-model="storeForm.password"
                type="password"
                :label="t('site.topology.fieldPassword')"
                :placeholder="storeForm.hasSavedSecret ? t('site.topology.savedSecretPlaceholder') : ''"
              />
              <DkBadge v-if="storeForm.hasSavedSecret" tone="success" icon="lock" size="sm">
                {{ t('site.topology.savedSecretBadge') }}
              </DkBadge>
            </DkStack>
          </DkGrid>
        </template>

        <!-- Flexible 4-Tier TLS & Connection Pool -->
        <template v-if="!isFormMemory">
          <DkGrid cols="auto" min-item-width="160px" gap="md">
            <DkSelect
              v-if="!isFormLocalPath"
              :model-value="storeForm.tlsMode"
              :label="t('site.topology.fieldTlsMode')"
              :options="tlsModeOptions"
              @update:model-value="v => { storeForm.tlsMode = (v === 'disable' || v === 'insecure' || v === 'verify-full' ? v : 'auto') }"
            />
            <DkField
              v-if="!isFormLocalPath"
              v-model="storeForm.maxPoolSize"
              type="number"
              :label="t('site.topology.fieldMaxPoolSize')"
              placeholder="32"
            />
            <DkField
              v-model="storeForm.timeout"
              :label="t('site.topology.fieldTimeout')"
              placeholder="5s"
            />
          </DkGrid>

          <details v-if="!isFormLocalPath" class="dk-tls-fields">
            <summary>{{ t('site.topology.tls') }}</summary>
            <DkStack gap="md" class="dk-tls-fields__body">
              <DkField v-model="storeForm.tlsCa" type="textarea" :rows="3" :label="t('site.topology.tlsCa')" />
              <DkField v-model="storeForm.tlsCert" type="textarea" :rows="3" :label="t('site.topology.tlsCert')" />
              <DkField
                v-model="storeForm.tlsKey"
                type="password"
                :label="t('site.topology.tlsKey')"
                :placeholder="storeForm.hasSavedTlsKey ? t('site.topology.savedSecretPlaceholder') : ''"
                autocomplete="off"
              />
            </DkStack>
          </details>
        </template>

        <details class="dk-tls-fields">
          <summary>{{ t('site.topology.fieldOptionsJson') }}</summary>
          <DkStack gap="sm" class="dk-tls-fields__body">
            <SiteMappingEditor v-model="storeForm.options" :label="t('site.topology.fieldOptionsJson')" />
          </DkStack>
        </details>
        <DkText v-if="!validMapping(storeForm.options)" as="p" variant="caption" tone="danger" role="alert">
          {{ t('site.topology.mappingInvalid') }}
        </DkText>

        <DkField
          v-model="storeForm.changeNote"
          :label="t('site.common.auditReason')"
          :maxlength="300"
        />

        <!-- 5-Stage Human-Readable Connectivity Probe Result -->
        <DkBanner
          v-if="probeResult"
          :tone="probeResult.reachable ? 'success' : 'danger'"
          :title="probeResult.reachable ? t('site.topology.probeOk') : t('site.topology.probeFail')"
        >
          {{ probeResult.driver }} · {{ probeResult.latencyMs }} ms
          <template v-if="probeResult.hint"> — {{ probeResult.hint }}</template>
          <template v-else-if="probeResult.error"> — {{ probeResult.error }}</template>
          <template #actions>
            <DkBadge :tone="probeResult.reachable ? 'success' : 'danger'" size="sm">
              {{ probeResult.reachable ? t('site.topology.probeOk') : t('site.topology.probeFail') }}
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
          :options="storeOptions(isBlobMigrationScope ? 'blob' : 'default')"
          :placeholder="t('site.topology.selectStorePlaceholder')"
        />
        <DkField
          v-model="migrationForm.throttleMiBps"
          type="number"
          :label="t('site.topology.fieldThrottleMiBps')"
          placeholder="32 (optional)"
        />
        <DkSwitch
          v-model="migrationForm.copyOnly"
          :label="t('site.topology.fieldCopyOnly')"
        />
        <DkSwitch
          v-model="migrationForm.shadowVerify"
          :label="t('site.topology.fieldShadowVerify')"
        />
        <DkSwitch
          v-model="migrationForm.includeBlobs"
          :label="t('site.topology.fieldIncludeBlobs')"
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
  background: var(--dk-surface-subtle);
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
  background: var(--dk-surface-subtle);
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
  background: var(--dk-surface-subtle);
}

.dk-save-panel {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--dk-space-4);
  padding: var(--dk-card-pad-md);
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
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
