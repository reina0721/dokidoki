import { HighSecCancelledError, type NormalizedPage } from '~/sdk'
import { useHighSec } from '~/platform/auth'
import { useApiClient } from '~/platform/data'
import type {
  AdminSecretInventory,
  AdminSecretResource,
  AuditQueryExportRequest,
  AuditQueryFactRecord,
  RuntimeConfigClusterStatus,
  RuntimeConfigCreateFeatureFlagInput,
  RuntimeConfigFeatureFlag,
  RuntimeConfigFeatureFlagEvaluationBatch,
  RuntimeConfigFeatureFlagKillSwitchInput,
  RuntimeConfigNamespaceView,
  RuntimeConfigPatchFeatureFlagInput,
  RuntimeConfigPutNamespaceInput,
  RuntimeConfigRevision,
  RuntimeConfigRollbackNamespaceInput,
  RuntimeConfigSchema,
  RuntimeConfigTopologyResponse,
  SiteOperationsAddIncidentUpdateInput,
  SiteOperationsAdminTicketReplyInput,
  SiteOperationsAdminUpdateTicketInput,
  SiteOperationsContest,
  SiteOperationsContestDetail,
  SiteOperationsContestEntry,
  SiteOperationsContestReward,
  SiteOperationsCreateContestInput,
  SiteOperationsCreateEditorialDocInput,
  SiteOperationsCreateIncidentInput,
  SiteOperationsCreatePlacementInput,
  SiteOperationsEditorialDoc,
  SiteOperationsHealthSample,
  SiteOperationsPlacement,
  SiteOperationsScoreContestEntryInput,
  SiteOperationsSettleContestResult,
  SiteOperationsStatusIncident,
  SiteOperationsStatusSummary,
  SiteOperationsSupportTicket,
  SiteOperationsSupportTicketDetail,
  SiteOperationsSyncContestEntriesInput,
  SiteOperationsSyncContestEntriesResult,
  SiteOperationsUpdateContestInput,
  SiteOperationsUpdateEditorialDocInput,
  SiteOperationsUpdateIncidentInput,
  SiteOperationsUpdatePlacementInput,
  SiteSystemHotCacheFlushData,
  SiteSystemHotCacheFlushInput,
  SiteSystemHotCacheStats,
  SiteSystemJob,
  SiteSystemJobSchedule,
  SiteSystemJobsListData,
  SiteSystemMaintenanceCatalog,
  SiteSystemMaintenanceReport,
  SiteSystemMaintenanceRunInput,
  SiteSystemOutboxListData,
  SiteSystemOutboxReplayData,
  SiteSystemOutboxReplayInput,
  SiteSystemTriggerScheduleData,
  StorageBackupPolicy,
  StorageBackupRecord,
  StorageCloneStatus,
  StorageControlMigrationInput,
  StorageControlMigrationResult,
  StorageCordonStoreInput,
  StorageCreateBackupInput,
  StorageEndpointInput,
  StorageExplorerCollectionSummary,
  StorageExplorerQueryInput,
  StorageExplorerQueryResult,
  StorageKeyRotationResult,
  StorageKeyringStatus,
  StorageMigrateControlStoreInput,
  StorageMigrationStatus,
  StorageNodeHealthView,
  StorageProbeResult,
  StorageRotateKeyringInput,
  StorageStartCloneInput,
  StorageStartMigrationInput,
  StorageTopologyView,
  StorageUpdateBackupPolicyInput,
  StorageUpdateBindingsInput,
  StorageUpsertPoolInput,
  StorageUpsertStoreInput,
  SystemUpdateApplyInput,
  SystemUpdateCheckResult,
  SystemUpdateOperation,
  SystemUpdateScriptDescriptor,
  SystemUpdateSource,
  SystemUpdateSourceInput,
  SystemUpdateSourceVerification,
  SystemUpdateStageInput,
  SystemUpdateStagedRelease,
  SystemUpdateStatus,
  SystemUpdateTarget,
  SystemUpdateTargetInput,
  VerificationAckDeliveryData,
  VerificationAckDeliveryInput,
  VerificationDeliveryReceiptsList,
} from '../types/site.ts'

export { HighSecCancelledError }

function enc(segment: string): string {
  return encodeURIComponent(segment)
}

