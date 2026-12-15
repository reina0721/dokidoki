import type { DokiDokiClient, NormalizedPage, components } from '~/sdk'

type ApiSchemas = components['schemas']

// ---------------------------------------------------------------------------
// Shared Community Types (Derived from OpenAPI)
// ---------------------------------------------------------------------------

export type CommunityAgeRating = ApiSchemas['MomentsMoment']['ageRating']
export type CommunityAuthorCard = ApiSchemas['ArticlesAuthorCard']

export type CommunityPageQuery = {
  page?: number
  pageSize?: number
}

// ---------------------------------------------------------------------------
// Page 1: Content Governance (Derived from OpenAPI)
// ---------------------------------------------------------------------------

// --- 1.1 Moments (4) ---

export type MomentsMediaItem = ApiSchemas['MomentsMediaItem']
export type MomentsMoment = ApiSchemas['MomentsMoment']
export type MomentsApproveRequest = ApiSchemas['MomentsApproveRequest']
export type MomentsRejectRequest = ApiSchemas['MomentsRejectRequest']

// --- 1.2 Articles ---

export type ArticlesSummary = ApiSchemas['ArticlesSummary']
export type ArticlesDetail = ApiSchemas['ArticlesDetail']
export type ArticlesAdminApproveRequest = ApiSchemas['ArticlesAdminApproveRequest']
export type ArticlesAdminRejectRequest = ApiSchemas['ArticlesAdminRejectRequest']

// --- 1.3 Visual Works (3) ---

export type VisualWorksWork = ApiSchemas['VisualWorksWork']
export type VisualWorksKind = VisualWorksWork['kind']
export type VisualWorksSensitivity = VisualWorksWork['sensitivityRating']
export type VisualWorksStatus = VisualWorksWork['status']
export type VisualWorksPage = ApiSchemas['VisualWorksPage']

export type VisualWorksAdminListQuery = {
  status?: 'pending' | 'published' | 'rejected' | ''
  kind?: VisualWorksKind | ''
  sensitivity?: VisualWorksSensitivity | ''
  page?: number
  pageSize?: number
}

export type VisualWorksAdminApproveRequest = ApiSchemas['VisualWorksAdminApproveRequest']
export type VisualWorksAdminRejectRequest = ApiSchemas['VisualWorksAdminRejectRequest']

// --- 1.4 Q&A Answers (2) ---

export type QAQuestionSummary = ApiSchemas['QAQuestionSummary']
export type QAAnswer = ApiSchemas['QAAnswer']
export type QAAdminCollapseAnswerRequest = ApiSchemas['QAAdminCollapseAnswerRequest']

// --- 1.5 Wiki (5) ---

export type WikiDiffSegment = ApiSchemas['WikiDiffSegment']
export type WikiDiffSummary = ApiSchemas['WikiDiffSummary']
export type WikiDiffResult = ApiSchemas['WikiDiffResult']
export type WikiEntrySummary = ApiSchemas['WikiEntrySummary']
export type WikiEntryDetail = ApiSchemas['WikiEntryDetail']
export type WikiProposalSummary = ApiSchemas['WikiProposalSummary']
export type WikiProposalDetail = ApiSchemas['WikiProposalDetail']
export type WikiRevisionSummary = ApiSchemas['WikiRevisionSummary']
export type WikiLockEntryRequest = ApiSchemas['WikiLockEntryRequest']
export type WikiRollbackEntryRequest = ApiSchemas['WikiRollbackEntryRequest']
export type WikiRollbackResponse = ApiSchemas['WikiRollbackResponse']
export type WikiApproveProposalRequest = ApiSchemas['WikiApproveProposalRequest']
export type WikiApproveProposalResponse = ApiSchemas['WikiApproveProposalResponse']
export type WikiRejectProposalRequest = ApiSchemas['WikiRejectProposalRequest']

// ---------------------------------------------------------------------------
// Page 2: Discovery, Circles & Structure (Derived from OpenAPI)
// ---------------------------------------------------------------------------

// --- 2.1 Discovery Partitions, Weekly Picks & Catalog Upsert (7) ---

export type DiscoveryWeeklyPickItemInput = ApiSchemas['DiscoveryWeeklyPickItemInput']
export type DiscoveryKind = DiscoveryWeeklyPickItemInput['kind']
export type DiscoveryPartition = ApiSchemas['DiscoveryPartition']
export type DiscoveryCreatePartitionRequest = ApiSchemas['DiscoveryCreatePartitionRequest']
export type DiscoveryUpdatePartitionRequest = ApiSchemas['DiscoveryUpdatePartitionRequest']
export type DiscoveryWeeklyPickItem = ApiSchemas['DiscoveryWeeklyPickItem']
export type DiscoveryWeeklyPickIssue = ApiSchemas['DiscoveryWeeklyPickIssue']
export type DiscoveryCreateWeeklyPickRequest = ApiSchemas['DiscoveryCreateWeeklyPickRequest']
export type DiscoveryUpdateWeeklyPickRequest = ApiSchemas['DiscoveryUpdateWeeklyPickRequest']
export type DiscoveryUpsertItemRequest = ApiSchemas['DiscoveryUpsertItemRequest']
export type DiscoveryItem = ApiSchemas['DiscoveryItem']

// --- 2.2 Feed Groups (3) ---

export type FeedGroupsGroup = ApiSchemas['FeedGroupsGroup']
export type FeedGroupsApproval = ApiSchemas['FeedGroupsApproval']

// --- 2.3 Circles (3) ---

export type CirclesSummary = ApiSchemas['CirclesSummary']
export type CirclesJoinMode = CirclesSummary['joinMode']
export type CirclesStatus = CirclesSummary['status']
export type CirclesDetail = ApiSchemas['CirclesDetail']
export type CirclesAdminRejectRequest = ApiSchemas['CirclesAdminRejectRequest']

