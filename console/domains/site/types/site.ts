import type { components, operations } from '~/sdk'

type ApiSchemas = components['schemas']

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
 * Complete registry of all 75 backend admin endpoints owned by domain.site.
 * Every route below is wired directly in useSiteApi.ts and its corresponding page/tab.
 */
export const SITE_ADMIN_ROUTES = [
  // 1. Runtime Config (6)
  { id: 'runtimeConfig.listSchemas', method: 'GET', path: '/api/v1/admin/runtime-config/schemas', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.getNamespace', method: 'GET', path: '/api/v1/admin/runtime-config/{namespace}', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.putNamespace', method: 'PUT', path: '/api/v1/admin/runtime-config/{namespace}', highSec: true, page: '/site/runtime-config' },
  { id: 'runtimeConfig.listRevisions', method: 'GET', path: '/api/v1/admin/runtime-config/{namespace}/revisions', highSec: false, page: '/site/runtime-config' },
  { id: 'runtimeConfig.rollbackNamespace', method: 'POST', path: '/api/v1/admin/runtime-config/{namespace}/rollback', highSec: true, page: '/site/runtime-config' },
  { id: 'runtimeConfig.reloadCluster', method: 'POST', path: '/api/v1/admin/runtime-config/reload', highSec: false, page: '/site/runtime-config' },

  // 2. Dynamic Storage Topology, Autonomous Pools, Backups, Clones & Explorer (24)
  { id: 'topology.get', method: 'GET', path: '/api/v1/admin/runtime-config/topology', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.probeStore', method: 'POST', path: '/api/v1/admin/runtime-config/stores/probe', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.upsertStore', method: 'PUT', path: '/api/v1/admin/runtime-config/stores/{storeId}', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.deleteStore', method: 'DELETE', path: '/api/v1/admin/runtime-config/stores/{storeId}', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.cordonStore', method: 'POST', path: '/api/v1/admin/runtime-config/stores/{storeId}/cordon', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.upsertPool', method: 'PUT', path: '/api/v1/admin/runtime-config/pools/{poolId}', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.deletePool', method: 'DELETE', path: '/api/v1/admin/runtime-config/pools/{poolId}', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.updateBindings', method: 'PUT', path: '/api/v1/admin/runtime-config/bindings', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.migrateControlStore', method: 'POST', path: '/api/v1/admin/runtime-config/control-store/migrate', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.getKeyring', method: 'GET', path: '/api/v1/admin/runtime-config/keyring', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.rotateKeyring', method: 'POST', path: '/api/v1/admin/runtime-config/keyring/rotate', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.listMigrations', method: 'GET', path: '/api/v1/admin/runtime-config/migrations', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.getMigration', method: 'GET', path: '/api/v1/admin/runtime-config/migrations/{migrationId}', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.startMigration', method: 'POST', path: '/api/v1/admin/runtime-config/migrations', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.controlMigration', method: 'POST', path: '/api/v1/admin/runtime-config/migrations/{migrationId}/control', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.getBackupPolicy', method: 'GET', path: '/api/v1/admin/runtime-config/backups/policy', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.updateBackupPolicy', method: 'PUT', path: '/api/v1/admin/runtime-config/backups/policy', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.createBackup', method: 'POST', path: '/api/v1/admin/runtime-config/backups', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.listBackups', method: 'GET', path: '/api/v1/admin/runtime-config/backups', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.restoreBackup', method: 'POST', path: '/api/v1/admin/runtime-config/backups/{backupId}/restore', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.startClone', method: 'POST', path: '/api/v1/admin/runtime-config/clones', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.listClones', method: 'GET', path: '/api/v1/admin/runtime-config/clones', highSec: false, page: '/site/storage-topology' },
  { id: 'topology.listExplorerCollections', method: 'GET', path: '/api/v1/admin/runtime-config/explorer/collections', highSec: true, page: '/site/storage-topology' },
  { id: 'topology.queryExplorerRecords', method: 'POST', path: '/api/v1/admin/runtime-config/explorer/query', highSec: true, page: '/site/storage-topology' },

  // 3. Feature Flags (5)
  { id: 'featureFlags.list', method: 'GET', path: '/api/v1/admin/feature-flags', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.create', method: 'POST', path: '/api/v1/admin/feature-flags', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.patch', method: 'PATCH', path: '/api/v1/admin/feature-flags/{key}', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.delete', method: 'DELETE', path: '/api/v1/admin/feature-flags/{key}', highSec: false, page: '/site/feature-flags' },
  { id: 'featureFlags.killSwitch', method: 'POST', path: '/api/v1/admin/feature-flags/{key}/kill-switch', highSec: false, page: '/site/feature-flags' },

  // 4. Audit Logs (2 — ALL High-Sec RequireBearerOnly)
  { id: 'auditLogs.list', method: 'GET', path: '/api/v1/admin/audit-logs', highSec: true, page: '/site/audit-logs' },
  { id: 'auditLogs.export', method: 'POST', path: '/api/v1/admin/audit-logs/export', highSec: true, page: '/site/audit-logs' },

  // 5. System Update (15 — 7 write routes High-Sec RequireBearerOnly)
  { id: 'systemUpdate.status', method: 'GET', path: '/api/v1/admin/system-update/status', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.getSource', method: 'GET', path: '/api/v1/admin/system-update/source', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.listTargets', method: 'GET', path: '/api/v1/admin/system-update/targets', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.upsertTarget', method: 'PUT', path: '/api/v1/admin/system-update/targets/{targetId}', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.deleteTarget', method: 'DELETE', path: '/api/v1/admin/system-update/targets/{targetId}', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.listScripts', method: 'GET', path: '/api/v1/admin/system-update/scripts', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.listOperations', method: 'GET', path: '/api/v1/admin/system-update/operations', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.getOperation', method: 'GET', path: '/api/v1/admin/system-update/operations/{operationId}', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.streamOperationEvents', method: 'GET', path: '/api/v1/admin/system-update/operations/{operationId}/events', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.cancelOperation', method: 'POST', path: '/api/v1/admin/system-update/operations/{operationId}/cancel', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.check', method: 'POST', path: '/api/v1/admin/system-update/check', highSec: false, page: '/site/system-update' },
  { id: 'systemUpdate.saveSource', method: 'PUT', path: '/api/v1/admin/system-update/source', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.verifySource', method: 'POST', path: '/api/v1/admin/system-update/source/verify', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.stage', method: 'POST', path: '/api/v1/admin/system-update/stage', highSec: true, page: '/site/system-update' },
  { id: 'systemUpdate.apply', method: 'POST', path: '/api/v1/admin/system-update/apply', highSec: true, page: '/site/system-update' },

  // 6. Secrets Viewer (2 — resource value read is High-Sec RequireBearerOnly)
  { id: 'secrets.list', method: 'GET', path: '/api/v1/admin/secrets', highSec: false, page: '/site/secrets' },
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

  // 9. Site Operations: Contests (6 — settle is High-Sec RequireBearerOnly)
  { id: 'ops.contests.create', method: 'POST', path: '/api/v1/admin/contests', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.update', method: 'PATCH', path: '/api/v1/admin/contests/{contestId}', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.syncEntries', method: 'POST', path: '/api/v1/admin/contests/{contestId}/sync-entries', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.scoreEntry', method: 'POST', path: '/api/v1/admin/contests/{contestId}/entries/{entryId}/score', highSec: false, page: '/site/operations' },
  { id: 'ops.contests.settle', method: 'POST', path: '/api/v1/admin/contests/{contestId}/settle', highSec: true, page: '/site/operations' },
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

  // 12. System SRE Queues, Maintenance, HotCache & Mail Receipts (13 — 6 mutating routes High-Sec)
  { id: 'ops.system.jobs.list', method: 'GET', path: '/api/v1/admin/system/jobs', highSec: false, page: '/site/operations' },
  { id: 'ops.system.jobs.retry', method: 'POST', path: '/api/v1/admin/system/jobs/{jobId}/retry', highSec: true, page: '/site/operations' },
  { id: 'ops.system.jobs.cancel', method: 'POST', path: '/api/v1/admin/system/jobs/{jobId}/cancel', highSec: true, page: '/site/operations' },
  { id: 'ops.system.schedules.list', method: 'GET', path: '/api/v1/admin/system/job-schedules', highSec: false, page: '/site/operations' },
  { id: 'ops.system.schedules.trigger', method: 'POST', path: '/api/v1/admin/system/job-schedules/{scheduleId}/trigger', highSec: true, page: '/site/operations' },
  { id: 'ops.system.outbox.list', method: 'GET', path: '/api/v1/admin/system/outbox', highSec: false, page: '/site/operations' },
  { id: 'ops.system.outbox.replay', method: 'POST', path: '/api/v1/admin/system/outbox/replay', highSec: true, page: '/site/operations' },
  { id: 'ops.system.maintenance.catalog', method: 'GET', path: '/api/v1/admin/system/maintenance', highSec: false, page: '/site/operations' },
  { id: 'ops.system.maintenance.run', method: 'POST', path: '/api/v1/admin/system/maintenance', highSec: true, page: '/site/operations' },
  { id: 'ops.system.hotcache.stats', method: 'GET', path: '/api/v1/admin/system/hotcache', highSec: false, page: '/site/operations' },
  { id: 'ops.system.hotcache.flush', method: 'POST', path: '/api/v1/admin/system/hotcache', highSec: true, page: '/site/operations' },
  { id: 'ops.mail.list', method: 'GET', path: '/api/v1/admin/mail-deliveries', highSec: false, page: '/site/operations' },
  { id: 'ops.mail.ack', method: 'POST', path: '/api/v1/admin/mail-deliveries/{deliveryId}/ack', highSec: false, page: '/site/operations' },
] as const satisfies readonly SiteAdminRouteSpec[]

// --- Runtime Config (Derived from OpenAPI) ---

export type RuntimeConfigReloadMode =
  | NonNullable<ApiSchemas['RuntimeConfigFieldSpec']['reloadMode']>
  | 'hot_reload'
  | 'bootstrap_only'
export type RuntimeConfigFieldSpec = Omit<ApiSchemas['RuntimeConfigFieldSpec'], 'reloadMode'> & {
  reloadMode?: RuntimeConfigReloadMode
}
export type RuntimeConfigFieldType = RuntimeConfigFieldSpec['type']
export type RuntimeConfigSchema = Omit<ApiSchemas['RuntimeConfigSchema'], 'fields'> & {
  fields: RuntimeConfigFieldSpec[]
}
export type RuntimeConfigClusterStatus = ApiSchemas['RuntimeConfigClusterStatus']
export type RuntimeConfigNamespaceView = Omit<ApiSchemas['RuntimeConfigNamespaceView'], 'schema'> & {
  schema: RuntimeConfigSchema
}
export type RuntimeConfigRevision = ApiSchemas['RuntimeConfigRevision']
export type RuntimeConfigPutNamespaceInput = ApiSchemas['RuntimeConfigPutNamespaceInput']
export type RuntimeConfigRollbackNamespaceInput = ApiSchemas['RuntimeConfigRollbackNamespaceInput']

// --- Storage Topology & Migrations (Derived from OpenAPI) ---

export type StorageStoreSummary = ApiSchemas['StorageStoreSummary']
export type StorageKind = StorageStoreSummary['kind']
export type StorageLocality = StorageStoreSummary['locality']
export type StorageTopologyView = ApiSchemas['StorageTopologyView']
export type ClusterMode = StorageTopologyView['clusterMode']

export const STORAGE_BINDING_ROLES = [
  'config',
  'audit',
  'jobs',
  'blob',
  'cache',
  'ratelimit',
  'pubsub',
  'search',
  'default',
] as const

export type StorageBindingRole = (typeof STORAGE_BINDING_ROLES)[number]

export type StorageBindings = ApiSchemas['StorageBindings']
export type StorageSlotStatus = ApiSchemas['StorageSlotStatus']
export type StorageNodeHealthView = ApiSchemas['StorageNodeHealthView']
export type StorageNodeHealthState = StorageNodeHealthView['state']
export type StoragePoolSpec = ApiSchemas['StoragePool']
export type StorageUpsertPoolInput = ApiSchemas['StorageUpsertPoolInput']
export type StorageCordonStoreInput = ApiSchemas['StorageCordonStoreInput']
export type StorageMigrateControlStoreInput = ApiSchemas['StorageControlMigrationInput']
export type StorageControlMigrationResult = ApiSchemas['StorageControlMigrationResult']
export type StorageKeyringStatus = ApiSchemas['StorageKeyringStatus']
export type StorageRotateKeyringInput = ApiSchemas['StorageRotateKeyringInput']
export type StorageKeyRotationResult = ApiSchemas['StorageKeyRotationResult']
export type RuntimeConfigTopologyResponse = ApiSchemas['RuntimeConfigTopologyResponse']
export type StorageEndpointInput = ApiSchemas['StorageEndpointInput']
export type StorageProbeResult = ApiSchemas['StorageProbeResult']
export type StorageUpsertStoreInput = ApiSchemas['StorageUpsertStoreInput']
export type StorageUpdateBindingsInput = ApiSchemas['StorageUpdateBindingsInput']

export type StorageStartMigrationInput = ApiSchemas['StorageStartMigrationInput']
export type MigrationScopeKind = StorageStartMigrationInput['scopeKind']
export type StorageMigrationStatus = ApiSchemas['StorageMigrationStatus']
export type MigrationState = StorageMigrationStatus['state']
export type StorageControlMigrationInput = ApiSchemas['StorageControlMigrationActionInput']
export type StorageMigrationAction = StorageControlMigrationInput['action']

export type StorageBackupPolicy = Omit<
  ApiSchemas['StorageBackupPolicy'],
  'walStreamEnabled' | 'walStreamIntervalMs'
>
export type StorageUpdateBackupPolicyInput = Omit<ApiSchemas['StorageUpdateBackupPolicyInput'], 'policy'> & {
  policy: StorageBackupPolicy
}
export type StorageCreateBackupInput = ApiSchemas['StorageBackupRequestInput']
export type StorageBackupRecord = ApiSchemas['StorageBackupRecord']

export type StorageStartCloneInput = ApiSchemas['StorageCloneRequestInput']
export type StorageCloneMode = StorageStartCloneInput['mode']
export type StorageCloneStatus = ApiSchemas['StorageCloneStatus']

export type StorageExplorerCollectionSummary = ApiSchemas['StorageExplorerCollectionSummary']
export type StorageExplorerQueryInput = ApiSchemas['StorageExplorerQueryInput']
export type StorageExplorerQueryResult = ApiSchemas['StorageExplorerQueryResult']

/** Dynamic JSON field view-models inside `RuntimeConfigNamespaceView['values']` */
export type QuotaCacheNamespaceRule = {
  enabled?: boolean
  maxEntries?: number
  maxBytes?: number
  defaultTtlSeconds?: number
  negativeTtlSeconds?: number
  useRemoteL2?: boolean
}

export type QuotaPurposeUploadRule = {
  maxFileBytes: number
  creatorMaxFileBytes?: number
  vipMaxFileBytes?: number
  adminMaxFileBytes?: number
  allowedMimes?: string[]
  partSizeBytes?: number
  dailyQuotaBytes?: number
}

// --- Feature Flags (Derived from OpenAPI) ---

export type RuntimeConfigFeatureFlag = ApiSchemas['RuntimeConfigFeatureFlag']
export type RuntimeConfigCreateFeatureFlagInput = ApiSchemas['RuntimeConfigCreateFeatureFlagInput']
export type RuntimeConfigPatchFeatureFlagInput = ApiSchemas['RuntimeConfigPatchFeatureFlagInput']
export type RuntimeConfigFeatureFlagKillSwitchInput = ApiSchemas['RuntimeConfigFeatureFlagKillSwitchInput']
export type RuntimeConfigFeatureFlagEvaluationBatch = ApiSchemas['RuntimeConfigFeatureFlagEvaluationBatch']
export type RuntimeConfigFeatureFlagEvaluationResult = ApiSchemas['RuntimeConfigFeatureFlagEvaluationResult']

// --- Audit Logs (Derived from OpenAPI) ---

export type AuditQueryFactRecord = ApiSchemas['AuditQueryFactRecord']
export type AuditOutcome = AuditQueryFactRecord['outcome']
export type AuditQueryExportRequest = Omit<ApiSchemas['AuditQueryExportRequest'], 'format' | 'outcome'> & {
  format?: ApiSchemas['AuditQueryExportRequest']['format']
  outcome?: AuditOutcome | ''
}

// --- System Update (Derived from OpenAPI) ---

export type SystemUpdateStatus = ApiSchemas['SystemUpdateStatus']
export type SystemUpdateMode = SystemUpdateStatus['mode']
export type SystemUpdateStamp = SystemUpdateStatus['stamp']
export type SystemUpdateSource = ApiSchemas['SystemUpdateSource']
export type SystemUpdateSourceMode = SystemUpdateSource['mode']
export type SystemUpdateAuthMode = SystemUpdateSource['authMode']
export type SystemUpdateSourceInput = ApiSchemas['SystemUpdateSourceInput']
export type SystemUpdateSourceVerification = ApiSchemas['SystemUpdateSourceVerification']
export type SystemUpdateHookBinding = ApiSchemas['SystemUpdateHookBinding']
export type SystemUpdateLifecycleHooks = ApiSchemas['SystemUpdateLifecycleHooks']
export type SystemUpdateRemoteWebhookInput = ApiSchemas['SystemUpdateRemoteWebhookInput']
export type SystemUpdateRemoteWebhook = ApiSchemas['SystemUpdateRemoteWebhook']
export type SystemUpdateTarget = ApiSchemas['SystemUpdateTarget']
export type SystemUpdateTargetDriver = SystemUpdateTarget['driver']
export type SystemUpdateReloadHint = SystemUpdateTarget['reloadHint']
export type SystemUpdateTargetInput = ApiSchemas['SystemUpdateTargetInput']
export type SystemUpdateScriptDescriptor = ApiSchemas['SystemUpdateScriptDescriptor']
export type SystemUpdateTargetMatch = ApiSchemas['SystemUpdateTargetMatch']
export type SystemUpdateCandidate = ApiSchemas['SystemUpdateCandidate']
export type SystemUpdateAction = SystemUpdateCandidate['action']
export type SystemUpdateCheckResult = ApiSchemas['SystemUpdateCheckResult']
export type SystemUpdateStageInput = ApiSchemas['SystemUpdateStageInput']
export type SystemUpdateStagedTarget = ApiSchemas['SystemUpdateStagedTarget']
export type SystemUpdateStagedRelease = ApiSchemas['SystemUpdateStagedRelease']
export type SystemUpdateApplyInput = ApiSchemas['SystemUpdateApplyInput']
export type SystemUpdateTargetProgress = ApiSchemas['SystemUpdateTargetProgress']
export type SystemUpdateExecutionPhase = SystemUpdateTargetProgress['phase']
export type SystemUpdatePhaseReceipt = ApiSchemas['SystemUpdatePhaseReceipt']
export type SystemUpdatePhaseStatus = SystemUpdatePhaseReceipt['status']
export type SystemUpdateOperation = ApiSchemas['SystemUpdateOperation']
export type SystemUpdateStreamFrame = ApiSchemas['SystemUpdateStreamFrame']

// --- Secrets Viewer (Derived from OpenAPI) ---

export type AdminSecretInventory =
  operations['listAdminSecretResources']['responses'][200]['content']['application/json']['data']
export type AdminSecretInventoryItem = AdminSecretInventory['items'][number]
export type AdminSecretResource =
  operations['readAdminSecretResource']['responses'][200]['content']['application/json']['data']

// --- Site Operations (Derived from OpenAPI) ---

export type SiteOperationsPlacement = ApiSchemas['SiteOperationsPlacement']
export type PlacementKind = SiteOperationsPlacement['kind']
export type SiteOperationsCreatePlacementInput = ApiSchemas['SiteOperationsCreatePlacementInput']
export type SiteOperationsUpdatePlacementInput = ApiSchemas['SiteOperationsUpdatePlacementInput']

export type SiteOperationsEditorialDoc = ApiSchemas['SiteOperationsEditorialDoc']
export type EditorialDocType = SiteOperationsEditorialDoc['docType']
export type SiteOperationsCreateEditorialDocInput = ApiSchemas['SiteOperationsCreateEditorialDocInput']
export type SiteOperationsUpdateEditorialDocInput = ApiSchemas['SiteOperationsUpdateEditorialDocInput']

export type SiteOperationsRewardTier = ApiSchemas['SiteOperationsRewardTier']
export type SiteOperationsContest = ApiSchemas['SiteOperationsContest']
export type ContestStatus = SiteOperationsContest['status']
export type SiteOperationsContestEntry = ApiSchemas['SiteOperationsContestEntry']
export type SiteOperationsContestDetail = ApiSchemas['SiteOperationsContestDetail']
export type SiteOperationsCreateContestInput = ApiSchemas['SiteOperationsCreateContestInput']
export type SiteOperationsUpdateContestInput = ApiSchemas['SiteOperationsUpdateContestInput']
export type SiteOperationsSyncContestCandidateInput = ApiSchemas['SiteOperationsSyncContestCandidateInput']
export type SiteOperationsSyncContestEntriesInput = ApiSchemas['SiteOperationsSyncContestEntriesInput']
export type SiteOperationsSyncContestEntriesResult = ApiSchemas['SiteOperationsSyncContestEntriesResult']
export type SiteOperationsScoreContestEntryInput = ApiSchemas['SiteOperationsScoreContestEntryInput']
export type SiteOperationsContestReward = ApiSchemas['SiteOperationsContestReward']
export type SiteOperationsSettleContestResult = ApiSchemas['SiteOperationsSettleContestResult']

export type SiteOperationsSupportTicket = ApiSchemas['SiteOperationsSupportTicket']
export type TicketStatus = SiteOperationsSupportTicket['status']
export type TicketCategory = SiteOperationsSupportTicket['category']
export type TicketPriority = SiteOperationsSupportTicket['priority']
export type SiteOperationsSupportTicketMessage = ApiSchemas['SiteOperationsSupportTicketMessage']
export type SiteOperationsSupportTicketDetail = ApiSchemas['SiteOperationsSupportTicketDetail']
export type SiteOperationsAdminUpdateTicketInput = ApiSchemas['SiteOperationsAdminUpdateTicketInput']
export type SiteOperationsAdminTicketReplyInput = ApiSchemas['SiteOperationsAdminTicketReplyInput']

export type SiteOperationsHealthSample = ApiSchemas['SiteOperationsHealthSample']
export type StatusComponentName = SiteOperationsHealthSample['component']
export type ComponentHealthStatus = SiteOperationsHealthSample['status']
export type SiteOperationsComponentStatus = ApiSchemas['SiteOperationsComponentStatus']
export type SiteOperationsIncidentUpdate = ApiSchemas['SiteOperationsIncidentUpdate']
export type IncidentStatus = SiteOperationsIncidentUpdate['status']
export type SiteOperationsStatusIncident = ApiSchemas['SiteOperationsStatusIncident']
export type IncidentSeverity = SiteOperationsStatusIncident['severity']
export type SiteOperationsStatusSummary = ApiSchemas['SiteOperationsStatusSummary']
export type SiteOperationsCreateIncidentInput = ApiSchemas['SiteOperationsCreateIncidentInput']
export type SiteOperationsUpdateIncidentInput = ApiSchemas['SiteOperationsUpdateIncidentInput']
export type SiteOperationsAddIncidentUpdateInput = ApiSchemas['SiteOperationsAddIncidentUpdateInput']

// --- System SRE Workbench & Mail Deliveries (Derived from OpenAPI) ---

export type SiteSystemJob = ApiSchemas['SiteSystemJob']
export type SiteSystemQueueStats = ApiSchemas['SiteSystemQueueStats']
export type SiteSystemJobsListData = ApiSchemas['SiteSystemJobsListData']
export type SiteSystemJobSchedule = ApiSchemas['SiteSystemJobSchedule']
export type SiteSystemTriggerScheduleData = ApiSchemas['SiteSystemTriggerScheduleData']
export type SiteSystemOutboxRecord = ApiSchemas['SiteSystemOutboxRecord']
export type SiteSystemOutboxStats = ApiSchemas['SiteSystemOutboxStats']
export type SiteSystemOutboxListData = ApiSchemas['SiteSystemOutboxListData']
export type SiteSystemOutboxReplayInput = ApiSchemas['SiteSystemOutboxReplayInput']
export type SiteSystemOutboxReplayData = ApiSchemas['SiteSystemOutboxReplayData']
export type SiteSystemMaintenanceCatalog = ApiSchemas['SiteSystemMaintenanceCatalog']
export type SiteSystemMaintenanceRunInput = ApiSchemas['SiteSystemMaintenanceRunInput']
export type SiteSystemMaintenanceReport = ApiSchemas['SiteSystemMaintenanceReport']
export type SiteSystemHotCacheNamespaceStats = ApiSchemas['SiteSystemHotCacheNamespaceStats']
export type SiteSystemHotCacheStats = ApiSchemas['SiteSystemHotCacheStats']
export type SiteSystemHotCacheFlushInput = ApiSchemas['SiteSystemHotCacheFlushInput']
export type SiteSystemHotCacheFlushData = ApiSchemas['SiteSystemHotCacheFlushData']
export type VerificationDeliveryReceipt = ApiSchemas['VerificationDeliveryReceiptData']
export type VerificationDeliveryReceiptsList = ApiSchemas['VerificationDeliveryReceiptsListData']
export type VerificationAckDeliveryInput = ApiSchemas['VerificationAckDeliveryRequest']
export type VerificationAckDeliveryData = ApiSchemas['VerificationAckDeliveryData']
