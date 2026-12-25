import { useApiClient, usePagedQuery } from '~/platform/data'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { toValue, type MaybeRefOrGetter } from 'vue'
import type {
  DmcaClaimStatus,
  ModerationAdjustCreditScoreRequest,
  ModerationAdjustCreditScoreResult,
  ModerationAppeal,
  ModerationAppealStatus,
  ModerationBatchResolveCasesRequest,
  ModerationBatchResolveResult,
  ModerationCapability,
  ModerationCapabilityRestriction,
  ModerationCase,
  ModerationCaseDetail,
  ModerationCaseSort,
  ModerationCaseStatus,
  ModerationCommunityNote,
  ModerationCommunityNoteStatus,
  ModerationCreateJuryCaseRequest,
  ModerationCreateSensitiveWordRequest,
  ModerationDrawQASamplesRequest,
  ModerationImportSensitiveWordsRequest,
  ModerationImportSensitiveWordsResult,
  ModerationJuryCaseAdmin,
  ModerationJuryCasePublic,
  ModerationJuryCaseStatus,
  ModerationOverrideCommunityNoteRequest,
  ModerationOverrideJuryCaseRequest,
  ModerationQASample,
  ModerationQASamplesList,
  ModerationQASamplesPage,
  ModerationQASampleStatus,
  ModerationQAVerdict,
  ModerationReopenCaseRequest,
  ModerationResolveAppealRequest,
  ModerationResolveCaseRequest,
  ModerationReviewQASampleRequest,
  ModerationReviewQASampleResult,
  ModerationSensitiveWord,
  ModerationSensitiveWordDryRun,
  ModerationSetCapabilityRestrictionRequest,
  ModerationSetCapabilityRestrictionResult,
  ModerationUpdateSensitiveWordRequest,
  ModerationUserGovernanceSummary,
  RiskActorKind,
  RiskControlCreateQuarantinedActorRequest,
  RiskControlIncident,
  RiskControlIncidentSummary,
  RiskControlQuarantinedActor,
  RiskControlRollbackIncidentResult,
  RiskIncidentKind,
  RiskIncidentStatus,
  SensitiveWordTier,
  SourceReplacementStatus,
  StudioCollisionAlert,
  StudioCollisionAlertStatus,
  StudioDMCAClaim,
  StudioResolveDMCAClaimRequest,
  StudioSourceReplacement,
  StudioUpdateCollisionAlertRequest,
} from './moderationTypes.ts'

export const moderationKeys = {
  all: ['moderation'] as const,
  cases: (params?: Record<string, unknown>) => ['moderation', 'cases', params ?? {}] as const,
  caseDetail: (caseId: string) => ['moderation', 'case-detail', caseId] as const,
  qaSamples: (params?: Record<string, unknown>) => ['moderation', 'qa-samples', params ?? {}] as const,
  sensitiveWords: (params?: Record<string, unknown>) => ['moderation', 'sensitive-words', params ?? {}] as const,
  appeals: (params?: Record<string, unknown>) => ['moderation', 'appeals', params ?? {}] as const,
  juryCases: (params?: Record<string, unknown>) => ['moderation', 'jury-cases', params ?? {}] as const,
  communityNotes: (params?: Record<string, unknown>) => ['moderation', 'community-notes', params ?? {}] as const,
  userGovernance: (uid: number, accountId?: string) => ['moderation', 'user-governance', uid, accountId ?? ''] as const,
  userRestrictions: (uid: number, includeExpired: boolean, accountId?: string) =>
    ['moderation', 'user-restrictions', uid, includeExpired, accountId ?? ''] as const,
  riskSummary: ['moderation', 'risk-summary'] as const,
  riskIncidents: (params?: Record<string, unknown>) => ['moderation', 'risk-incidents', params ?? {}] as const,
  quarantined: (params?: Record<string, unknown>) => ['moderation', 'risk-quarantined', params ?? {}] as const,
  copyrightClaims: (params?: Record<string, unknown>) => ['moderation', 'copyright-claims', params ?? {}] as const,
  copyrightAlerts: (params?: Record<string, unknown>) => ['moderation', 'copyright-alerts', params ?? {}] as const,
  sourceReplacements: (params?: Record<string, unknown>) =>
    ['moderation', 'source-replacements', params ?? {}] as const,
}