/**
 * Strongly typed API facade wiring all 75 backend admin routes for domain.site
 * plus read-only public listing helpers for Contests and Status/Incidents.
 *
 * Every RequireBearerOnly route enforces `await requireHighSec()`
 * before invoking `client` with `{ highSec: true }`.
 */
export function useSiteApi() {
  const client = useApiClient()
  const highSec = useHighSec()

  async function requireHighSec(): Promise<void> {
    const ok = await highSec.ensureElevated()
    if (!ok) {
      throw new HighSecCancelledError()
    }
  }

  return {
    // =========================================================================
    // 1. Runtime Config (6 admin routes)
    // =========================================================================
    listRuntimeConfigSchemas(signal?: AbortSignal): Promise<RuntimeConfigSchema[]> {
      return client.requestData<RuntimeConfigSchema[]>('/api/v1/admin/runtime-config/schemas', {
        signal,
      })
    },

    getRuntimeConfigNamespace(
      namespace: string,
      signal?: AbortSignal,
    ): Promise<RuntimeConfigNamespaceView> {
      return client.requestData<RuntimeConfigNamespaceView>(
        `/api/v1/admin/runtime-config/${enc(namespace)}`,
        { signal },
      )
    },

    async putRuntimeConfigNamespace(
      namespace: string,
      body: RuntimeConfigPutNamespaceInput,
    ): Promise<RuntimeConfigNamespaceView> {
      await requireHighSec()
      return client.requestData<RuntimeConfigNamespaceView>(
        `/api/v1/admin/runtime-config/${enc(namespace)}`,
        { method: 'PUT', highSec: true, body },
      )
    },

    listRuntimeConfigRevisions(
      namespace: string,
      query?: { page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<RuntimeConfigRevision>> {
      return client.requestList<RuntimeConfigRevision>(
        `/api/v1/admin/runtime-config/${enc(namespace)}/revisions`,
        { query, signal },
      )
    },

    async rollbackRuntimeConfigNamespace(
      namespace: string,
      body: RuntimeConfigRollbackNamespaceInput,
    ): Promise<RuntimeConfigNamespaceView> {
      await requireHighSec()
      return client.requestData<RuntimeConfigNamespaceView>(
        `/api/v1/admin/runtime-config/${enc(namespace)}/rollback`,
        { method: 'POST', highSec: true, body },
      )
    },

    reloadRuntimeConfig(): Promise<RuntimeConfigClusterStatus> {
      return client.requestData<RuntimeConfigClusterStatus>('/api/v1/admin/runtime-config/reload', {
        method: 'POST',
      })
    },

    // =========================================================================
    // 2. Dynamic Storage Topology & Migrations (8 admin routes)
    // =========================================================================
    getStorageTopology(signal?: AbortSignal): Promise<RuntimeConfigTopologyResponse> {
      return client.requestData<RuntimeConfigTopologyResponse>(
        '/api/v1/admin/runtime-config/topology',
        { signal },
      )
    },

    async probeStorageEndpoint(body: StorageEndpointInput): Promise<StorageProbeResult> {
      await requireHighSec()
      return client.requestData<StorageProbeResult>('/api/v1/admin/runtime-config/stores/probe', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    async upsertStorageEndpoint(
      storeId: string,
      body: StorageUpsertStoreInput,
    ): Promise<StorageTopologyView> {
      await requireHighSec()
      return client.requestData<StorageTopologyView>(
        `/api/v1/admin/runtime-config/stores/${enc(storeId)}`,
        { method: 'PUT', highSec: true, body },
      )
    },

    async deleteStorageEndpoint(
      storeId: string,
      query?: { expectedVersion?: number; changeNote?: string },
    ): Promise<StorageTopologyView> {
      await requireHighSec()
      return client.requestData<StorageTopologyView>(
        `/api/v1/admin/runtime-config/stores/${enc(storeId)}`,
        { method: 'DELETE', highSec: true, query },
      )
    },

    async updateStorageBindings(body: StorageUpdateBindingsInput): Promise<StorageTopologyView> {
      await requireHighSec()
      return client.requestData<StorageTopologyView>('/api/v1/admin/runtime-config/bindings', {
        method: 'PUT',
        highSec: true,
        body,
      })
    },

    listStorageMigrations(
      query?: { limit?: number },
      signal?: AbortSignal,
    ): Promise<StorageMigrationStatus[]> {
      return client.requestData<StorageMigrationStatus[]>(
        '/api/v1/admin/runtime-config/migrations',
        { query, signal },
      )
    },

    getStorageMigration(
      migrationId: string,
      signal?: AbortSignal,
    ): Promise<StorageMigrationStatus> {
      return client.requestData<StorageMigrationStatus>(
        `/api/v1/admin/runtime-config/migrations/${enc(migrationId)}`,
        { signal, noDedup: true },
      )
    },

    async startStorageMigration(body: StorageStartMigrationInput): Promise<StorageMigrationStatus> {
      await requireHighSec()
      return client.requestData<StorageMigrationStatus>('/api/v1/admin/runtime-config/migrations', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    async cordonStorageEndpoint(
      storeId: string,
      body: StorageCordonStoreInput,
    ): Promise<StorageNodeHealthView> {
      await requireHighSec()
      return client.requestData<StorageNodeHealthView>(
        `/api/v1/admin/runtime-config/stores/${enc(storeId)}/cordon`,
        { method: 'POST', highSec: true, body },
      )
    },

    async upsertStoragePool(
      poolId: string,
      body: StorageUpsertPoolInput,
    ): Promise<StorageTopologyView> {
      await requireHighSec()
      return client.requestData<StorageTopologyView>(
        `/api/v1/admin/runtime-config/pools/${enc(poolId)}`,
        { method: 'PUT', highSec: true, body },
      )
    },

    async deleteStoragePool(
      poolId: string,
      query?: { expectedVersion?: number; changeNote?: string },
    ): Promise<StorageTopologyView> {
      await requireHighSec()
      return client.requestData<StorageTopologyView>(
        `/api/v1/admin/runtime-config/pools/${enc(poolId)}`,
        { method: 'DELETE', highSec: true, query },
      )
    },

    async migrateControlStore(
      body: StorageMigrateControlStoreInput,
    ): Promise<StorageControlMigrationResult> {
      await requireHighSec()
      return client.requestData<StorageControlMigrationResult>(
        '/api/v1/admin/runtime-config/control-store/migrate',
        { method: 'POST', highSec: true, body },
      )
    },

    getKeyringStatus(signal?: AbortSignal): Promise<StorageKeyringStatus> {
      return client.requestData<StorageKeyringStatus>(
        '/api/v1/admin/runtime-config/keyring',
        { signal, noDedup: true },
      )
    },

    async rotateMasterKey(
      body: StorageRotateKeyringInput = {},
    ): Promise<StorageKeyRotationResult> {
      await requireHighSec()
      return client.requestData<StorageKeyRotationResult>(
        '/api/v1/admin/runtime-config/keyring/rotate',
        { method: 'POST', highSec: true, body },
      )
    },

    async controlStorageMigration(
      migrationId: string,
      body: StorageControlMigrationInput,
    ): Promise<StorageMigrationStatus> {
      await requireHighSec()
      return client.requestData<StorageMigrationStatus>(
        `/api/v1/admin/runtime-config/migrations/${enc(migrationId)}/control`,
        { method: 'POST', highSec: true, body },
      )
    },

    getBackupPolicy(signal?: AbortSignal): Promise<StorageBackupPolicy> {
      return client.requestData<StorageBackupPolicy>(
        '/api/v1/admin/runtime-config/backups/policy',
        { signal },
      )
    },

    async updateBackupPolicy(
      body: StorageUpdateBackupPolicyInput,
    ): Promise<StorageBackupPolicy> {
      await requireHighSec()
      return client.requestData<StorageBackupPolicy>(
        '/api/v1/admin/runtime-config/backups/policy',
        { method: 'PUT', highSec: true, body },
      )
    },

    async createStorageBackup(body: StorageCreateBackupInput): Promise<StorageBackupRecord> {
      await requireHighSec()
      return client.requestData<StorageBackupRecord>(
        '/api/v1/admin/runtime-config/backups',
        { method: 'POST', highSec: true, body },
      )
    },

    listStorageBackups(
      query?: { limit?: number },
      signal?: AbortSignal,
    ): Promise<StorageBackupRecord[]> {
      return client.requestData<StorageBackupRecord[]>(
        '/api/v1/admin/runtime-config/backups',
        { query, signal },
      )
    },

    async restoreStorageBackup(backupId: string): Promise<StorageBackupRecord> {
      await requireHighSec()
      return client.requestData<StorageBackupRecord>(
        `/api/v1/admin/runtime-config/backups/${enc(backupId)}/restore`,
        { method: 'POST', highSec: true },
      )
    },

    async startStorageClone(body: StorageStartCloneInput): Promise<StorageCloneStatus> {
      await requireHighSec()
      return client.requestData<StorageCloneStatus>(
        '/api/v1/admin/runtime-config/clones',
        { method: 'POST', highSec: true, body },
      )
    },

    listStorageClones(
      query?: { limit?: number },
      signal?: AbortSignal,
    ): Promise<StorageCloneStatus[]> {
      return client.requestData<StorageCloneStatus[]>(
        '/api/v1/admin/runtime-config/clones',
        { query, signal },
      )
    },

    async listExplorerCollections(
      signal?: AbortSignal,
    ): Promise<StorageExplorerCollectionSummary[]> {
      await requireHighSec()
      return client.requestData<StorageExplorerCollectionSummary[]>(
        '/api/v1/admin/runtime-config/explorer/collections',
        { signal, highSec: true, noDedup: true },
      )
    },

    async queryExplorerRecords(
      body: StorageExplorerQueryInput,
      signal?: AbortSignal,
    ): Promise<StorageExplorerQueryResult> {
      await requireHighSec()
      return client.requestData<StorageExplorerQueryResult>(
        '/api/v1/admin/runtime-config/explorer/query',
        { method: 'POST', highSec: true, body, signal },
      )
    },

    // =========================================================================
    // 3. Feature Flags (5 admin routes + public evaluate simulator)
    // =========================================================================
    listFeatureFlags(
      query?: { q?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<RuntimeConfigFeatureFlag>> {
      return client.requestList<RuntimeConfigFeatureFlag>('/api/v1/admin/feature-flags', {
        query,
        signal,
      })
    },

    evaluateFeatureFlags(
      keys: string[],
      signal?: AbortSignal,
    ): Promise<RuntimeConfigFeatureFlagEvaluationBatch> {
      return client.requestData<RuntimeConfigFeatureFlagEvaluationBatch>('/api/v1/feature-flags/evaluate', {
        query: { keys: keys.join(',') },
        signal,
      })
    },

    createFeatureFlag(
      body: RuntimeConfigCreateFeatureFlagInput,
    ): Promise<RuntimeConfigFeatureFlag> {
      return client.requestData<RuntimeConfigFeatureFlag>('/api/v1/admin/feature-flags', {
        method: 'POST',
        body,
      })
    },

    patchFeatureFlag(
      key: string,
      body: RuntimeConfigPatchFeatureFlagInput,
    ): Promise<RuntimeConfigFeatureFlag> {
      return client.requestData<RuntimeConfigFeatureFlag>(
        `/api/v1/admin/feature-flags/${enc(key)}`,
        { method: 'PATCH', body },
      )
    },

    async deleteFeatureFlag(key: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/feature-flags/${enc(key)}`, {
        method: 'DELETE',
      })
    },

    setFeatureFlagKillSwitch(
      key: string,
      body: RuntimeConfigFeatureFlagKillSwitchInput,
    ): Promise<RuntimeConfigFeatureFlag> {
      return client.requestData<RuntimeConfigFeatureFlag>(
        `/api/v1/admin/feature-flags/${enc(key)}/kill-switch`,
        { method: 'POST', body },
      )
    },

    // =========================================================================
    // 4. Audit Logs (2 admin routes — ALL High-Sec RequireBearerOnly)
    // =========================================================================
    async listAuditLogs(
      query?: {
        id?: string
        correlationId?: string
        action?: string
        actor?: string
        object?: string
        outcome?: string
        from?: string
        to?: string
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<AuditQueryFactRecord>> {
      await requireHighSec()
      return client.requestList<AuditQueryFactRecord>('/api/v1/admin/audit-logs', {
        query,
        signal,
        highSec: true,
      })
    },

    async exportAuditLogs(body: AuditQueryExportRequest) {
      await requireHighSec()
      return client.downloadVerifiedStream('/api/v1/admin/audit-logs/export', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    // =========================================================================
    // 5. System Update (15 admin routes — 7 write routes High-Sec)
    // =========================================================================
    getSystemUpdateStatus(signal?: AbortSignal): Promise<SystemUpdateStatus> {
      return client.requestData<SystemUpdateStatus>('/api/v1/admin/system-update/status', {
        signal,
      })
    },

    getSystemUpdateSource(signal?: AbortSignal): Promise<SystemUpdateSource> {
      return client.requestData<SystemUpdateSource>('/api/v1/admin/system-update/source', {
        signal,
      })
    },

    listSystemUpdateTargets(signal?: AbortSignal): Promise<SystemUpdateTarget[]> {
      return client.requestData<SystemUpdateTarget[]>('/api/v1/admin/system-update/targets', {
        signal,
      })
    },

    async upsertSystemUpdateTarget(
      targetId: string,
      body: SystemUpdateTargetInput,
    ): Promise<SystemUpdateTarget> {
      await requireHighSec()
      return client.requestData<SystemUpdateTarget>(
        `/api/v1/admin/system-update/targets/${enc(targetId)}`,
        {
          method: 'PUT',
          highSec: true,
          body,
        },
      )
    },

    async deleteSystemUpdateTarget(targetId: string): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/system-update/targets/${enc(targetId)}`, {
        method: 'DELETE',
        highSec: true,
      })
    },

    listSystemUpdateScripts(signal?: AbortSignal): Promise<SystemUpdateScriptDescriptor[]> {
      return client.requestData<SystemUpdateScriptDescriptor[]>(
        '/api/v1/admin/system-update/scripts',
        { signal },
      )
    },

    listSystemUpdateOperations(
      query?: { page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SystemUpdateOperation>> {
      return client.requestList<SystemUpdateOperation>('/api/v1/admin/system-update/operations', {
        query,
        signal,
      })
    },

    getSystemUpdateOperation(
      operationId: string,
      signal?: AbortSignal,
    ): Promise<SystemUpdateOperation> {
      return client.requestData<SystemUpdateOperation>(
        `/api/v1/admin/system-update/operations/${enc(operationId)}`,
        { signal, noDedup: true },
      )
    },

    getSystemUpdateOperationEventsUrl(operationId: string, afterSeq?: number): string {
      const base = `/api/v1/admin/system-update/operations/${enc(operationId)}/events`
      return afterSeq && afterSeq > 0 ? `${base}?afterSeq=${afterSeq}` : base
    },

    async cancelSystemUpdateOperation(operationId: string): Promise<SystemUpdateOperation> {
      await requireHighSec()
      return client.requestData<SystemUpdateOperation>(
        `/api/v1/admin/system-update/operations/${enc(operationId)}/cancel`,
        {
          method: 'POST',
          highSec: true,
        },
      )
    },

    checkSystemUpdateReleases(): Promise<SystemUpdateCheckResult> {
      return client.requestData<SystemUpdateCheckResult>('/api/v1/admin/system-update/check', {
        method: 'POST',
      })
    },

    async saveSystemUpdateSource(body: SystemUpdateSourceInput): Promise<SystemUpdateSource> {
      await requireHighSec()
      return client.requestData<SystemUpdateSource>('/api/v1/admin/system-update/source', {
        method: 'PUT',
        highSec: true,
        body,
      })
    },

    async verifySystemUpdateSource(
      body: SystemUpdateSourceInput,
    ): Promise<SystemUpdateSourceVerification> {
      await requireHighSec()
      return client.requestData<SystemUpdateSourceVerification>(
        '/api/v1/admin/system-update/source/verify',
        {
          method: 'POST',
          highSec: true,
          body,
        },
      )
    },

    async stageSystemUpdateRelease(
      body: SystemUpdateStageInput,
    ): Promise<SystemUpdateStagedRelease> {
      await requireHighSec()
      return client.requestData<SystemUpdateStagedRelease>('/api/v1/admin/system-update/stage', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    async applySystemUpdateRelease(body: SystemUpdateApplyInput): Promise<SystemUpdateOperation> {
      await requireHighSec()
      return client.requestData<SystemUpdateOperation>('/api/v1/admin/system-update/apply', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    // =========================================================================
    // 6. Secrets Viewer (2 admin routes — metadata list standard + reveal High-Sec)
    // =========================================================================
    listSecretResources(signal?: AbortSignal): Promise<AdminSecretInventory> {
      return client.requestData<AdminSecretInventory>('/api/v1/admin/secrets', { signal })
    },

    async readSecretResource(
      resource: string,
      signal?: AbortSignal,
    ): Promise<AdminSecretResource> {
      await requireHighSec()
      return client.requestData<AdminSecretResource>(
        `/api/v1/admin/secrets/${enc(resource)}`,
        {
          signal,
          highSec: true,
          noDedup: true,
        },
      )
    },

    // =========================================================================
    // 7. Site Operations: Placements (4 admin routes)
    // =========================================================================
    listPlacements(
      query?: {
        kind?: string
        partitionId?: string
        locale?: string
        enabled?: boolean
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsPlacement>> {
      return client.requestList<SiteOperationsPlacement>('/api/v1/admin/site/placements', {
        query,
        signal,
      })
    },

    createPlacement(body: SiteOperationsCreatePlacementInput): Promise<SiteOperationsPlacement> {
      return client.requestData<SiteOperationsPlacement>('/api/v1/admin/site/placements', {
        method: 'POST',
        body,
      })
    },

    updatePlacement(
      placementId: string,
      body: SiteOperationsUpdatePlacementInput,
    ): Promise<SiteOperationsPlacement> {
      return client.requestData<SiteOperationsPlacement>(
        `/api/v1/admin/site/placements/${enc(placementId)}`,
        { method: 'PATCH', body },
      )
    },

    async deletePlacement(placementId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/site/placements/${enc(placementId)}`, {
        method: 'DELETE',
      })
    },

    // =========================================================================
    // 8. Site Operations: Editorial Docs (4 admin routes)
    // =========================================================================
    listSiteDocs(
      query?: {
        docType?: string
        published?: boolean
        category?: string
        locale?: string
        q?: string
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsEditorialDoc>> {
      return client.requestList<SiteOperationsEditorialDoc>('/api/v1/admin/site/docs', {
        query,
        signal,
      })
    },

    createSiteDoc(body: SiteOperationsCreateEditorialDocInput): Promise<SiteOperationsEditorialDoc> {
      return client.requestData<SiteOperationsEditorialDoc>('/api/v1/admin/site/docs', {
        method: 'POST',
        body,
      })
    },

    updateSiteDoc(
      docId: string,
      body: SiteOperationsUpdateEditorialDocInput,
    ): Promise<SiteOperationsEditorialDoc> {
      return client.requestData<SiteOperationsEditorialDoc>(
        `/api/v1/admin/site/docs/${enc(docId)}`,
        { method: 'PATCH', body },
      )
    },

    async deleteSiteDoc(docId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/site/docs/${enc(docId)}`, {
        method: 'DELETE',
      })
    },

    // =========================================================================
    // 9. Site Operations: Contests (6 admin routes + public read helpers)
    // =========================================================================
    listContests(
      query?: { status?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsContest>> {
      return client.requestList<SiteOperationsContest>('/api/v1/contests', { query, signal })
    },

    getContestDetail(contestId: string, signal?: AbortSignal): Promise<SiteOperationsContestDetail> {
      return client.requestData<SiteOperationsContestDetail>(`/api/v1/contests/${enc(contestId)}`, {
        signal,
      })
    },

    listContestEntries(
      contestId: string,
      query?: { page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsContestEntry>> {
      return client.requestList<SiteOperationsContestEntry>(
        `/api/v1/contests/${enc(contestId)}/entries`,
        { query, signal },
      )
    },

    createContest(body: SiteOperationsCreateContestInput): Promise<SiteOperationsContest> {
      return client.requestData<SiteOperationsContest>('/api/v1/admin/contests', {
        method: 'POST',
        body,
      })
    },

    updateContest(
      contestId: string,
      body: SiteOperationsUpdateContestInput,
    ): Promise<SiteOperationsContest> {
      return client.requestData<SiteOperationsContest>(`/api/v1/admin/contests/${enc(contestId)}`, {
        method: 'PATCH',
        body,
      })
    },

    syncContestEntries(
      contestId: string,
      body: SiteOperationsSyncContestEntriesInput,
    ): Promise<SiteOperationsSyncContestEntriesResult> {
      return client.requestData<SiteOperationsSyncContestEntriesResult>(
        `/api/v1/admin/contests/${enc(contestId)}/sync-entries`,
        { method: 'POST', body },
      )
    },

    scoreContestEntry(
      contestId: string,
      entryId: string,
      body: SiteOperationsScoreContestEntryInput,
    ): Promise<SiteOperationsContestEntry> {
      return client.requestData<SiteOperationsContestEntry>(
        `/api/v1/admin/contests/${enc(contestId)}/entries/${enc(entryId)}/score`,
        { method: 'POST', body },
      )
    },

    async settleContest(contestId: string): Promise<SiteOperationsSettleContestResult> {
      await requireHighSec()
      return client.requestData<SiteOperationsSettleContestResult>(
        `/api/v1/admin/contests/${enc(contestId)}/settle`,
        { method: 'POST', highSec: true },
      )
    },

    listContestRewards(
      contestId: string,
      signal?: AbortSignal,
    ): Promise<SiteOperationsContestReward[]> {
      return client.requestData<SiteOperationsContestReward[]>(
        `/api/v1/admin/contests/${enc(contestId)}/rewards`,
        { signal },
      )
    },

    // =========================================================================
    // 10. Site Operations: Support Tickets (4 admin routes)
    // =========================================================================
    listSupportTickets(
      query?: {
        status?: string
        category?: string
        priority?: string
        assignee?: string
        q?: string
        uid?: number
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsSupportTicket>> {
      return client.requestList<SiteOperationsSupportTicket>('/api/v1/admin/support-tickets', {
        query,
        signal,
      })
    },

    getSupportTicket(
      ticketId: string,
      signal?: AbortSignal,
    ): Promise<SiteOperationsSupportTicketDetail> {
      return client.requestData<SiteOperationsSupportTicketDetail>(
        `/api/v1/admin/support-tickets/${enc(ticketId)}`,
        { signal },
      )
    },

    updateSupportTicket(
      ticketId: string,
      body: SiteOperationsAdminUpdateTicketInput,
    ): Promise<SiteOperationsSupportTicket> {
      return client.requestData<SiteOperationsSupportTicket>(
        `/api/v1/admin/support-tickets/${enc(ticketId)}`,
        { method: 'PATCH', body },
      )
    },

    replySupportTicket(
      ticketId: string,
      body: SiteOperationsAdminTicketReplyInput,
    ): Promise<SiteOperationsSupportTicketDetail> {
      return client.requestData<SiteOperationsSupportTicketDetail>(
        `/api/v1/admin/support-tickets/${enc(ticketId)}/messages`,
        { method: 'POST', body },
      )
    },

    // =========================================================================
    // 11. Site Operations: Status & Incidents (4 admin routes + public reads)
    // =========================================================================
    getStatusSummary(signal?: AbortSignal): Promise<SiteOperationsStatusSummary> {
      return client.requestData<SiteOperationsStatusSummary>('/api/v1/status', { signal })
    },

    listStatusIncidents(
      query?: { status?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SiteOperationsStatusIncident>> {
      return client.requestList<SiteOperationsStatusIncident>('/api/v1/status/incidents', {
        query,
        signal,
      })
    },

    triggerHealthSample(): Promise<SiteOperationsHealthSample[]> {
      return client.requestData<SiteOperationsHealthSample[]>('/api/v1/admin/status/sample', {
        method: 'POST',
      })
    },

    createStatusIncident(
      body: SiteOperationsCreateIncidentInput,
    ): Promise<SiteOperationsStatusIncident> {
      return client.requestData<SiteOperationsStatusIncident>('/api/v1/admin/status/incidents', {
        method: 'POST',
        body,
      })
    },

    updateStatusIncident(
      incidentId: string,
      body: SiteOperationsUpdateIncidentInput,
    ): Promise<SiteOperationsStatusIncident> {
      return client.requestData<SiteOperationsStatusIncident>(
        `/api/v1/admin/status/incidents/${enc(incidentId)}`,
        { method: 'PATCH', body },
      )
    },

    addStatusIncidentUpdate(
      incidentId: string,
      body: SiteOperationsAddIncidentUpdateInput,
    ): Promise<SiteOperationsStatusIncident> {
      return client.requestData<SiteOperationsStatusIncident>(
        `/api/v1/admin/status/incidents/${enc(incidentId)}/updates`,
        { method: 'POST', body },
      )
    },

    // =========================================================================
    // 12. System SRE Queues, Maintenance, HotCache & Mail Delivery Receipts
    // =========================================================================
    listSystemJobs(
      query?: { queue?: string; state?: string; kind?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<SiteSystemJobsListData> {
      return client.requestData<SiteSystemJobsListData>('/api/v1/admin/system/jobs', {
        query,
        signal,
      })
    },

    async retrySystemJob(jobId: string): Promise<SiteSystemJob> {
      await requireHighSec()
      return client.requestData<SiteSystemJob>(`/api/v1/admin/system/jobs/${enc(jobId)}/retry`, {
        method: 'POST',
        highSec: true,
      })
    },

    async cancelSystemJob(jobId: string): Promise<SiteSystemJob> {
      await requireHighSec()
      return client.requestData<SiteSystemJob>(`/api/v1/admin/system/jobs/${enc(jobId)}/cancel`, {
        method: 'POST',
        highSec: true,
      })
    },

    listSystemJobSchedules(signal?: AbortSignal): Promise<SiteSystemJobSchedule[]> {
      return client.requestData<SiteSystemJobSchedule[]>('/api/v1/admin/system/job-schedules', {
        signal,
      })
    },

    async triggerSystemJobSchedule(scheduleId: string): Promise<SiteSystemTriggerScheduleData> {
      await requireHighSec()
      return client.requestData<SiteSystemTriggerScheduleData>(
        `/api/v1/admin/system/job-schedules/${enc(scheduleId)}/trigger`,
        { method: 'POST', highSec: true },
      )
    },

    listSystemOutbox(
      query?: { status?: string; topic?: string; limit?: number },
      signal?: AbortSignal,
    ): Promise<SiteSystemOutboxListData> {
      return client.requestData<SiteSystemOutboxListData>('/api/v1/admin/system/outbox', {
        query,
        signal,
      })
    },

    async replaySystemOutbox(body: SiteSystemOutboxReplayInput): Promise<SiteSystemOutboxReplayData> {
      await requireHighSec()
      return client.requestData<SiteSystemOutboxReplayData>('/api/v1/admin/system/outbox/replay', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    getSystemMaintenanceCatalog(signal?: AbortSignal): Promise<SiteSystemMaintenanceCatalog> {
      return client.requestData<SiteSystemMaintenanceCatalog>('/api/v1/admin/system/maintenance', {
        signal,
      })
    },

    async runSystemMaintenance(
      body: SiteSystemMaintenanceRunInput,
    ): Promise<SiteSystemMaintenanceReport> {
      await requireHighSec()
      return client.requestData<SiteSystemMaintenanceReport>('/api/v1/admin/system/maintenance', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    getSystemHotCacheStats(signal?: AbortSignal): Promise<SiteSystemHotCacheStats> {
      return client.requestData<SiteSystemHotCacheStats>('/api/v1/admin/system/hotcache', {
        signal,
      })
    },

    async flushSystemHotCache(
      body: SiteSystemHotCacheFlushInput,
    ): Promise<SiteSystemHotCacheFlushData> {
      await requireHighSec()
      return client.requestData<SiteSystemHotCacheFlushData>('/api/v1/admin/system/hotcache', {
        method: 'POST',
        highSec: true,
        body,
      })
    },

    listMailDeliveries(
      query?: { before?: string; afterId?: string },
      signal?: AbortSignal,
    ): Promise<VerificationDeliveryReceiptsList> {
      return client.requestData<VerificationDeliveryReceiptsList>('/api/v1/admin/mail-deliveries', {
        query,
        signal,
      })
    },

    ackMailDelivery(
      deliveryId: string,
      body: VerificationAckDeliveryInput,
    ): Promise<VerificationAckDeliveryData> {
      return client.requestData<VerificationAckDeliveryData>(
        `/api/v1/admin/mail-deliveries/${enc(deliveryId)}/ack`,
        { method: 'POST', body },
      )
    },
  }
}
