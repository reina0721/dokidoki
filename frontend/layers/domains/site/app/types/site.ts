export type SiteHttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export type SiteAdminRouteSpec = {
  readonly id: string
  readonly method: SiteHttpMethod
  readonly path: string
  readonly highSec: boolean
  readonly page:
    | '/site/runtime-config'
    | '/site/storage-topology'
    | '/site/feature-flags'
    | '/site/audit-logs'
    | '/site/system-update'
    | '/site/secrets'
    | '/site/operations'
}

/**
 * Complete registry of all 52 backend admin endpoints owned by domain.site.
 * Every route below is wired directly in useSiteApi.ts and its corresponding page/tab.
 */
export const SITE_ADMIN_ROUTES = [
  // 1. Runtime Config (6)
  { id: 'runtimeConfig.listSchemas', method: 'GET', path: '/api/v1/admin/runtime-config/schemas', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.getNamespace', method: 'GET', path: '/api/v1/admin/runtime-config/{namespace}', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.putNamespace', method: 'PUT', path: '/api/v1/admin/runtime-config/{namespace}', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.listRevisions', method: 'GET', path: '/api/v1/admin/runtime-config/{namespace}/revisions', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.rollbackNamespace', method: 'POST', path: '/api/v1/admin/runtime-config/{namespace}/rollback', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.reloadCluster', method: 'POST', path: '/api/v1/admin/runtime-config/reload', highSec: false, page: '/site/runtime-config' },

  // 2. Dynamic Storage Topology & Migrations (8)
  { id: 'topology.get', method: 'GET', path: '/api/v1/admin/runtime-config/topology', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.probeStore', method: 'POST', path: '/api/v1/admin/runtime-config/stores/probe', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.upsertStore', method: 'PUT', path: '/api/v1/admin/runtime-config/stores/{storeId}', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.deleteStore', method: 'DELETE', path: '/api/v1/admin/runtime-config/stores/{storeId}', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.updateBindings', method: 'PUT', path: '/api/v1/admin/runtime-config/bindings', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.listMigrations', method: 'GET', path: '/api/v1/admin/runtime-config/migrations', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.getMigration', method: 'GET', path: '/api/v1/admin/runtime-config/migrations/{migrationId}', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.startMigration', method: 'POST', path: '/api/v1/admin/runtime-config/migrations', highSec: false, page: '/site/storage-topology' },

  // 3. Feature Flags (5)
  { id: 'featureFlags.list', method: 'GET', path: '/api/v1/admin/feature-flags', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.create', method: 'POST', path: '/api/v1/admin/feature-flags', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.patch', method: 'PATCH', path: '/api/v1/admin/feature-flags/{key}', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.delete', method: 'DELETE', path: '/api/v1/admin/feature-flags/{key}', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.killSwitch', method: 'POST', path: '/api/v1/admin/feature-flags/{key}/kill-switch', highSec: false, page: '/site/feature-flags' },

  // 4. Audit Logs (2 — ALL High-Sec RequireBearerOnly)
  { id: 'auditLogs.list', method: 'GET', path: '/api/v1/admin/audit-logs', highSec: true, page: '/site/audit-logs' },
  { id: 'auditLogs.export', method: 'POST', path: '/api/v1/admin/audit-logs/export', highSec: true, page: '/site/audit-logs' },

  // 5. System Update (8 — 4 write routes High-Sec RequireBearerOnly)
  { id: 'systemUpdate.status', method: 'GET', path: '/api/v1/admin/system-update/status', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.getSource', method: 'GET', path: '/api/v1/admin/system-update/source', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.listOperations', method: 'GET', path: '/api/v1/admin/system-update/operations', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.check', method: 'POST', path: '/api/v1/admin/system-update/check', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.saveSource', method: 'PUT', path: '/api/v1/admin/system-update/source', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.verifySource', method: 'POST', path: '/api/v1/admin/system-update/source/verify', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.stage', method: 'POST', path: '/api/v1/admin/system-update/stage', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.apply', method: 'POST', path: '/api/v1/admin/system-update/apply', highSec: true, page: '/site/system-update' },

  // 6. Secrets Viewer (1 — High-Sec RequireBearerOnly)
  { id: 'secrets.read', method: 'GET', path: '/api/v1/admin/secrets/{resource}', highSec: true, page: '/site/secrets' },

  // 7. Site Operations: Placements (4)
  { id: 'ops.placements.list', method: 'GET', path: '/api/v1/admin/site/placements', highSec: false, page: '/site/operations' },
  { id: 'ops.placements.create', method: 'POST', path: '/api/v1/admin/site/placements', highSec: false, page: '/site/operations' },
  { id: 'ops.placements.update', method: 'PATCH', path: '/api/v1/admin/site/placements/{placementId}', highSec: false, page: '/site/operations' },
  { id: 'ops.placements.delete', method: 'DELETE', path: '/api/v1/admin/site/placements/{placementId}', highSec: false, page: '/site/operations' },

  // 8. Site Operations: Editorial Docs (4)
  { id: 'ops.docs.list', method: 'GET', path: '/api/v1/admin/site/docs', highSec: false, page: '/site/operations' },
  { id: 'ops.docs.create', method: 'POST', path: '/api/v1/admin/site/docs', highSec: false, page: '/site/operations' },
  { id: 'ops.docs.update', method: 'PATCH', path: '/api/v1/admin/site/docs/{docId}', highSec: false, page: '/site/operations' },
  { id: 'ops.docs.delete', method: 'DELETE', path: '/api/v1/admin/site/docs/{docId}', highSec: false, page: '/site/operations' },

  // 9. Site Operations: Contests (6)
  { id: 'ops.contests.create', method: 'POST', path: '/api/v1/admin/contests', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.update', method: 'PATCH', path: '/api/v1/admin/contests/{contestId}', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.syncEntries', method: 'POST', path: '/api/v1/admin/contests/{contestId}/sync-entries', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.scoreEntry', method: 'POST', path: '/api/v1/admin/contests/{contestId}/entries/{entryId}/score', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.settle', method: 'POST', path: '/api/v1/admin/contests/{contestId}/settle', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.rewards', method: 'GET', path: '/api/v1/admin/contests/{contestId}/rewards', highSec: false, page: '/site/operations' },

  // 10. Site Operations: Support Tickets (4)
  { id: 'ops.tickets.list', method: 'GET', path: '/api/v1/admin/support-tickets', highSec: false, page: '/site/operations' },
  { id: 'ops.tickets.get', method: 'GET', path: '/api/v1/admin/support-tickets/{ticketId}', highSec: false, page: '/site/operations' },
  { id: 'ops.tickets.update', method: 'PATCH', path: '/api/v1/admin/support-tickets/{ticketId}', highSec: false, page: '/site/operations' },
  { id: 'ops.tickets.reply', method: 'POST', path: '/api/v1/admin/support-tickets/{ticketId}/messages', highSec: false, page: '/site/operations' },

  // 11. Site Operations: Status & Incidents (4)
  { id: 'ops.status.sample', method: 'POST', path: '/api/v1/admin/status/sample', highSec: false, page: '/site/operations' },
  { id: 'ops.incidents.create', method: 'POST', path: '/api/v1/admin/status/incidents', highSec: false, page: '/site/operations' },
  { id: 'ops.incidents.update', method: 'PATCH', path: '/api/v1/admin/status/incidents/{incidentId}', highSec: false, page: '/site/operations' },
  { id: 'ops.incidents.addUpdate', method: 'POST', path: '/api/v1/admin/status/incidents/{incidentId}/updates', highSec: false, page: '/site/operations' },
] as const satisfies readonly SiteAdminRouteSpec[]

// --- Runtime Config ---

export type RuntimeConfigFieldType =
  | 'bool'
  | 'int'
  | 'float'
  | 'string'
  | 'duration'
  | 'string_list'
  | 'json'

export type RuntimeConfigReloadMode = 'hot' | 'hot_reload' | 'reconnect' | 'restart_required' | 'bootstrap_only'

export type RuntimeConfigFieldSpec = {
  key: string
  group?: string
  type: RuntimeConfigFieldType
  default?: unknown
  min?: number
  max?: number
  enum?: string[]
  sensitive?: boolean
  hotReload: boolean
  reloadMode?: RuntimeConfigReloadMode
  lockedLocal?: boolean
  descriptionKey?: string
}

export type RuntimeConfigSchema = {
  namespace: string
  owner: string
  fields: RuntimeConfigFieldSpec[]
}

export type RuntimeConfigClusterStatus = {
  appliedSeq: number
  restartRequired: boolean
  storeId: string
  driver: string
}

export type RuntimeConfigNamespaceView = {
  namespace: string
  version: number
  values: Record<string, unknown>
  defaults: Record<string, unknown>
  schema: RuntimeConfigSchema
  updatedBy?: string
  changeNote?: string
  updatedAt?: string
}

export type RuntimeConfigRevision = {
  namespace: string
  version: number
  values: Record<string, unknown>
  actorAccountId?: string
  changeNote?: string
  action: 'update' | 'rollback'
  restoredFrom?: number
  createdAt: string
}

export type RuntimeConfigPutNamespaceInput = {
  expectedVersion?: number
  values: Record<string, unknown>
  changeNote?: string
}

export type RuntimeConfigRollbackNamespaceInput = {
  targetVersion: number
  changeNote?: string
}

// --- Storage Topology & Migrations ---

export type StorageKind = 'relational' | 'document' | 'blob' | 'ephemeral' | 'search'
export type StorageLocality = 'embedded_local' | 'network_shared'
export type ClusterMode = 'single_node' | 'stateless_ha'

export const STORAGE_BINDING_ROLES = [
  'config',
  'audit',
  'jobs',
  'blob',
  'cache',
  'pubsub',
  'search',
  'default',
] as const

export type StorageBindingRole = (typeof STORAGE_BINDING_ROLES)[number]

export type StorageStoreSummary = {
  id: string
  driver: string
  kind: StorageKind
  locality: StorageLocality
  database?: string
  target?: string
  maxPoolSize?: number
  timeout?: string
  hasSecret?: boolean
  options?: Record<string, string>
  usedBy?: string[]
}

export type StorageBindings = {
  config: string
  audit?: string
  jobs?: string
  blob?: string
  cache?: string
  pubsub?: string
  search?: string
  default?: string
  groups?: Record<string, string>
  extensions?: Record<string, string>
  domainBlobs?: Record<string, string>
  domainSearch?: Record<string, string>
}

export type StorageSlotStatus = {
  slot: string
  scope?: string
  storeId: string
  driver: string
  activeGeneration: number
  drainingGenerations: number
  lastSwapError?: string
  lastSwapAt?: number
}

export type StorageTopologyView = {
  version: number
  clusterMode: ClusterMode
  stores: StorageStoreSummary[]
  bindings: StorageBindings
  slots?: StorageSlotStatus[]
}

export type RuntimeConfigTopologyResponse = {
  topology?: StorageTopologyView
  cluster: RuntimeConfigClusterStatus
}

export type StorageEndpointInput = {
  id?: string
  driver: string
  kind?: StorageKind
  locality?: StorageLocality
  uri?: string
  path?: string
  database?: string
  username?: string
  password?: string
  tlsCa?: string
  tlsCert?: string
  tlsKey?: string
  maxPoolSize?: number
  timeout?: string
  options?: Record<string, string>
}

export type StorageProbeResult = {
  storeId?: string
  driver: string
  kind: StorageKind
  reachable: boolean
  latencyMs: number
  error?: string
  details?: Record<string, string>
}

export type StorageUpsertStoreInput = {
  endpoint: StorageEndpointInput
  expectedVersion?: number
  changeNote?: string
}

export type StorageUpdateBindingsInput = {
  bindings: StorageBindings
  forceNonEmpty?: boolean
  expectedVersion?: number
  changeNote?: string
}

export type MigrationScopeKind = 'extension' | 'group' | 'role'

export type MigrationState =
  | 'pending'
  | 'preparing'
  | 'copying'
  | 'freezing'
  | 'verifying'
  | 'cutting_over'
  | 'completed'
  | 'failed'

export type StorageStartMigrationInput = {
  scopeKind: MigrationScopeKind
  target: string
  targetStoreId: string
  copyOnly?: boolean
}

export type StorageMigrationStatus = {
  id: string
  scopeKind: MigrationScopeKind
  target: string
  sourceStoreId: string
  targetStoreId: string
  copyOnly?: boolean
  state: MigrationState
  totalCollections: number
  completedCollections: number
  copiedDocuments: number
  verifiedChecksum?: string
  error?: string
  actorAccountId?: string
  startedAt: number
  updatedAt: number
  completedAt?: number
}

// --- Feature Flags ---

export type RuntimeConfigFeatureFlag = {
  key: string
  description?: string
  enabled: boolean
  killSwitch: boolean
  rolloutPercent: number
  allowRoles?: string[]
  allowUids?: number[]
  denyUids?: number[]
  variant?: string
  version: number
  updatedBy?: string
  createdAt: string
  updatedAt: string
}

export type RuntimeConfigCreateFeatureFlagInput = {
  key: string
  description?: string
  enabled?: boolean
  killSwitch?: boolean
  rolloutPercent?: number
  allowRoles?: string[]
  allowUids?: number[]
  denyUids?: number[]
  variant?: string
  reason?: string
}

export type RuntimeConfigPatchFeatureFlagInput = {
  description?: string
  enabled?: boolean
  killSwitch?: boolean
  rolloutPercent?: number
  allowRoles?: string[]
  allowUids?: number[]
  denyUids?: number[]
  variant?: string
  reason?: string
}

export type RuntimeConfigFeatureFlagKillSwitchInput = {
  active: boolean
  reason?: string
}

// --- Audit Logs ---

export type AuditOutcome =
  | 'allowed'
  | 'succeeded'
  | 'denied'
  | 'failed'
  | 'unchanged'
  | 'unconfirmed'

export type AuditQueryFactRecord = {
  id: string
  correlationId: string
  action: string
  actor: string
  object: string
  outcome: AuditOutcome
  occurredAt: string
}

export type AuditQueryExportRequest = {
  format?: 'ndjson' | 'csv'
  action?: string
  actor?: string
  object?: string
  outcome?: AuditOutcome | ''
  from?: string | number
  to?: string | number
  maxRecords?: number
  reason?: string
}

// --- System Update ---

export type SystemUpdateMode = 'disabled' | 'advisory' | 'managed'
export type SystemUpdateSourceMode = 'default' | 'custom' | 'disabled'
export type SystemUpdateAuthMode = 'none' | 'bearer' | 'secret_ref'
export type SystemUpdateAction = 'none' | 'upgrade' | 'rollback'

export type SystemUpdateStamp = {
  version: string
  channel: string
  revision: string
  os: string
  arch: string
  goVersion: string
}

export type SystemUpdateStatus = {
  mode: SystemUpdateMode
  stamp: SystemUpdateStamp
  activeVersion: string
  activeMinRollback?: string
  previousVersion?: string
  phase: string
  pendingVersion?: string
  pendingOperationId?: string
  lastTransitionAt?: string
  lastRolledBackFrom?: string
  lastFailureReason?: string
  cachedVersions: string[]
}

export type SystemUpdateSource = {
  mode: SystemUpdateSourceMode
  effectiveUrl?: string
  customFeedUrl?: string
  channel: string
  authMode: SystemUpdateAuthMode
  secretResource?: string
  hasCredentials: boolean
  trustedKeyIds: string[]
  lastSequence: number
  updatedAt?: string
}

export type SystemUpdateSourceInput = {
  mode: SystemUpdateSourceMode
  customFeedUrl?: string
  channel?: string
  authMode?: SystemUpdateAuthMode
  bearerToken?: string
  secretResource?: string
}

export type SystemUpdateSourceVerification = {
  channel: string
  sequence: number
  latestVersion: string
  matchedKeyId: string
  targetPlatform: string
  targetPresent: boolean
  releaseCount: number
}

export type SystemUpdateCandidate = {
  version: string
  publishedAt: string
  action: SystemUpdateAction
  allowed: boolean
  blockReason?:
    | 'already_active'
    | 'upgrade_base_too_old'
    | 'rollback_blocked_by_schema'
    | 'target_missing'
    | 'host_not_managed'
  minUpgradeFrom?: string
  minRollbackVersion?: string
  migrationNotice?: string
  releaseNote?: string
  targetAvailable: boolean
  locallyCached: boolean
}

export type SystemUpdateCheckResult = {
  channel: string
  sequence: number
  latestVersion: string
  activeVersion: string
  targetPlatform: string
  releases: SystemUpdateCandidate[]
}

export type SystemUpdateStageInput = {
  version: string
}

export type SystemUpdateStagedRelease = {
  version: string
  channel: string
  targetPlatform: string
  archiveSha256: string
  archiveBytes: number
  binaryCount: number
}

export type SystemUpdateApplyInput = {
  action: 'upgrade' | 'rollback'
  version: string
}

export type SystemUpdateOperation = {
  operationId: string
  action: 'upgrade' | 'rollback'
  fromVersion: string
  targetVersion: string
  status: string
  failureReason?: string
  actorAccountId: string
  createdAt: string
  completedAt?: string
}

// --- Secrets Viewer ---

export type AdminSecretResource = {
  resource: string
  values: Record<string, unknown>
}

// --- Site Operations ---

export type PlacementKind = 'banner' | 'partition_featured' | 'popup_notice'

export type SiteOperationsPlacement = {
  id: string
  kind: PlacementKind
  partitionId?: string
  title: string
  subtitle?: string
  imageUrl?: string
  linkUrl?: string
  priority: number
  locale: string
  enabled: boolean
  startAt: number
  endAt: number
  dismissible: boolean
  frequencyCapHours: number
  updatedAt: number
  updatedBy?: string
}

export type SiteOperationsCreatePlacementInput = {
  kind: PlacementKind
  partitionId?: string
  title: string
  subtitle?: string
  imageUrl?: string
  linkUrl?: string
  priority?: number
  locale?: string
  enabled?: boolean
  startAt?: number
  endAt?: number
  dismissible?: boolean
  frequencyCapHours?: number
}

export type SiteOperationsUpdatePlacementInput = Partial<SiteOperationsCreatePlacementInput>

export type EditorialDocType = 'announcement' | 'changelog' | 'help_doc'

export type SiteOperationsEditorialDoc = {
  id: string
  docType: EditorialDocType
  slug?: string
  category?: string
  versionTag?: string
  title: string
  summary?: string
  bodyMarkdown: string
  pinned: boolean
  published: boolean
  publishedAt: number
  locale: string
  updatedAt: number
  updatedBy?: string
}

export type SiteOperationsCreateEditorialDocInput = {
  docType: EditorialDocType
  slug?: string
  category?: string
  versionTag?: string
  title: string
  summary?: string
  bodyMarkdown: string
  pinned?: boolean
  published?: boolean
  publishedAt?: number
  locale?: string
}

export type SiteOperationsUpdateEditorialDocInput = Partial<SiteOperationsCreateEditorialDocInput>

export type ContestStatus = 'draft' | 'open' | 'judging' | 'settled' | 'archived'

export type SiteOperationsRewardTier = {
  rankFrom: number
  rankTo: number
  coins: number
  badgeCode?: string
  title?: string
}

export type SiteOperationsContest = {
  id: string
  slug: string
  title: string
  description: string
  coverUrl?: string
  tagNames: string[]
  status: ContestStatus
  startAt: number
  endAt: number
  judgeWeightPercent: number
  popularityWeightPercent: number
  prizePoolCoins: number
  rewardTiers: SiteOperationsRewardTier[]
  entryCount: number
  updatedAt: number
  settledAt?: number
}

export type SiteOperationsContestEntry = {
  id: string
  contestId: string
  workType: string
  workRef: string
  workTitle?: string
  matchedTags: string[]
  authorAccountId: string
  authorUid: number
  enrollmentSource: 'manual' | 'tag_sync'
  popularityScore: number
  judgeScore: number
  finalScore: number
  rank: number
  rewardStatus: 'pending' | 'issued'
  submittedAt: number
  updatedAt: number
}

export type SiteOperationsContestDetail = {
  contest: SiteOperationsContest
  leaderboard: SiteOperationsContestEntry[]
}

export type SiteOperationsCreateContestInput = {
  slug: string
  title: string
  description?: string
  coverUrl?: string
  tagNames?: string[]
  status?: ContestStatus
  startAt?: number
  endAt?: number
  judgeWeightPercent?: number
  prizePoolCoins?: number
  rewardTiers?: SiteOperationsRewardTier[]
}

export type SiteOperationsUpdateContestInput = Omit<Partial<SiteOperationsCreateContestInput>, 'slug'>

export type SiteOperationsSyncContestCandidateInput = {
  workType: string
  workRef: string
  workTitle?: string
  authorAccountId: string
  authorUid?: number
  tags?: string[]
  popularityScore?: number
}

export type SiteOperationsSyncContestEntriesInput = {
  candidates: SiteOperationsSyncContestCandidateInput[]
  requireTagMatch?: boolean
  updatePopularity?: boolean
}

export type SiteOperationsSyncContestEntriesResult = {
  contestId: string
  enrolled: number
  updated: number
  skipped: number
  entries: SiteOperationsContestEntry[]
}

export type SiteOperationsScoreContestEntryInput = {
  judgeScore: number
  popularityScore?: number
}

export type SiteOperationsContestReward = {
  id: string
  contestId: string
  entryId: string
  accountId: string
  uid: number
  rank: number
  tierTitle?: string
  coins: number
  badgeCode?: string
  coinTxId?: string
  coinEntryId?: string
  creditStatus: 'credited' | 'skipped_no_ledger' | 'not_applicable' | 'failed'
  issuedAt: number
  issuedBy?: string
}

export type SiteOperationsSettleContestResult = {
  contestId: string
  status: 'settled'
  rankedCount: number
  newlyIssued: number
  alreadyIssued: number
  totalCoinsIssued: number
  settledAt: number
  rewards: SiteOperationsContestReward[]
}

export type TicketStatus = 'open' | 'in_progress' | 'waiting_user' | 'resolved' | 'closed'
export type TicketCategory = 'bug' | 'account' | 'content' | 'billing' | 'suggestion' | 'other'
export type TicketPriority = 'low' | 'normal' | 'high' | 'urgent'

export type SiteOperationsSupportTicket = {
  id: string
  accountId?: string
  uid?: number
  category: TicketCategory
  subject: string
  status: TicketStatus
  priority: TicketPriority
  assignee?: string
  messageCount: number
  lastReplyAt: number
  createdAt: number
  updatedAt: number
  closedAt?: number
}

export type SiteOperationsSupportTicketMessage = {
  id: string
  ticketId: string
  authorAccountId?: string
  authorUid?: number
  authorRole: 'user' | 'staff'
  body: string
  internalNote?: boolean
  createdAt: number
}

export type SiteOperationsSupportTicketDetail = {
  ticket: SiteOperationsSupportTicket
  messages: SiteOperationsSupportTicketMessage[]
}

export type SiteOperationsAdminUpdateTicketInput = {
  assignee?: string
  status?: TicketStatus
  priority?: TicketPriority
}

export type SiteOperationsAdminTicketReplyInput = {
  body: string
  internalNote?: boolean
  status?: TicketStatus
}

export type StatusComponentName = 'database' | 'object_storage' | 'search' | 'jobs' | 'realtime' | 'overall'
export type ComponentHealthStatus = 'operational' | 'degraded' | 'outage'
export type IncidentSeverity = 'minor' | 'major' | 'critical' | 'maintenance'
export type IncidentStatus = 'investigating' | 'identified' | 'monitoring' | 'resolved'

export type SiteOperationsHealthSample = {
  id?: string
  component: StatusComponentName
  status: ComponentHealthStatus
  latencyMs: number
  message?: string
  sampledAt: number
}

export type SiteOperationsComponentStatus = {
  component: Exclude<StatusComponentName, 'overall'>
  status: ComponentHealthStatus
  uptime24hPercent: number
  avgLatencyMs: number
  latestLatencyMs: number
  latestSampledAt: number
  totalSamples: number
  degradedCount: number
  outageCount: number
  recentSamples: SiteOperationsHealthSample[]
}

export type SiteOperationsIncidentUpdate = {
  id: string
  status: IncidentStatus
  message: string
  createdAt: number
  author?: string
}

export type SiteOperationsStatusIncident = {
  id: string
  title: string
  severity: IncidentSeverity
  status: IncidentStatus
  affectedComponents: StatusComponentName[]
  updates: SiteOperationsIncidentUpdate[]
  startedAt: number
  resolvedAt?: number
  updatedAt: number
}

export type SiteOperationsStatusSummary = {
  overallStatus: ComponentHealthStatus
  updatedAt: number
  components: SiteOperationsComponentStatus[]
  activeIncidents: SiteOperationsStatusIncident[]
}

export type SiteOperationsCreateIncidentInput = {
  title: string
  severity: IncidentSeverity
  status: IncidentStatus
  affectedComponents?: StatusComponentName[]
  message: string
  startedAt?: number
}

export type SiteOperationsUpdateIncidentInput = {
  title?: string
  severity?: IncidentSeverity
  status?: IncidentStatus
  affectedComponents?: StatusComponentName[]
}

export type SiteOperationsAddIncidentUpdateInput = {
  status: IncidentStatus
  message: string
}