// =============================================================================
// 1. Moderation Workbench & QA Samples (9 endpoints)
// =============================================================================

export interface ListCasesParams {
  status?: 'all' | ModerationCaseStatus | ''
  targetType?: string
  minPriority?: number | string
  q?: string
  sort?: ModerationCaseSort | ''
  page?: number
  pageSize?: number
}

export function useModerationCasesQuery(params: MaybeRefOrGetter<ListCasesParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<ModerationCase>({
    enabled,
    queryKey: () => moderationKeys.cases(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/moderation/cases',
    query: () => {
      const p = toValue(params)
      const parsedMin = p.minPriority !== undefined && p.minPriority !== ''
        ? Number.parseInt(String(p.minPriority), 10)
        : undefined
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        targetType: p.targetType?.trim() || undefined,
        minPriority: parsedMin !== undefined && Number.isFinite(parsedMin) && parsedMin >= 0 ? parsedMin : undefined,
        q: p.q?.trim() || undefined,
        sort: p.sort || 'priority',
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useModerationCaseDetailQuery(caseId: MaybeRefOrGetter<string | null | undefined>) {
  const client = useApiClient()
  return useQuery<ModerationCaseDetail>({
    queryKey: () => moderationKeys.caseDetail(toValue(caseId) ?? ''),
    enabled: () => Boolean(toValue(caseId)?.trim()),
    queryFn: ({ signal }) => {
      const id = toValue(caseId)?.trim() ?? ''
      return client.requestData<ModerationCaseDetail>(
        `/api/v1/admin/moderation/cases/${encodeURIComponent(id)}`,
        { signal },
      )
    },
  })
}

export function useClaimModerationCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (caseId: string) =>
      client.requestData<ModerationCase>(
        `/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/claim`,
        { method: 'POST' },
      ),
    onSuccess: (_data, caseId) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'cases'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.caseDetail(caseId) })
    },
  })
}

export function useReleaseModerationCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (caseId: string) =>
      client.requestData<ModerationCase>(
        `/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/release`,
        { method: 'POST' },
      ),
    onSuccess: (_data, caseId) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'cases'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.caseDetail(caseId) })
    },
  })
}

export function useResolveModerationCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ caseId, payload }: { caseId: string; payload: ModerationResolveCaseRequest }) =>
      client.requestData<ModerationCase>(
        `/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/resolve`,
        { method: 'POST', body: payload },
      ),
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'cases'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.caseDetail(vars.caseId) })
    },
  })
}

export function useReopenModerationCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ caseId, payload }: { caseId: string; payload?: ModerationReopenCaseRequest }) =>
      client.requestData<ModerationCase>(
        `/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/reopen`,
        { method: 'POST', body: payload ?? {} },
      ),
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'cases'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.caseDetail(vars.caseId) })
    },
  })
}

export function useBatchResolveModerationCasesMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: ModerationBatchResolveCasesRequest) =>
      client.requestData<ModerationBatchResolveResult>(
        '/api/v1/admin/moderation/cases/batch-resolve',
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'cases'] })
      void qc.invalidateQueries({ queryKey: ['moderation', 'case-detail'] })
    },
  })
}

export interface ListQASamplesParams {
  status?: ModerationQASampleStatus | ''
  reviewerAccountId?: string
  verdict?: ModerationQAVerdict | ''
  page?: number
  pageSize?: number
}

