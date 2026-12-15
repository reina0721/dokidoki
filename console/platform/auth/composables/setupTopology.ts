import type {
  SetupEndpointInput,
  SetupProbeResult,
  SetupStoreSummary,
  SetupTopologyResponse,
} from './useAuth.ts'

export type SetupEndpointCategory =
  | 'datastore'
  | 'blob'
  | 'cache'
  | 'pubsub'
  | 'search'
  | 'ratelimit'

export type SetupRoleKey =
  | 'config'
  | 'default'
  | 'jobs'
  | 'audit'
  | 'blob'
  | 'cache'
  | 'pubsub'
  | 'search'
  | 'ratelimit'

export type SetupInputMode = 'structured' | 'uri'

export interface SetupSlotDraft {
  storeId: string
  driver: string
  inputMode: SetupInputMode
  host: string
  port: string
  path: string
  uri: string
  database: string
  username: string
  password: string
  region: string
  pathStyle: boolean
  pathStyleTouched: boolean
  autoCreateBucket: boolean
  uploadMode: '' | 'auto' | 'proxy' | 'direct'
  publicBaseUrl: string
  sse: '' | 'AES256' | 'aws:kms'
  sslMode: string
  tlsCa: string
  tlsCert: string
  tlsKey: string
  maxPoolSize: string
  timeout: string
}

export interface SetupSlotProbeState {
  loading: boolean
  result?: SetupProbeResult
  error?: string
}

export const SETUP_DRIVER_OPTIONS: Record<
  SetupEndpointCategory,
  readonly { value: string; label: string }[]
> = {
  datastore: [
    { value: 'sqlite', label: 'SQLite (Embedded)' },
    { value: 'postgres', label: 'PostgreSQL' },
    { value: 'mongodb', label: 'MongoDB' },
  ],
  blob: [
    { value: 'local', label: 'Local Filesystem' },
    { value: 's3', label: 'S3 Compatible (S3 / R2 / MinIO / RustFS)' },
    { value: 'r2', label: 'Cloudflare R2' },
    { value: 'minio', label: 'MinIO / RustFS' },
  ],
  cache: [
    { value: 'memory', label: 'Memory (In-Process W-TinyLFU)' },
    { value: 'redis', label: 'Redis' },
    { value: 'valkey', label: 'Valkey' },
  ],
  pubsub: [
    { value: 'memory', label: 'Memory (In-Process)' },
    { value: 'redis', label: 'Redis Pub/Sub' },
    { value: 'nats', label: 'NATS' },
  ],
  search: [
    { value: 'embedded', label: 'Embedded Persistent Index' },
    { value: 'meilisearch', label: 'Meilisearch' },
    { value: 'opensearch', label: 'OpenSearch / Elasticsearch' },
  ],
  ratelimit: [
    { value: 'memory', label: 'Memory (In-Process Sliding Window)' },
    { value: 'redis', label: 'Redis Sliding Window' },
    { value: 'valkey', label: 'Valkey Sliding Window' },
  ],
}

export function defaultPortForDriver(driver: string): string {
  switch (driver.trim().toLowerCase()) {
    case 'postgres':
      return '5432'
    case 'mongodb':
      return '27017'
    case 'redis':
    case 'valkey':
      return '6379'
    case 'nats':
      return '4222'
    case 'minio':
      return '9000'
    case 'meilisearch':
      return '7700'
    case 'opensearch':
      return '9200'
    default:
      return ''
  }
}

export function isLocalOrEmbeddedDriver(driver: string): boolean {
  const drv = driver.trim().toLowerCase()
  return drv === 'sqlite' || drv === 'local' || drv === 'embedded'
}

export function isInProcessMemoryDriver(driver: string): boolean {
  return driver.trim().toLowerCase() === 'memory'
}