// --- 2.4 Topics Hosts (2) ---

export type TopicsHost = ApiSchemas['TopicsHost']
export type TopicsSummary = ApiSchemas['TopicsSummary']
export type TopicsDetail = ApiSchemas['TopicsDetail']

// ---------------------------------------------------------------------------
// Page 3: Search, Translation & Broadcasts (Derived from OpenAPI)
// ---------------------------------------------------------------------------

// --- 3.1 Search Ops (6) ---

export type SearchUpsertDocumentRequest = ApiSchemas['SearchUpsertDocumentRequest']
export type SearchDocumentKind = SearchUpsertDocumentRequest['kind']

export const SEARCH_DOCUMENT_KINDS: readonly SearchDocumentKind[] = [
  'video',
  'moment',
  'article',
  'qa',
  'post',
  'user',
  'favorite',
  'live',
  'entry',
  'topic',
  'subtitle',
  'illustration',
  'manga',
  'photo',
  'poll',
  'debate',
  'form',
  'tag',
] as const

export type SearchSchemaSyncResponse = ApiSchemas['SearchSchemaSyncResponse']
export type SearchSynonymGroup = ApiSchemas['SearchSynonymGroup']
export type SearchSynonymGroupInput = ApiSchemas['SearchSynonymGroupInput']
export type SearchSynonymsResponse = ApiSchemas['SearchSynonymsResponse']
export type SearchHotTerm = ApiSchemas['SearchHotTerm']
export type SearchHotBoardResponse = ApiSchemas['SearchHotBoardResponse']
export type SearchHotTermMutationInput = ApiSchemas['SearchHotTermMutationInput']
export type SearchUpsertDocumentResponse = ApiSchemas['SearchUpsertDocumentResponse']

// --- 3.2 Translation Cache (2) ---

export type TranslationCacheStatsResponse = ApiSchemas['TranslationCacheStatsResponse']
export type TranslationPurgeCacheResponse = ApiSchemas['TranslationPurgeCacheResponse']
export type TranslationPurgeScope = TranslationPurgeCacheResponse['scope']

// --- 3.3 System Notifications Broadcast (1) ---

export type NotificationsAdminSendSystemNoticeRequest = ApiSchemas['NotificationsAdminSendSystemNoticeRequest']
export type NotificationsSystemEventType = NonNullable<NotificationsAdminSendSystemNoticeRequest['eventType']>
export type NotificationsAdminSendSystemNoticeData = ApiSchemas['NotificationsAdminSendSystemNoticeData']

// ---------------------------------------------------------------------------
// Page 4: Culture, Growth, Vanity & Playgrounds (Derived from OpenAPI)
// ---------------------------------------------------------------------------

// --- 4.1 Growth (10) ---

export type GrowthAdminQuizQuestionData = ApiSchemas['GrowthAdminQuizQuestionData']
export type GrowthQuizDifficulty = GrowthAdminQuizQuestionData['difficulty']
export type GrowthCreateQuizQuestionRequest = ApiSchemas['GrowthCreateQuizQuestionRequest']
export type GrowthUpdateQuizQuestionRequest = ApiSchemas['GrowthUpdateQuizQuestionRequest']

export type GrowthTaskDefData = ApiSchemas['GrowthTaskDefData']
export type GrowthTaskKind = GrowthTaskDefData['kind']
export type GrowthCreateTaskDefRequest = ApiSchemas['GrowthCreateTaskDefRequest']
export type GrowthUpdateTaskDefRequest = ApiSchemas['GrowthUpdateTaskDefRequest']
export type GrowthAdminAdjustExpRequest = ApiSchemas['GrowthAdminAdjustExpRequest']
export type GrowthAdminAdjustExpData = ApiSchemas['GrowthAdminAdjustExpData']
export type GrowthGenerateAnnualReportRequest = ApiSchemas['GrowthGenerateAnnualReportRequest']
export type GrowthEnqueueAnnualReportData = ApiSchemas['GrowthEnqueueAnnualReportData']

// --- 4.2 Reactions / Coins (1) ---

export type ReactionsAdminGrantCoinsRequest = ApiSchemas['ReactionsAdminGrantCoinsRequest']
export type ReactionsAdminGrantCoinsData = ApiSchemas['ReactionsAdminGrantCoinsData']

// --- 4.3 Vanity IDs (6) ---

export type VanityVaultEntry = ApiSchemas['VanityVaultEntry']
export type VanityKind = VanityVaultEntry['kind']
export type VanityVaultStatus = VanityVaultEntry['status']
export type VanityTier = VanityVaultEntry['tier']
export type VanitySkipRule = ApiSchemas['VanitySkipRule']
export type VanitySkipPatternType = VanitySkipRule['patternType']
export type VanityPutSkipRulesRequest = ApiSchemas['VanityPutSkipRulesRequest']
export type VanityCreateVaultEntryRequest = ApiSchemas['VanityCreateVaultEntryRequest']
export type VanityVoucher = ApiSchemas['VanityVoucher']
export type VanityIssueVoucherRequest = ApiSchemas['VanityIssueVoucherRequest']

// --- 4.4 Playgrounds (12) ---

