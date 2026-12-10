import type { SetupEndpointInput, SetupProbeResult, SetupStoreSummary, SetupTopologyResponse } from './useAuth.ts'

export type SetupEndpointCategory = 'datastore' | 'blob' | 'cache' | 'pubsub'

export interface SetupSlotDraft {
  storeId: string
  driver: string
  path: string
  uri: string
  database: string
  username: string
  password: string
  region: string
}

export interface SetupSlotProbeState {
  loading: boolean
  result?: SetupProbeResult
  error?: string
}

export const SETUP_DRIVER_OPTIONS: Record<SetupEndpointCategory, readonly { value: string; label: string }[]> = {
  datastore: [
    { value: 'sqlite', label: 'SQLite (Embedded)' },
    { value: 'postgres', label: 'PostgreSQL' },
    { value: 'mongodb', label: 'MongoDB' },
  ],
  blob: [
    { value: 'local', label: 'Local Filesystem' },
    { value: 's3', label: 'Amazon S3' },
    { value: 'r2', label: 'Cloudflare R2' },
    { value: 'minio', label: 'MinIO' },
  ],
  cache: [
    { value: 'memory', label: 'Memory (In-Process)' },
    { value: 'redis', label: 'Redis' },
    { value: 'valkey', label: 'Valkey' },
  ],
  pubsub: [
    { value: 'memory', label: 'Memory (In-Process)' },
    { value: 'redis', label: 'Redis Pub/Sub' },
    { value: 'nats', label: 'NATS' },
  ],
}

export function createDefaultDrafts(): {
  default: SetupSlotDraft
  jobs: SetupSlotDraft
  audit: SetupSlotDraft
  blob: SetupSlotDraft
  cache: SetupSlotDraft
  pubsub: SetupSlotDraft
} {
  return {
    default: {
      storeId: 'setup_default',
      driver: 'sqlite',
      path: './data/data.db',
      uri: '',
      database: 'dokidoki',
      username: '',
      password: '',
      region: '',
    },
    jobs: {
      storeId: 'setup_jobs',
      driver: 'sqlite',
      path: './data/jobs.db',
      uri: '',
      database: 'dokidoki_jobs',
      username: '',
      password: '',
      region: '',
    },
    audit: {
      storeId: 'setup_audit',
      driver: 'sqlite',
      path: './data/audit.db',
      uri: '',
      database: 'dokidoki_audit',
      username: '',
      password: '',
      region: '',
    },
    blob: {
      storeId: 'setup_blob',
      driver: 'local',
      path: './data/blobs',
      uri: '',
      database: '',
      username: '',
      password: '',
      region: 'auto',
    },
    cache: {
      storeId: 'setup_cache',
      driver: 'memory',
      path: '',
      uri: 'redis://127.0.0.1:6379/0',
      database: '',
      username: '',
      password: '',
      region: '',
    },
    pubsub: {
      storeId: 'setup_pubsub',
      driver: 'memory',
      path: '',
      uri: 'redis://127.0.0.1:6379/1',
      database: '',
      username: '',
      password: '',
      region: '',
    },
  }
}

export function resolveStoreForRole(
  topo: SetupTopologyResponse | null,
  role: 'config' | 'default' | 'jobs' | 'audit' | 'blob' | 'cache' | 'pubsub',
): SetupStoreSummary | undefined {
  const bindings = topo?.topology?.bindings
  const stores = topo?.topology?.stores ?? []
  const storeId = bindings?.[role]
  if (!storeId) return undefined
  return stores.find(s => s.id === storeId)
}

export function buildSetupEndpointInput(
  draft: SetupSlotDraft,
  category: SetupEndpointCategory,
  includeStoreId = false,
): SetupEndpointInput {
  const driver = draft.driver.trim().toLowerCase()
  const baseId = includeStoreId ? draft.storeId : undefined

  if (category === 'datastore') {
    if (driver === 'sqlite') {
      return {
        id: baseId,
        driver: 'sqlite',
        kind: 'relational',
        locality: 'embedded_local',
        path: draft.path.trim() || './data/data.db',
      }
    }
    if (driver === 'postgres') {
      return {
        id: baseId,
        driver: 'postgres',
        kind: 'relational',
        locality: 'network_shared',
        uri: draft.uri.trim(),
      }
    }
    return {
      id: baseId,
      driver: 'mongodb',
      kind: 'document',
      locality: 'network_shared',
      uri: draft.uri.trim(),
      database: draft.database.trim() || 'dokidoki',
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
    const region = draft.region.trim() || (driver === 'r2' ? 'auto' : 'us-east-1')
    const options: Record<string, string> = {}
    if (bucket) options.bucket = bucket
    if (region) options.region = region
    return {
      id: baseId,
      driver,
      kind: 'blob',
      locality: 'network_shared',
      uri: draft.uri.trim(),
      database: bucket || undefined,
      username: draft.username.trim() || undefined,
      password: draft.password || undefined,
      options: Object.keys(options).length > 0 ? options : undefined,
    }
  }

  // cache or pubsub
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
    uri: draft.uri.trim(),
    password: draft.password || undefined,
  }
}

export function describeDraftTarget(draft: SetupSlotDraft, category: SetupEndpointCategory): string {
  const driver = draft.driver.trim().toLowerCase()
  if (driver === 'sqlite' || driver === 'local') {
    return draft.path.trim() || '—'
  }
  if (driver === 'memory') {
    return 'in-process'
  }
  const rawUri = draft.uri.trim()
  if (!rawUri) return '—'
  try {
    const u = new URL(rawUri)
    const hostPart = `${u.protocol}//${u.host}${u.pathname === '/' ? '' : u.pathname}`
    if (category === 'blob' && draft.database.trim()) {
      return `${hostPart} (${draft.database.trim()})`
    }
    if (driver === 'mongodb' && draft.database.trim()) {
      return `${hostPart}/${draft.database.trim()}`
    }
    return hostPart
  } catch {
    return rawUri.replace(/\/\/[^/@]+@/, '//***@')
  }
}