export function shouldDefaultS3PathStyle(driver: string, rawEndpoint: string): boolean {
  const drv = driver.trim().toLowerCase()
  if (drv === 'minio' || drv === 'rustfs') return true
  const trimmed = rawEndpoint.trim()
  if (!trimmed) return false
  try {
    const parsed = new URL(trimmed.includes('://') ? trimmed : `http://${trimmed}`)
    const host = parsed.hostname.toLowerCase()
    if (!host) return false
    if (parsed.port && parsed.port !== '80' && parsed.port !== '443') {
      return true
    }
    if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(host) || host.includes(':') || !host.includes('.')) {
      return true
    }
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

export function supportsStructuredHostFields(driver: string): boolean {
  const drv = driver.trim().toLowerCase()
  return (
    drv === 'postgres'
    || drv === 'mongodb'
    || drv === 'redis'
    || drv === 'valkey'
    || drv === 'nats'
    || drv === 'meilisearch'
    || drv === 'opensearch'
  )
}

export function composeUriFromStructured(draft: SetupSlotDraft): string {
  const drv = draft.driver.trim().toLowerCase()
  const host = draft.host.trim()
  if (!host) return draft.uri.trim()
  const port = draft.port.trim() || defaultPortForDriver(drv)
  const hostPort = port ? `${host}:${port}` : host
  const user = draft.username.trim()
  const pass = draft.password
  const auth = user
    ? pass
      ? `${encodeURIComponent(user)}:${encodeURIComponent(pass)}@`
      : `${encodeURIComponent(user)}@`
    : pass && (drv === 'redis' || drv === 'valkey')
      ? `:${encodeURIComponent(pass)}@`
      : ''

  const wantTls = (
    draft.sslMode === 'require'
    || draft.sslMode === 'insecure'
    || draft.sslMode === 'verify-full'
  )

  if (drv === 'postgres') {
    const db = encodeURIComponent(draft.database.trim() || 'dokidoki')
    const ssl = draft.sslMode === 'insecure' ? 'require' : (draft.sslMode.trim() || 'prefer')
    return `postgres://${auth}${hostPort}/${db}?sslmode=${encodeURIComponent(ssl)}`
  }
  if (drv === 'mongodb') {
    const db = draft.database.trim()
    const pathPart = db ? `/${encodeURIComponent(db)}` : ''
    return `mongodb://${auth}${hostPort}${pathPart}`
  }
  if (drv === 'redis' || drv === 'valkey') {
    const dbIndex = /^\d+$/.test(draft.database.trim()) ? draft.database.trim() : '0'
    const scheme = wantTls ? 'rediss' : 'redis'
    return `${scheme}://${auth}${hostPort}/${dbIndex}`
  }
  if (drv === 'nats') {
    const scheme = wantTls ? 'tls' : 'nats'
    return `${scheme}://${auth}${hostPort}`
  }
  if (drv === 'meilisearch' || drv === 'opensearch') {
    const scheme = wantTls ? 'https' : 'http'
    return `${scheme}://${hostPort}`
  }
  return draft.uri.trim()
}

export function hydrateStructuredFromUri(draft: SetupSlotDraft): SetupSlotDraft {
  const raw = draft.uri.trim()
  if (!raw || !supportsStructuredHostFields(draft.driver)) {
    return draft
  }
  try {
    const parsed = new URL(raw)
    const next: SetupSlotDraft = { ...draft }
    if (parsed.hostname) next.host = parsed.hostname
    if (parsed.port) next.port = parsed.port
    else if (!next.port) next.port = defaultPortForDriver(draft.driver)
    if (parsed.username) next.username = decodeURIComponent(parsed.username)
    if (parsed.password) next.password = decodeURIComponent(parsed.password)
    const cleanPath = parsed.pathname.replace(/^\/+/, '')
    if (cleanPath) {
      next.database = decodeURIComponent(cleanPath)
    }
    const sslMode = parsed.searchParams.get('sslmode')
    if (sslMode) next.sslMode = sslMode
    return next
  } catch {
    return draft
  }
}

export function isLoopbackRemoteDraft(draft: SetupSlotDraft): boolean {
  const drv = draft.driver.trim().toLowerCase()
  if (isLocalOrEmbeddedDriver(drv) || isInProcessMemoryDriver(drv)) {
    return false
  }
  let hostname = ''
  if (draft.inputMode === 'structured' && supportsStructuredHostFields(drv) && draft.host.trim()) {
    hostname = draft.host.trim().toLowerCase()
  } else if (draft.uri.trim()) {
    try {
      hostname = new URL(draft.uri.trim()).hostname.toLowerCase()
    } catch {
      const m = /\/\/(?:[^/@]+@)?(\[::1\]|127\.0\.0\.1|localhost)(?:[:/?]|$)/i.exec(draft.uri.trim())
      hostname = (m?.[1] ?? '').toLowerCase()
    }
  }
  return hostname === '127.0.0.1' || hostname === 'localhost' || hostname === '::1' || hostname === '[::1]'
}

function makeBaseDraft(overrides: Partial<SetupSlotDraft> & Pick<SetupSlotDraft, 'storeId' | 'driver'>): SetupSlotDraft {
  return {
    inputMode: 'structured',
    host: '',
    port: defaultPortForDriver(overrides.driver),
    path: '',
    uri: '',
    database: '',
    username: '',
    password: '',
    region: '',
    pathStyle: shouldDefaultS3PathStyle(overrides.driver, overrides.uri ?? ''),
    pathStyleTouched: false,
    autoCreateBucket: true,
    uploadMode: 'auto',
    publicBaseUrl: '',
    sse: '',
    sslMode: 'prefer',
    tlsCa: '',
    tlsCert: '',
    tlsKey: '',
    maxPoolSize: '',
    timeout: '',
    ...overrides,
  }
}

export function createDefaultDrafts(): Record<SetupRoleKey, SetupSlotDraft> {
  return {
    config: makeBaseDraft({
      storeId: 'setup_config',
      driver: 'sqlite',
      path: './data/control.db',
      database: 'dokidoki_control',
    }),
    default: makeBaseDraft({
      storeId: 'setup_default',
      driver: 'sqlite',
      path: './data/data.db',
      database: 'dokidoki',
    }),
    jobs: makeBaseDraft({
      storeId: 'setup_jobs',
      driver: 'sqlite',
      path: './data/jobs.db',
      database: 'dokidoki_jobs',
    }),
    audit: makeBaseDraft({
      storeId: 'setup_audit',
      driver: 'sqlite',
      path: './data/audit.db',
      database: 'dokidoki_audit',
    }),
    blob: makeBaseDraft({
      storeId: 'setup_blob',
      driver: 'local',
      inputMode: 'uri',
      path: './data/blobs',
      region: 'auto',
    }),
    cache: makeBaseDraft({
      storeId: 'setup_cache',
      driver: 'memory',
      host: 'redis',
      port: '6379',
      database: '0',
      uri: 'redis://redis:6379/0',
    }),
    pubsub: makeBaseDraft({
      storeId: 'setup_pubsub',
      driver: 'memory',
      host: 'redis',
      port: '6379',
      database: '1',
      uri: 'redis://redis:6379/1',
    }),
    search: makeBaseDraft({
      storeId: 'setup_search',
      driver: 'embedded',
      path: './data/search',
      host: 'meilisearch',
      port: '7700',
      uri: 'http://meilisearch:7700',
    }),
    ratelimit: makeBaseDraft({
      storeId: 'setup_ratelimit',
      driver: 'memory',
      host: 'redis',
      port: '6379',
      database: '2',
      uri: 'redis://redis:6379/2',
    }),
  }
}

export function resolveStoreForRole(
  topo: SetupTopologyResponse | null,
  role: SetupRoleKey,
): SetupStoreSummary | undefined {
  const bindings = topo?.topology?.bindings
  const stores = topo?.topology?.stores ?? []
  const storeId = bindings?.[role]
  if (!storeId) return undefined
  return stores.find(s => s.id === storeId)
}

export function resolveEffectiveUri(draft: SetupSlotDraft): string {
  if (draft.inputMode === 'structured' && supportsStructuredHostFields(draft.driver)) {
    return composeUriFromStructured(draft)
  }
  return draft.uri.trim()
}

export function buildSetupEndpointInput(
  draft: SetupSlotDraft,
  category: SetupEndpointCategory,
  includeStoreId = false,
): SetupEndpointInput {
  const driver = draft.driver.trim().toLowerCase()
  const baseId = includeStoreId ? draft.storeId : undefined
  const poolNum = draft.maxPoolSize.trim() ? Number.parseInt(draft.maxPoolSize.trim(), 10) : Number.NaN
  const maxPoolSize = Number.isFinite(poolNum) && poolNum > 0 ? poolNum : undefined
  const timeout = draft.timeout.trim() || undefined
  const tlsFields = {
    tlsCa: draft.tlsCa.trim() || undefined,
    tlsCert: draft.tlsCert.trim() || undefined,
    tlsKey: draft.tlsKey.trim() || undefined,
  }
  const tlsOptions: Record<string, string> = {}
  if (draft.sslMode === 'disable' || draft.sslMode === 'insecure' || draft.sslMode === 'verify-full') {
    tlsOptions.tlsMode = draft.sslMode
  }
  const withTlsOptions = (extra?: Record<string, string>): Record<string, string> | undefined => {
    const merged = { ...tlsOptions, ...extra }
    return Object.keys(merged).length > 0 ? merged : undefined
  }
  const effectiveUri = resolveEffectiveUri(draft)

  if (category === 'datastore') {
    if (driver === 'sqlite') {
      return {
        id: baseId,
        driver: 'sqlite',
        kind: 'relational',
        locality: 'embedded_local',
        path: draft.path.trim() || './data/data.db',
        timeout,
      }
    }
    if (driver === 'postgres') {
      return {
        id: baseId,
        driver: 'postgres',
        kind: 'relational',
        locality: 'network_shared',
        uri: effectiveUri,
        database: draft.database.trim() || undefined,
        username: draft.username.trim() || undefined,
        password: draft.password || undefined,
        maxPoolSize,
        timeout,
        ...tlsFields,
        options: withTlsOptions(),
      }
    }
    return {
      id: baseId,
      driver: 'mongodb',
      kind: 'document',
      locality: 'network_shared',
      uri: effectiveUri,
      database: draft.database.trim() || 'dokidoki',
      username: draft.username.trim() || undefined,
      password: draft.password || undefined,
      maxPoolSize,
      timeout,
      ...tlsFields,
      options: withTlsOptions(),
    }
  }

  if (category === 'blob') {
    if (driver === 'local') {
      return {
        id: baseId,
        driver: 'local',
        kind: 'blob',
        locality: 'embedded_local',
        path: draft.path.trim() || './data/blobs',
      }
    }
    const bucket = draft.database.trim()
    const region = draft.region.trim() || 'auto'
    const rawUri = draft.uri.trim()
    const effectivePathStyle = draft.pathStyleTouched
      ? draft.pathStyle
      : (draft.pathStyle || shouldDefaultS3PathStyle(driver, rawUri))
    const options: Record<string, string> = {
      pathStyle: String(effectivePathStyle),
    }
    if (bucket) options.bucket = bucket
    if (region) options.region = region
    if (draft.username.trim()) options.accessKeyId = draft.username.trim()
    if (draft.autoCreateBucket) options.autoCreateBucket = 'true'
    if (draft.uploadMode) options.uploadMode = draft.uploadMode
    if (draft.publicBaseUrl.trim()) options.publicBaseUrl = draft.publicBaseUrl.trim()
    if (draft.sse) options.sse = draft.sse
    return {
      id: baseId,
      driver,
      kind: 'blob',
      locality: 'network_shared',
      uri: rawUri,
      database: bucket || undefined,
      username: draft.username.trim() || undefined,
      password: draft.password || undefined,
      maxPoolSize,
      timeout,
      ...tlsFields,
      options: withTlsOptions(options),
    }
  }

  if (category === 'search') {
    if (driver === 'embedded') {
      return {
        id: baseId,
        driver: 'embedded',
        kind: 'search',
        locality: 'embedded_local',
        path: draft.path.trim() || './data/search',
      }
    }
    return {
      id: baseId,
      driver,
      kind: 'search',
      locality: 'network_shared',
      uri: effectiveUri,
      username: draft.username.trim() || undefined,
      password: draft.password || undefined,
      maxPoolSize,
      timeout,
      ...tlsFields,
      options: withTlsOptions(),
    }
  }

  // cache, pubsub, or ratelimit
  if (driver === 'memory') {
    return {
      id: baseId,
      driver: 'memory',
      kind: 'ephemeral',
      locality: 'embedded_local',
    }
  }

  return {
    id: baseId,
    driver,
    kind: 'ephemeral',
    locality: 'network_shared',
    uri: effectiveUri,
    username: draft.username.trim() || undefined,
    password: draft.password || undefined,
    maxPoolSize,
    timeout,
    ...tlsFields,
    options: withTlsOptions(),
  }
}

export function describeDraftTarget(draft: SetupSlotDraft, category: SetupEndpointCategory): string {
  const driver = draft.driver.trim().toLowerCase()
  if (isLocalOrEmbeddedDriver(driver)) {
    return draft.path.trim() || '—'
  }
  if (isInProcessMemoryDriver(driver)) {
    return 'in-process'
  }
  const rawUri = resolveEffectiveUri(draft)
  if (!rawUri) return '—'
  try {
    const u = new URL(rawUri)
    const hostPart = `${u.protocol}//${u.host}${u.pathname === '/' ? '' : u.pathname}`
    if (category === 'blob' && draft.database.trim()) {
      return `${hostPart} (${draft.database.trim()})`
    }
    if (driver === 'mongodb' && draft.database.trim() && !u.pathname.slice(1)) {
      return `${hostPart}/${draft.database.trim()}`
    }
    return hostPart
  } catch {
    return rawUri.replace(/\/\/[^/@]+@/, '//***@')
  }
}