export function useQASamplesQuery(
  params: MaybeRefOrGetter<ListQASamplesParams>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  const client = useApiClient()
  return useQuery<ModerationQASamplesPage>({
    queryKey: () => moderationKeys.qaSamples(toValue(params) as Record<string, unknown>),
    enabled: () => (enabled === undefined ? true : Boolean(toValue(enabled))),
    placeholderData: keepPreviousData,
    queryFn: async ({ signal }) => {
      const p = toValue(params)
      const page = p.page ?? 1
      const pageSize = p.pageSize ?? 20
      const env = await client.request<ModerationQASamplesList>('/api/v1/admin/moderation/qa-samples', {
        query: {
          status: p.status || undefined,
          reviewerAccountId: p.reviewerAccountId?.trim() || undefined,
          verdict: p.verdict || undefined,
          page,
          pageSize,
        },
        signal,
      })
      const items = env.data?.items ?? []
      const stats = env.data?.stats
      const meta = env.meta?.page
      return {
        items,
        stats,
        pageMeta: {
          page: meta?.page ?? page,
          pageSize: meta?.pageSize ?? pageSize,
          total: meta?.total ?? items.length,
          hasMore: Boolean(meta?.hasMore ?? meta?.hasNext ?? false),
          nextCursor: meta?.nextCursor,
        },
      }
    },
  })
}

export function useDrawQASamplesMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: ModerationDrawQASamplesRequest) =>
      client.requestData<ModerationQASample[]>('/api/v1/admin/moderation/qa-samples/draw', {
        method: 'POST',
        body: payload,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'qa-samples'] })
    },
  })
}

export function useReviewQASampleMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ sampleId, payload }: { sampleId: string; payload: ModerationReviewQASampleRequest }) =>
      client.requestData<ModerationReviewQASampleResult>(
        `/api/v1/admin/moderation/qa-samples/${encodeURIComponent(sampleId)}/review`,
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'qa-samples'] })
    },
  })
}

// =============================================================================
// 2. Sensitive Words & Test Sandbox (6 endpoints)
// =============================================================================

export interface ListSensitiveWordsParams {
  tier?: SensitiveWordTier | ''
  category?: string
  q?: string
  enabled?: '' | 'true' | 'false'
  page?: number
  pageSize?: number
}

export function useSensitiveWordsQuery(params: MaybeRefOrGetter<ListSensitiveWordsParams>) {
  return usePagedQuery<ModerationSensitiveWord>({
    queryKey: () => moderationKeys.sensitiveWords(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/moderation/sensitive-words',
    query: () => {
      const p = toValue(params)
      return {
        tier: p.tier || undefined,
        category: p.category?.trim() || undefined,
        q: p.q?.trim() || undefined,
        enabled: p.enabled === 'true' ? true : p.enabled === 'false' ? false : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useCreateSensitiveWordMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: ModerationCreateSensitiveWordRequest) =>
      client.requestData<ModerationSensitiveWord | ModerationImportSensitiveWordsResult>(
        '/api/v1/admin/moderation/sensitive-words',
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'sensitive-words'] })
    },
  })
}

export function useUpdateSensitiveWordMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ wordId, payload }: { wordId: string; payload: ModerationUpdateSensitiveWordRequest }) =>
      client.requestData<ModerationSensitiveWord>(
        `/api/v1/admin/moderation/sensitive-words/${encodeURIComponent(wordId)}`,
        { method: 'PATCH', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'sensitive-words'] })
    },
  })
}

export function useDeleteSensitiveWordMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (wordId: string) =>
      client.request(`/api/v1/admin/moderation/sensitive-words/${encodeURIComponent(wordId)}`, {
        method: 'DELETE',
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'sensitive-words'] })
    },
  })
}

export function useImportSensitiveWordsMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: ModerationImportSensitiveWordsRequest) =>
      client.requestData<ModerationImportSensitiveWordsResult>(
        '/api/v1/admin/moderation/sensitive-words/import',
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'sensitive-words'] })
    },
  })
}

export function useTestSensitiveWordsMutation() {
  const client = useApiClient()
  return useMutation({
    mutationFn: (text: string) =>
      client.requestData<ModerationSensitiveWordDryRun>('/api/v1/admin/moderation/sensitive-words/test', {
        method: 'POST',
        body: { text },
      }),
  })
}