export type PlaygroundsAchievementCatalog = ApiSchemas['PlaygroundsAchievementCatalog']
export type PlaygroundsAchievementCriteriaType = PlaygroundsAchievementCatalog['criteriaType']
export type PlaygroundsCreateAchievementRequest = ApiSchemas['PlaygroundsCreateAchievementRequest']
export type PlaygroundsPatchAchievementRequest = ApiSchemas['PlaygroundsPatchAchievementRequest']
export type PlaygroundsGrantAchievementRequest = ApiSchemas['PlaygroundsGrantAchievementRequest']
export type PlaygroundsAchievementUnlock = ApiSchemas['PlaygroundsAchievementUnlock']
export type PlaygroundsAirdropAdmin = ApiSchemas['PlaygroundsAirdropAdmin']
export type PlaygroundsCreateAirdropRequest = ApiSchemas['PlaygroundsCreateAirdropRequest']
export type PlaygroundsPatchAirdropRequest = ApiSchemas['PlaygroundsPatchAirdropRequest']
export type PlaygroundsFestivalTheme = ApiSchemas['PlaygroundsFestivalTheme']
export type PlaygroundsCreateFestivalThemeRequest = ApiSchemas['PlaygroundsCreateFestivalThemeRequest']
export type PlaygroundsPatchFestivalThemeRequest = ApiSchemas['PlaygroundsPatchFestivalThemeRequest']

// ---------------------------------------------------------------------------
// Page 5: Open Platform & Federation (Derived from OpenAPI)
// ---------------------------------------------------------------------------

// --- 5.1 Open Platform Bots & Feeds (5) ---

export type OpenPlatformBot = ApiSchemas['OpenPlatformBot']
export type OpenPlatformBotListResponse = ApiSchemas['OpenPlatformBotListResponse']
export type OpenPlatformCreateBotRequest = ApiSchemas['OpenPlatformCreateBotRequest']
export type OpenPlatformCreateBotResponse = ApiSchemas['OpenPlatformCreateBotResponse']
export type OpenPlatformPatchBotRequest = ApiSchemas['OpenPlatformPatchBotRequest']
export type OpenPlatformSeedFeedItemRequest = ApiSchemas['OpenPlatformSeedFeedItemRequest']
export type OpenPlatformFeedScope = OpenPlatformSeedFeedItemRequest['scope']
export type OpenPlatformSeedFeedItemResponse = ApiSchemas['OpenPlatformSeedFeedItemResponse']

// --- 5.2 ActivityPub Federation Domains (3) ---

export type FederationDomainPolicy = ApiSchemas['FederationDomainPolicy']
export type FederationDomainAction = FederationDomainPolicy['action']
export type FederationDomainPolicyListResponse = ApiSchemas['FederationDomainPolicyListResponse']
export type FederationUpsertDomainPolicyRequest = ApiSchemas['FederationUpsertDomainPolicyRequest']

// ---------------------------------------------------------------------------
// Community administration endpoints
// ---------------------------------------------------------------------------

export const COMMUNITY_ADMIN_ENDPOINTS = [
  // Page 1: Content Governance (19)
  // Moments (4)
  'GET /api/v1/admin/moments/pending',
  'POST /api/v1/admin/moments/{momentId}/approve',
  'POST /api/v1/admin/moments/{momentId}/reject',
  'DELETE /api/v1/admin/moments/{momentId}',
  // Articles (5)
  'GET /api/v1/admin/articles/pending',
  'GET /api/v1/admin/articles/pending/{articleId}',
  'POST /api/v1/admin/articles/{articleId}/approve',
  'POST /api/v1/admin/articles/{articleId}/reject',
  'DELETE /api/v1/admin/articles/{articleId}',
  // Visual Works (3)
  'GET /api/v1/admin/visual-works',
  'POST /api/v1/admin/visual-works/{workId}/approve',
  'POST /api/v1/admin/visual-works/{workId}/reject',
  // Q&A Answers (2)
  'PUT /api/v1/admin/answers/{answerId}/collapse',
  'DELETE /api/v1/admin/answers/{answerId}/collapse',
  // Wiki (5)
  'PUT /api/v1/admin/wiki/entries/{entryRef}/lock',
  'DELETE /api/v1/admin/wiki/entries/{entryRef}/lock',
  'POST /api/v1/admin/wiki/entries/{entryRef}/rollback',
  'POST /api/v1/admin/wiki/proposals/{proposalId}/approve',
  'POST /api/v1/admin/wiki/proposals/{proposalId}/reject',

  // Page 2: Discovery, Circles & Structure (15)
  // Discovery Partitions, Weekly Picks & Items Upsert (7)
  'POST /api/v1/admin/partitions',
  'PATCH /api/v1/admin/partitions/{slug}',
  'DELETE /api/v1/admin/partitions/{slug}',
  'POST /api/v1/admin/discovery/weekly-picks',
  'PATCH /api/v1/admin/discovery/weekly-picks/{issueNumber}',
  'DELETE /api/v1/admin/discovery/weekly-picks/{issueNumber}',
  'POST /api/v1/admin/discovery/items/upsert',
  // Feed Groups (3)
  'GET /api/v1/admin/feed-groups/pending',
  'POST /api/v1/admin/feed-groups/{groupId}/approve',
  'DELETE /api/v1/admin/feed-groups/{groupId}',
  // Circles (3)
  'GET /api/v1/admin/circles/pending',
  'POST /api/v1/admin/circles/{circleId}/approve',
  'POST /api/v1/admin/circles/{circleId}/reject',
  // Topics Hosts (2)
  'PUT /api/v1/admin/topics/{topicRef}/hosts/{uid}',
  'DELETE /api/v1/admin/topics/{topicRef}/hosts/{uid}',

  // Page 3: Search, Translation & Broadcasts (9)
  // Search Ops (6)
  'POST /api/v1/admin/search/schema/sync',
  'GET /api/v1/admin/search/synonyms',
  'PUT /api/v1/admin/search/synonyms',
  'PUT /api/v1/admin/search/hot-terms',
  'POST /api/v1/admin/search/documents/upsert',
  'DELETE /api/v1/admin/search/documents/{kind}/{id}',
  // Translation Cache (2)
  'GET /api/v1/admin/translate/cache/stats',
  'DELETE /api/v1/admin/translate/cache',
  // System Notifications Broadcast (1)
  'POST /api/v1/admin/notifications/system',

  // Page 4: Culture, Growth, Vanity & Playgrounds (29)
  // Growth (10)
  'GET /api/v1/admin/quizzes/questions',
  'POST /api/v1/admin/quizzes/questions',
  'PATCH /api/v1/admin/quizzes/questions/{questionId}',
  'DELETE /api/v1/admin/quizzes/questions/{questionId}',
  'GET /api/v1/admin/tasks',
  'POST /api/v1/admin/tasks',
  'PATCH /api/v1/admin/tasks/{taskId}',
  'DELETE /api/v1/admin/tasks/{taskId}',
  'POST /api/v1/admin/users/{uid}/exp/adjust',
  'POST /api/v1/admin/annual-reports/{year}/generate',
  // Reactions / Coins (1)
  'POST /api/v1/admin/users/{uid}/coins/grant',
  // Vanity IDs (6)
  'GET /api/v1/admin/vanity/skip-rules',
  'PUT /api/v1/admin/vanity/skip-rules',
  'GET /api/v1/admin/vanity/vault',
  'POST /api/v1/admin/vanity/vault',
  'DELETE /api/v1/admin/vanity/vault/{entryId}',
  'POST /api/v1/admin/vanity/vouchers',
  // Playgrounds (12)
  'POST /api/v1/admin/achievements',
  'PATCH /api/v1/admin/achievements/{achievementId}',
  'DELETE /api/v1/admin/achievements/{achievementId}',
  'POST /api/v1/admin/users/{uid}/achievements/{achievementId}/grant',
  'GET /api/v1/admin/airdrops',
  'POST /api/v1/admin/airdrops',
  'PATCH /api/v1/admin/airdrops/{airdropId}',
  'DELETE /api/v1/admin/airdrops/{airdropId}',
  'GET /api/v1/admin/site/festival-themes',
  'POST /api/v1/admin/site/festival-themes',
  'PATCH /api/v1/admin/site/festival-themes/{themeId}',
  'DELETE /api/v1/admin/site/festival-themes/{themeId}',

  // Page 5: Open Platform & Federation (8)
  // Open Platform Bots & Feeds (5)
  'GET /api/v1/admin/bots',
  'POST /api/v1/admin/bots',
  'PATCH /api/v1/admin/bots/{botId}',
  'DELETE /api/v1/admin/bots/{botId}',
  'POST /api/v1/admin/feeds/items',
  // ActivityPub Federation Domains (3)
  'GET /api/v1/admin/federation/domains',
  'PUT /api/v1/admin/federation/domains/{domain}',
  'DELETE /api/v1/admin/federation/domains/{domain}',
] as const