// =============================================================================
// 3. Appeals, Jury & User Governance (7 endpoints)
// =============================================================================

export interface ListAppealsParams {
  status?: 'all' | ModerationAppealStatus | ''
  page?: number
  pageSize?: number
}

export function useAppealsQuery(params: MaybeRefOrGetter<ListAppealsParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<ModerationAppeal>({
    enabled,
    queryKey: () => moderationKeys.appeals(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/appeals',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useResolveAppealMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ appealId, payload }: { appealId: string; payload: ModerationResolveAppealRequest }) =>
      client.requestData<ModerationAppeal>(
        `/api/v1/admin/appeals/${encodeURIComponent(appealId)}/resolve`,
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'appeals'] })
    },
  })
}

export interface ListJuryCasesParams {
  status?: 'all' | ModerationJuryCaseStatus | ''
  page?: number
  pageSize?: number
}

export function useJuryCasesQuery(params: MaybeRefOrGetter<ListJuryCasesParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<ModerationJuryCaseAdmin>({
    enabled,
    queryKey: () => moderationKeys.juryCases(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/jury/cases',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useCreateJuryCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: ModerationCreateJuryCaseRequest) =>
      client.requestData<ModerationJuryCasePublic>('/api/v1/admin/jury/cases', {
        method: 'POST',
        body: payload,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'jury-cases'] })
    },
  })
}

export function useOverrideJuryCaseMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ juryCaseId, payload }: { juryCaseId: string; payload: ModerationOverrideJuryCaseRequest }) =>
      client.requestData<ModerationJuryCaseAdmin>(
        `/api/v1/admin/jury/cases/${encodeURIComponent(juryCaseId)}/override`,
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'jury-cases'] })
    },
  })
}

export interface ListCommunityNotesParams {
  status?: 'all' | ModerationCommunityNoteStatus | ''
  q?: string
  page?: number
  pageSize?: number
}

export function useCommunityNotesQuery(params: MaybeRefOrGetter<ListCommunityNotesParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<ModerationCommunityNote>({
    enabled,
    queryKey: () => moderationKeys.communityNotes(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/community-notes',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        q: p.q?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useOverrideCommunityNoteMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ noteId, payload }: { noteId: string; payload: ModerationOverrideCommunityNoteRequest }) =>
      client.requestData<ModerationCommunityNote>(
        `/api/v1/admin/community-notes/${encodeURIComponent(noteId)}`,
        { method: 'PATCH', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'community-notes'] })
    },
  })
}

export function useUserGovernanceQuery(
  uid: MaybeRefOrGetter<number | null | undefined>,
  accountId?: MaybeRefOrGetter<string | undefined>,
) {
  const client = useApiClient()
  return useQuery<ModerationUserGovernanceSummary>({
    queryKey: () => moderationKeys.userGovernance(Number(toValue(uid) ?? 0), toValue(accountId)),
    enabled: () => {
      const v = Number(toValue(uid) ?? 0)
      return Number.isFinite(v) && v > 0
    },
    queryFn: ({ signal }) => {
      const targetUid = Number(toValue(uid))
      return client.requestData<ModerationUserGovernanceSummary>(
        `/api/v1/admin/users/${encodeURIComponent(String(targetUid))}/governance`,
        {
          query: { accountId: toValue(accountId)?.trim() || undefined },
          signal,
        },
      )
    },
  })
}

export function useUserCapabilityRestrictionsQuery(
  uid: MaybeRefOrGetter<number | null | undefined>,
  includeExpired: MaybeRefOrGetter<boolean> = false,
  accountId?: MaybeRefOrGetter<string | undefined>,
) {
  const client = useApiClient()
  return useQuery<ModerationCapabilityRestriction[]>({
    queryKey: () =>
      moderationKeys.userRestrictions(
        Number(toValue(uid) ?? 0),
        Boolean(toValue(includeExpired)),
        toValue(accountId),
      ),
    enabled: () => {
      const v = Number(toValue(uid) ?? 0)
      return Number.isFinite(v) && v > 0
    },
    queryFn: ({ signal }) => {
      const targetUid = Number(toValue(uid))
      return client.requestData<ModerationCapabilityRestriction[]>(
        `/api/v1/admin/users/${encodeURIComponent(String(targetUid))}/capability-restrictions`,
        {
          query: {
            includeExpired: Boolean(toValue(includeExpired)) || undefined,
            accountId: toValue(accountId)?.trim() || undefined,
          },
          signal,
        },
      )
    },
  })
}

export function useSetUserCapabilityRestrictionMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ uid, payload }: { uid: number; payload: ModerationSetCapabilityRestrictionRequest }) =>
      client.requestData<ModerationSetCapabilityRestrictionResult>(
        `/api/v1/admin/users/${encodeURIComponent(String(uid))}/capability-restrictions`,
        { method: 'PUT', body: payload },
      ),
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'user-restrictions', vars.uid] })
      void qc.invalidateQueries({ queryKey: ['moderation', 'user-governance', vars.uid] })
    },
  })
}

export function useRevokeUserCapabilityRestrictionMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({
      uid,
      capability,
      accountId,
    }: {
      uid: number
      capability: ModerationCapability
      accountId?: string
    }) =>
      client.request(
        `/api/v1/admin/users/${encodeURIComponent(String(uid))}/capability-restrictions/${encodeURIComponent(capability)}`,
        {
          method: 'DELETE',
          query: { accountId: accountId?.trim() || undefined },
        },
      ),
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'user-restrictions', vars.uid] })
      void qc.invalidateQueries({ queryKey: ['moderation', 'user-governance', vars.uid] })
    },
  })
}

export function useAdjustUserCreditScoreMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ uid, payload }: { uid: number; payload: ModerationAdjustCreditScoreRequest }) =>
      client.requestData<ModerationAdjustCreditScoreResult>(
        `/api/v1/admin/users/${encodeURIComponent(String(uid))}/credit-score/adjust`,
        { method: 'POST', body: payload },
      ),
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'user-governance', vars.uid] })
    },
  })
}

// =============================================================================
// 4. Risk Control & Quarantine (7 endpoints)
// =============================================================================

export function useRiskSummaryQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const client = useApiClient()
  return useQuery<RiskControlIncidentSummary>({
    queryKey: moderationKeys.riskSummary,
    enabled: () => Boolean(toValue(enabled)),
    queryFn: ({ signal }) => client.requestData<RiskControlIncidentSummary>('/api/v1/admin/risk/summary', { signal }),
  })
}

export interface ListRiskIncidentsParams {
  status?: 'all' | RiskIncidentStatus | ''
  kind?: RiskIncidentKind | ''
  page?: number
  pageSize?: number
}

export function useRiskIncidentsQuery(params: MaybeRefOrGetter<ListRiskIncidentsParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<RiskControlIncident>({
    enabled,
    queryKey: () => moderationKeys.riskIncidents(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/risk/incidents',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        kind: p.kind || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useDismissRiskIncidentMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ incidentId, reason }: { incidentId: string; reason?: string }) =>
      client.requestData<RiskControlIncident>(
        `/api/v1/admin/risk/incidents/${encodeURIComponent(incidentId)}/dismiss`,
        { method: 'POST', body: reason?.trim() ? { reason: reason.trim() } : {} },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'risk-incidents'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.riskSummary })
    },
  })
}

export function useRollbackRiskIncidentMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ incidentId, reason }: { incidentId: string; reason?: string }) =>
      client.requestData<RiskControlRollbackIncidentResult>(
        `/api/v1/admin/risk/incidents/${encodeURIComponent(incidentId)}/rollback`,
        { method: 'POST', body: reason?.trim() ? { reason: reason.trim() } : {} },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'risk-incidents'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.riskSummary })
    },
  })
}

export interface ListQuarantinedParams {
  actorKind?: RiskActorKind | ''
  page?: number
  pageSize?: number
}