const enc = (val: string) => encodeURIComponent(val.trim())

export function createCommunityApi(client: DokiDokiClient) {
  return {
    // =========================================================================
    // Page 1: Content Governance
    // =========================================================================

    // --- Moments (4) ---
    listPendingMoments(query: CommunityPageQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<MomentsMoment>> {
      return client.requestList<MomentsMoment>('/api/v1/admin/moments/pending', {
        query: { page: query.page, pageSize: query.pageSize },
        signal,
      })
    },

    approveMoment(momentId: string, body?: MomentsApproveRequest): Promise<MomentsMoment> {
      return client.requestData<MomentsMoment>(`/api/v1/admin/moments/${enc(momentId)}/approve`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    rejectMoment(momentId: string, body?: MomentsRejectRequest): Promise<MomentsMoment> {
      return client.requestData<MomentsMoment>(`/api/v1/admin/moments/${enc(momentId)}/reject`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    async deleteMoment(momentId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/moments/${enc(momentId)}`, {
        method: 'DELETE',
      })
    },

    // --- Articles ---
    listPendingArticles(query: CommunityPageQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<ArticlesSummary>> {
      return client.requestList<ArticlesSummary>('/api/v1/admin/articles/pending', {
        query: { page: query.page, pageSize: query.pageSize },
        signal,
      })
    },

    getPendingArticle(articleId: string, signal?: AbortSignal): Promise<ArticlesDetail> {
      return client.requestData<ArticlesDetail>(`/api/v1/admin/articles/pending/${enc(articleId)}`, { signal })
    },

    approveArticle(articleId: string, body?: ArticlesAdminApproveRequest): Promise<ArticlesSummary> {
      return client.requestData<ArticlesSummary>(`/api/v1/admin/articles/${enc(articleId)}/approve`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    rejectArticle(articleId: string, body?: ArticlesAdminRejectRequest): Promise<ArticlesSummary> {
      return client.requestData<ArticlesSummary>(`/api/v1/admin/articles/${enc(articleId)}/reject`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    async deleteArticle(articleId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/articles/${enc(articleId)}`, {
        method: 'DELETE',
      })
    },

    // --- Visual Works (3) ---
    listAdminVisualWorks(query: VisualWorksAdminListQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<VisualWorksWork>> {
      return client.requestList<VisualWorksWork>('/api/v1/admin/visual-works', {
        query: {
          status: query.status || undefined,
          kind: query.kind || undefined,
          sensitivity: query.sensitivity || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    approveVisualWork(workId: string, body?: VisualWorksAdminApproveRequest): Promise<VisualWorksWork> {
      return client.requestData<VisualWorksWork>(`/api/v1/admin/visual-works/${enc(workId)}/approve`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    rejectVisualWork(workId: string, body: VisualWorksAdminRejectRequest): Promise<VisualWorksWork> {
      return client.requestData<VisualWorksWork>(`/api/v1/admin/visual-works/${enc(workId)}/reject`, {
        method: 'POST',
        body,
      })
    },

    // --- Q&A Answers (2 + read helpers) ---
    listQuestions(
      query: { status?: 'open' | 'resolved' | 'closed' | ''; sort?: 'latest' | 'hot' | 'bounty'; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<QAQuestionSummary>> {
      return client.requestList<QAQuestionSummary>('/api/v1/questions', {
        query: {
          status: query.status || undefined,
          sort: query.sort,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    listQuestionAnswers(
      questionId: string,
      query: { includeCollapsed?: boolean; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<QAAnswer>> {
      return client.requestList<QAAnswer>(`/api/v1/questions/${enc(questionId)}/answers`, {
        query: {
          includeCollapsed: query.includeCollapsed ? 'true' : undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    getAnswerDetail(answerId: string, signal?: AbortSignal): Promise<QAAnswer> {
      return client.requestData<QAAnswer>(`/api/v1/answers/${enc(answerId)}`, { signal })
    },

    collapseAnswer(answerId: string, body?: QAAdminCollapseAnswerRequest): Promise<QAAnswer> {
      return client.requestData<QAAnswer>(`/api/v1/admin/answers/${enc(answerId)}/collapse`, {
        method: 'PUT',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    uncollapseAnswer(answerId: string): Promise<QAAnswer> {
      return client.requestData<QAAnswer>(`/api/v1/admin/answers/${enc(answerId)}/collapse`, {
        method: 'DELETE',
      })
    },

    // --- Wiki (5 + read helpers) ---
    listWikiEntries(
      query: { q?: string; category?: string; locked?: boolean; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<WikiEntrySummary>> {
      return client.requestList<WikiEntrySummary>('/api/v1/wiki/entries', {
        query: {
          q: query.q || undefined,
          category: query.category || undefined,
          locked: query.locked === undefined ? undefined : String(query.locked),
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    listWikiProposals(
      entryRef: string,
      query: { status?: 'all' | 'pending' | 'approved' | 'rejected' | 'withdrawn'; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<WikiProposalSummary>> {
      return client.requestList<WikiProposalSummary>(`/api/v1/wiki/entries/${enc(entryRef)}/proposals`, {
        query: {
          status: query.status,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    getWikiProposalDetail(proposalId: string, signal?: AbortSignal): Promise<WikiProposalDetail> {
      return client.requestData<WikiProposalDetail>(`/api/v1/wiki/proposals/${enc(proposalId)}`, { signal })
    },

    listWikiRevisions(
      entryRef: string,
      query: CommunityPageQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<WikiRevisionSummary>> {
      return client.requestList<WikiRevisionSummary>(`/api/v1/wiki/entries/${enc(entryRef)}/revisions`, {
        query: { page: query.page, pageSize: query.pageSize },
        signal,
      })
    },

    lockWikiEntry(entryRef: string, body?: WikiLockEntryRequest): Promise<WikiEntryDetail> {
      return client.requestData<WikiEntryDetail>(`/api/v1/admin/wiki/entries/${enc(entryRef)}/lock`, {
        method: 'PUT',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    unlockWikiEntry(entryRef: string): Promise<WikiEntryDetail> {
      return client.requestData<WikiEntryDetail>(`/api/v1/admin/wiki/entries/${enc(entryRef)}/lock`, {
        method: 'DELETE',
      })
    },

    rollbackWikiEntry(entryRef: string, body: WikiRollbackEntryRequest): Promise<WikiRollbackResponse> {
      return client.requestData<WikiRollbackResponse>(`/api/v1/admin/wiki/entries/${enc(entryRef)}/rollback`, {
        method: 'POST',
        body,
      })
    },

    approveWikiProposal(proposalId: string, body?: WikiApproveProposalRequest): Promise<WikiApproveProposalResponse> {
      return client.requestData<WikiApproveProposalResponse>(
        `/api/v1/admin/wiki/proposals/${enc(proposalId)}/approve`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
        },
      )
    },

    rejectWikiProposal(proposalId: string, body?: WikiRejectProposalRequest): Promise<WikiProposalSummary> {
      return client.requestData<WikiProposalSummary>(
        `/api/v1/admin/wiki/proposals/${enc(proposalId)}/reject`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
        },
      )
    },

    // =========================================================================
    // Page 2: Discovery, Circles & Structure (15 admin endpoints + read helpers)
    // =========================================================================

    // --- Discovery Partitions, Weekly Picks & Catalog Upsert (7 + 2 read helpers) ---
    listPartitions(includeHidden = true, signal?: AbortSignal): Promise<DiscoveryPartition[]> {
      return client.requestData<DiscoveryPartition[]>('/api/v1/partitions', {
        query: { includeHidden: includeHidden ? 'true' : undefined },
        signal,
      })
    },

    createPartition(body: DiscoveryCreatePartitionRequest): Promise<DiscoveryPartition> {
      return client.requestData<DiscoveryPartition>('/api/v1/admin/partitions', {
        method: 'POST',
        body,
      })
    },

    updatePartition(slug: string, body: DiscoveryUpdatePartitionRequest): Promise<DiscoveryPartition> {
      return client.requestData<DiscoveryPartition>(`/api/v1/admin/partitions/${enc(slug)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deletePartition(slug: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/partitions/${enc(slug)}`, {
        method: 'DELETE',
      })
    },

    listWeeklyPicks(
      query: { includeDraft?: boolean; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<DiscoveryWeeklyPickIssue>> {
      return client.requestList<DiscoveryWeeklyPickIssue>('/api/v1/discovery/weekly-picks', {
        query: {
          includeDraft: query.includeDraft ? 'true' : undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    createWeeklyPickIssue(body: DiscoveryCreateWeeklyPickRequest): Promise<DiscoveryWeeklyPickIssue> {
      return client.requestData<DiscoveryWeeklyPickIssue>('/api/v1/admin/discovery/weekly-picks', {
        method: 'POST',
        body,
      })
    },

    updateWeeklyPickIssue(issueNumber: number, body: DiscoveryUpdateWeeklyPickRequest): Promise<DiscoveryWeeklyPickIssue> {
      return client.requestData<DiscoveryWeeklyPickIssue>(`/api/v1/admin/discovery/weekly-picks/${issueNumber}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteWeeklyPickIssue(issueNumber: number): Promise<void> {
      await client.request<void>(`/api/v1/admin/discovery/weekly-picks/${issueNumber}`, {
        method: 'DELETE',
      })
    },

    upsertDiscoveryItem(body: DiscoveryUpsertItemRequest): Promise<DiscoveryItem> {
      return client.requestData<DiscoveryItem>('/api/v1/admin/discovery/items/upsert', {
        method: 'POST',
        body,
      })
    },

    // --- Feed Groups (3) ---
    listPendingFeedGroups(query: CommunityPageQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<FeedGroupsGroup>> {
      return client.requestList<FeedGroupsGroup>('/api/v1/admin/feed-groups/pending', {
        query: { page: query.page, pageSize: query.pageSize },
        signal,
      })
    },

    approveFeedGroup(groupId: string): Promise<FeedGroupsApproval> {
      return client.requestData<FeedGroupsApproval>(`/api/v1/admin/feed-groups/${enc(groupId)}/approve`, {
        method: 'POST',
      })
    },

    async deleteFeedGroup(groupId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/feed-groups/${enc(groupId)}`, {
        method: 'DELETE',
      })
    },

    // --- Circles (3 + 1 public detail helper) ---
    listPendingCircles(query: CommunityPageQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<CirclesSummary>> {
      return client.requestList<CirclesSummary>('/api/v1/admin/circles/pending', {
        query: { page: query.page, pageSize: query.pageSize },
        signal,
      })
    },

    getCircleDetail(circleId: string, signal?: AbortSignal): Promise<CirclesDetail> {
      return client.requestData<CirclesDetail>(`/api/v1/circles/${enc(circleId)}`, { signal })
    },

    approveCircle(circleId: string): Promise<CirclesSummary> {
      return client.requestData<CirclesSummary>(`/api/v1/admin/circles/${enc(circleId)}/approve`, {
        method: 'POST',
      })
    },

    rejectCircle(circleId: string, body?: CirclesAdminRejectRequest): Promise<CirclesSummary> {
      return client.requestData<CirclesSummary>(`/api/v1/admin/circles/${enc(circleId)}/reject`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    // --- Topics Hosts (2 + 2 read helpers) ---
    listTopics(
      query: { q?: string; category?: string; sort?: 'hot' | 'works' | 'latest'; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<TopicsSummary>> {
      return client.requestList<TopicsSummary>('/api/v1/topics', {
        query: {
          q: query.q || undefined,
          category: query.category || undefined,
          sort: query.sort,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    getTopicDetail(topicRef: string, signal?: AbortSignal): Promise<TopicsDetail> {
      return client.requestData<TopicsDetail>(`/api/v1/topics/${enc(topicRef)}`, { signal })
    },

    assignTopicHost(topicRef: string, uid: number): Promise<TopicsDetail> {
      return client.requestData<TopicsDetail>(`/api/v1/admin/topics/${enc(topicRef)}/hosts/${uid}`, {
        method: 'PUT',
      })
    },

    revokeTopicHost(topicRef: string, uid: number): Promise<TopicsDetail> {
      return client.requestData<TopicsDetail>(`/api/v1/admin/topics/${enc(topicRef)}/hosts/${uid}`, {
        method: 'DELETE',
      })
    },

    // =========================================================================
    // Page 3: Search, Translation & Broadcasts (9 admin endpoints + 1 helper)
    // =========================================================================

    // --- Search Ops (6 + 1 hot board read helper) ---
    syncSearchSchema(): Promise<SearchSchemaSyncResponse> {
      return client.requestData<SearchSchemaSyncResponse>('/api/v1/admin/search/schema/sync', {
        method: 'POST',
      })
    },

    listSearchSynonyms(signal?: AbortSignal): Promise<SearchSynonymsResponse> {
      return client.requestData<SearchSynonymsResponse>('/api/v1/admin/search/synonyms', { signal })
    },

    updateSearchSynonyms(groups: SearchSynonymGroupInput[]): Promise<SearchSynonymsResponse> {
      return client.requestData<SearchSynonymsResponse>('/api/v1/admin/search/synonyms', {
        method: 'PUT',
        body: { groups },
      })
    },

    getHotSearchBoard(limit = 50, signal?: AbortSignal): Promise<SearchHotBoardResponse> {
      return client.requestData<SearchHotBoardResponse>('/api/v1/search/hot', {
        query: { limit },
        signal,
      })
    },

    updateSearchHotTerms(items: SearchHotTermMutationInput[]): Promise<SearchHotBoardResponse> {
      return client.requestData<SearchHotBoardResponse>('/api/v1/admin/search/hot-terms', {
        method: 'PUT',
        body: { items },
      })
    },

    upsertSearchDocument(body: SearchUpsertDocumentRequest): Promise<SearchUpsertDocumentResponse> {
      return client.requestData<SearchUpsertDocumentResponse>('/api/v1/admin/search/documents/upsert', {
        method: 'POST',
        body,
      })
    },

    async deleteSearchDocument(kind: SearchDocumentKind, id: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/search/documents/${enc(kind)}/${enc(id)}`, {
        method: 'DELETE',
      })
    },

    // --- Translation Cache (2) ---
    getTranslationCacheStats(signal?: AbortSignal): Promise<TranslationCacheStatsResponse> {
      return client.requestData<TranslationCacheStatsResponse>('/api/v1/admin/translate/cache/stats', { signal })
    },

    purgeTranslationCache(scope: TranslationPurgeScope = 'expired'): Promise<TranslationPurgeCacheResponse> {
      return client.requestData<TranslationPurgeCacheResponse>('/api/v1/admin/translate/cache', {
        method: 'DELETE',
        query: { scope },
      })
    },

    // --- System Notifications Broadcast (1) ---
    sendSystemNotification(
      body: NotificationsAdminSendSystemNoticeRequest,
    ): Promise<NotificationsAdminSendSystemNoticeData> {
      return client.requestData<NotificationsAdminSendSystemNoticeData>('/api/v1/admin/notifications/system', {
        method: 'POST',
        body,
      })
    },

    // =========================================================================
    // Page 4: Culture, Growth, Vanity & Playgrounds (29 admin endpoints + 1 helper)
    // =========================================================================

    // --- Growth Quizzes (4) ---
    listQuizQuestions(
      query: { category?: string; active?: boolean; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<GrowthAdminQuizQuestionData>> {
      return client.requestList<GrowthAdminQuizQuestionData>('/api/v1/admin/quizzes/questions', {
        query: {
          category: query.category || undefined,
          active: query.active === undefined ? undefined : String(query.active),
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    createQuizQuestion(body: GrowthCreateQuizQuestionRequest): Promise<GrowthAdminQuizQuestionData> {
      return client.requestData<GrowthAdminQuizQuestionData>('/api/v1/admin/quizzes/questions', {
        method: 'POST',
        body,
      })
    },

    updateQuizQuestion(
      questionId: string,
      body: GrowthUpdateQuizQuestionRequest,
    ): Promise<GrowthAdminQuizQuestionData> {
      return client.requestData<GrowthAdminQuizQuestionData>(`/api/v1/admin/quizzes/questions/${enc(questionId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteQuizQuestion(questionId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/quizzes/questions/${enc(questionId)}`, {
        method: 'DELETE',
      })
    },

    // --- Growth Tasks (4) ---
    listTasks(kind?: GrowthTaskKind | '', signal?: AbortSignal): Promise<GrowthTaskDefData[]> {
      return client.requestData<GrowthTaskDefData[]>('/api/v1/admin/tasks', {
        query: { kind: kind || undefined },
        signal,
      })
    },

    createTask(body: GrowthCreateTaskDefRequest): Promise<GrowthTaskDefData> {
      return client.requestData<GrowthTaskDefData>('/api/v1/admin/tasks', {
        method: 'POST',
        body,
      })
    },

    updateTask(taskId: string, body: GrowthUpdateTaskDefRequest): Promise<GrowthTaskDefData> {
      return client.requestData<GrowthTaskDefData>(`/api/v1/admin/tasks/${enc(taskId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteTask(taskId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/tasks/${enc(taskId)}`, {
        method: 'DELETE',
      })
    },

    // --- Growth EXP Adjust & Annual Report (2) + Reactions Coins Grant (1) ---
    adjustUserExp(uid: number, body: GrowthAdminAdjustExpRequest): Promise<GrowthAdminAdjustExpData> {
      return client.requestData<GrowthAdminAdjustExpData>(`/api/v1/admin/users/${uid}/exp/adjust`, {
        method: 'POST',
        body,
      })
    },

    generateAnnualReports(
      year: number,
      body?: GrowthGenerateAnnualReportRequest,
    ): Promise<GrowthEnqueueAnnualReportData> {
      return client.requestData<GrowthEnqueueAnnualReportData>(`/api/v1/admin/annual-reports/${year}/generate`, {
        method: 'POST',
        body: body && Object.keys(body).length > 0 ? body : undefined,
      })
    },

    grantUserCoins(uid: number, body: ReactionsAdminGrantCoinsRequest): Promise<ReactionsAdminGrantCoinsData> {
      return client.requestData<ReactionsAdminGrantCoinsData>(`/api/v1/admin/users/${uid}/coins/grant`, {
        method: 'POST',
        body,
      })
    },

    // --- Vanity IDs (6) ---
    listVanitySkipRules(kind?: VanityKind | '', signal?: AbortSignal): Promise<VanitySkipRule[]> {
      return client.requestData<VanitySkipRule[]>('/api/v1/admin/vanity/skip-rules', {
        query: { kind: kind || undefined },
        signal,
      })
    },

    replaceVanitySkipRules(body: VanityPutSkipRulesRequest): Promise<VanitySkipRule[]> {
      return client.requestData<VanitySkipRule[]>('/api/v1/admin/vanity/skip-rules', {
        method: 'PUT',
        body,
      })
    },

    listVanityVault(
      query: { kind?: VanityKind | ''; status?: VanityVaultStatus | ''; tier?: VanityTier | ''; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VanityVaultEntry>> {
      return client.requestList<VanityVaultEntry>('/api/v1/admin/vanity/vault', {
        query: {
          kind: query.kind || undefined,
          status: query.status || undefined,
          tier: query.tier || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    createVanityVaultEntry(body: VanityCreateVaultEntryRequest): Promise<VanityVaultEntry> {
      return client.requestData<VanityVaultEntry>('/api/v1/admin/vanity/vault', {
        method: 'POST',
        body,
      })
    },

    async deleteVanityVaultEntry(entryId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/vanity/vault/${enc(entryId)}`, {
        method: 'DELETE',
      })
    },

    issueVanityVoucher(body: VanityIssueVoucherRequest): Promise<VanityVoucher> {
      return client.requestData<VanityVoucher>('/api/v1/admin/vanity/vouchers', {
        method: 'POST',
        body,
      })
    },

    // --- Playgrounds: Achievements (4 + 1 public catalog read), Airdrops (4), Festival Themes (4) ---
    listPublicAchievements(signal?: AbortSignal): Promise<PlaygroundsAchievementCatalog[]> {
      return client.requestData<PlaygroundsAchievementCatalog[]>('/api/v1/achievements', { signal })
    },

    createAchievement(body: PlaygroundsCreateAchievementRequest): Promise<PlaygroundsAchievementCatalog> {
      return client.requestData<PlaygroundsAchievementCatalog>('/api/v1/admin/achievements', {
        method: 'POST',
        body,
      })
    },

    updateAchievement(
      achievementId: string,
      body: PlaygroundsPatchAchievementRequest,
    ): Promise<PlaygroundsAchievementCatalog> {
      return client.requestData<PlaygroundsAchievementCatalog>(`/api/v1/admin/achievements/${enc(achievementId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteAchievement(achievementId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/achievements/${enc(achievementId)}`, {
        method: 'DELETE',
      })
    },

    grantUserAchievement(
      uid: number,
      achievementId: string,
      body?: PlaygroundsGrantAchievementRequest,
    ): Promise<PlaygroundsAchievementUnlock> {
      return client.requestData<PlaygroundsAchievementUnlock>(
        `/api/v1/admin/users/${uid}/achievements/${enc(achievementId)}/grant`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
        },
      )
    },

    listAirdrops(signal?: AbortSignal): Promise<PlaygroundsAirdropAdmin[]> {
      return client.requestData<PlaygroundsAirdropAdmin[]>('/api/v1/admin/airdrops', { signal })
    },

    createAirdrop(body: PlaygroundsCreateAirdropRequest): Promise<PlaygroundsAirdropAdmin> {
      return client.requestData<PlaygroundsAirdropAdmin>('/api/v1/admin/airdrops', {
        method: 'POST',
        body,
      })
    },

    updateAirdrop(airdropId: string, body: PlaygroundsPatchAirdropRequest): Promise<PlaygroundsAirdropAdmin> {
      return client.requestData<PlaygroundsAirdropAdmin>(`/api/v1/admin/airdrops/${enc(airdropId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteAirdrop(airdropId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/airdrops/${enc(airdropId)}`, {
        method: 'DELETE',
      })
    },

    listFestivalThemes(signal?: AbortSignal): Promise<PlaygroundsFestivalTheme[]> {
      return client.requestData<PlaygroundsFestivalTheme[]>('/api/v1/admin/site/festival-themes', { signal })
    },

    createFestivalTheme(body: PlaygroundsCreateFestivalThemeRequest): Promise<PlaygroundsFestivalTheme> {
      return client.requestData<PlaygroundsFestivalTheme>('/api/v1/admin/site/festival-themes', {
        method: 'POST',
        body,
      })
    },

    updateFestivalTheme(
      themeId: string,
      body: PlaygroundsPatchFestivalThemeRequest,
    ): Promise<PlaygroundsFestivalTheme> {
      return client.requestData<PlaygroundsFestivalTheme>(`/api/v1/admin/site/festival-themes/${enc(themeId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteFestivalTheme(themeId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/site/festival-themes/${enc(themeId)}`, {
        method: 'DELETE',
      })
    },

    // =========================================================================
    // Page 5: Open Platform & Federation (8 admin endpoints)
    // =========================================================================

    // --- Open Platform Bots & Feeds (5) ---
    listAdminBots(signal?: AbortSignal): Promise<OpenPlatformBotListResponse> {
      return client.requestData<OpenPlatformBotListResponse>('/api/v1/admin/bots', { signal })
    },

    createAdminBot(body: OpenPlatformCreateBotRequest): Promise<OpenPlatformCreateBotResponse> {
      return client.requestData<OpenPlatformCreateBotResponse>('/api/v1/admin/bots', {
        method: 'POST',
        body,
      })
    },

    updateAdminBot(botId: string, body: OpenPlatformPatchBotRequest): Promise<OpenPlatformBot> {
      return client.requestData<OpenPlatformBot>(`/api/v1/admin/bots/${enc(botId)}`, {
        method: 'PATCH',
        body,
      })
    },

    async deleteAdminBot(botId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/bots/${enc(botId)}`, {
        method: 'DELETE',
      })
    },

    seedFeedItem(body: OpenPlatformSeedFeedItemRequest): Promise<OpenPlatformSeedFeedItemResponse> {
      return client.requestData<OpenPlatformSeedFeedItemResponse>('/api/v1/admin/feeds/items', {
        method: 'POST',
        body,
      })
    },

    // --- ActivityPub Federation Domains (3) ---
    listFederationDomains(signal?: AbortSignal): Promise<FederationDomainPolicyListResponse> {
      return client.requestData<FederationDomainPolicyListResponse>('/api/v1/admin/federation/domains', { signal })
    },

    upsertFederationDomain(
      domain: string,
      body: FederationUpsertDomainPolicyRequest,
    ): Promise<FederationDomainPolicy> {
      return client.requestData<FederationDomainPolicy>(`/api/v1/admin/federation/domains/${enc(domain)}`, {
        method: 'PUT',
        body,
      })
    },

    async deleteFederationDomain(domain: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/federation/domains/${enc(domain)}`, {
        method: 'DELETE',
      })
    },
  }
}

export type CommunityApi = ReturnType<typeof createCommunityApi>

export function msToLocalDateTimeInput(ms?: number): string {
  if (!ms) return ''
  const d = new Date(ms)
  if (Number.isNaN(d.getTime())) return ''
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

export function localDateTimeInputToMs(val: string): number | undefined {
  const trimmed = val.trim()
  if (!trimmed) return undefined
  const parsed = Date.parse(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

export function parseCsvStrings(raw: string): string[] {
  return Array.from(
    new Set(
      raw
        .split(/[,\n]/)
        .map(s => s.trim())
        .filter(Boolean),
    ),
  )
}

export function parseCsvPositiveInts(raw: string): number[] {
  return Array.from(
    new Set(
      raw
        .split(/[,\s]+/)
        .map(s => Number.parseInt(s.trim(), 10))
        .filter(n => Number.isSafeInteger(n) && n > 0),
    ),
  )
}