export function useQuarantinedActorsQuery(
  params: MaybeRefOrGetter<ListQuarantinedParams>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<RiskControlQuarantinedActor>({
    queryKey: () => moderationKeys.quarantined(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/risk/quarantined',
    enabled,
    query: () => {
      const p = toValue(params)
      return {
        actorKind: p.actorKind || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useCreateQuarantinedActorMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: RiskControlCreateQuarantinedActorRequest) =>
      client.requestData<RiskControlQuarantinedActor>('/api/v1/admin/risk/quarantined', {
        method: 'POST',
        body: payload,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'risk-quarantined'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.riskSummary })
    },
  })
}

export function useReleaseQuarantinedActorMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (actorKey: string) =>
      client.request(`/api/v1/admin/risk/quarantined/${encodeURIComponent(actorKey)}`, {
        method: 'DELETE',
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'risk-quarantined'] })
      void qc.invalidateQueries({ queryKey: moderationKeys.riskSummary })
    },
  })
}

// =============================================================================
// 5. Copyright / DMCA & Studio Source Replacements (5 endpoints)
// =============================================================================

export interface ListCopyrightClaimsParams {
  status?: 'all' | DmcaClaimStatus | ''
  page?: number
  pageSize?: number
}

export function useCopyrightClaimsQuery(params: MaybeRefOrGetter<ListCopyrightClaimsParams>, enabled: MaybeRefOrGetter<boolean> = true) {
  return usePagedQuery<StudioDMCAClaim>({
    enabled,
    queryKey: () => moderationKeys.copyrightClaims(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/copyright/claims',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useResolveCopyrightClaimMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ claimId, payload }: { claimId: string; payload: StudioResolveDMCAClaimRequest }) =>
      client.requestData<StudioDMCAClaim>(
        `/api/v1/admin/copyright/claims/${encodeURIComponent(claimId)}/resolve`,
        { method: 'POST', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'copyright-claims'] })
    },
  })
}

export interface ListCopyrightAlertsParams {
  status?: 'all' | StudioCollisionAlertStatus | ''
  page?: number
  pageSize?: number
}

export function useCopyrightAlertsQuery(
  params: MaybeRefOrGetter<ListCopyrightAlertsParams>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<StudioCollisionAlert>({
    queryKey: () => moderationKeys.copyrightAlerts(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/copyright/alerts',
    enabled,
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useUpdateCopyrightAlertMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ alertId, payload }: { alertId: string; payload: StudioUpdateCollisionAlertRequest }) =>
      client.requestData<StudioCollisionAlert>(
        `/api/v1/admin/copyright/alerts/${encodeURIComponent(alertId)}`,
        { method: 'PATCH', body: payload },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'copyright-alerts'] })
    },
  })
}

export interface ListSourceReplacementsParams {
  status?: 'all' | SourceReplacementStatus | ''
  page?: number
  pageSize?: number
}

export function useSourceReplacementsQuery(
  params: MaybeRefOrGetter<ListSourceReplacementsParams>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<StudioSourceReplacement>({
    queryKey: () => moderationKeys.sourceReplacements(toValue(params) as Record<string, unknown>),
    path: '/api/v1/admin/studio/source-replacements',
    enabled,
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
  })
}

export function useApproveSourceReplacementMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ replacementId, note }: { replacementId: string; note?: string }) =>
      client.requestData<StudioSourceReplacement>(
        `/api/v1/admin/studio/source-replacements/${encodeURIComponent(replacementId)}/approve`,
        { method: 'POST', body: note?.trim() ? { note: note.trim() } : {} },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'source-replacements'] })
    },
  })
}

export function useRejectSourceReplacementMutation() {
  const client = useApiClient()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ replacementId, note }: { replacementId: string; note?: string }) =>
      client.requestData<StudioSourceReplacement>(
        `/api/v1/admin/studio/source-replacements/${encodeURIComponent(replacementId)}/reject`,
        { method: 'POST', body: note?.trim() ? { note: note.trim() } : {} },
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['moderation', 'source-replacements'] })
    },
  })
}
