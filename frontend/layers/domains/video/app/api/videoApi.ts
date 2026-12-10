import type { DokiDokiClient } from '@dokidoki/api-sdk'
import type { NormalizedPage } from '@dokidoki/contracts'

// ---------------------------------------------------------------------------
// 1. Videos (4 admin endpoints + 2 public read helpers)
// ---------------------------------------------------------------------------

export type VideoStatus = 'draft' | 'pending' | 'rejected' | 'scheduled' | 'published'

export type VideoVisibility =
  | 'public'
  | 'followers_only'
  | 'unlisted'
  | 'password'
  | 'private'
  | 'sponsors_only'
  | 'vip_only'
  | 'paid'

export type VideoAgeRating = 'all' | 'teen' | 'mature' | 'adult'

export type VideoFormat = 'standard' | 'short_vertical' | 'story'

export type VideoCommentPolicyMode =
  | 'open'
  | 'followers_only'
  | 'followers_min_days'
  | 'pre_moderation'
  | 'closed'

export type VideoChapter = {
  title: string
  startSeconds: number
  endSeconds: number
}

export type VideoPartSegments = {
  introStartSeconds?: number
  introEndSeconds?: number
  outroStartSeconds?: number
  outroEndSeconds?: number
}

export type VideoPart = {
  partId?: number
  title: string
  link: string
  duration?: number
  chapters?: VideoChapter[]
  segments?: VideoPartSegments
}

export type VideoCommentPolicy = {
  mode: VideoCommentPolicyMode
  minFollowDays?: number
}

export type VideoIpRegion = {
  countryCode?: string
  regionName?: string
}

export type VideoCollaborator = {
  uid: number
  role: string
  status: 'pending' | 'accepted' | 'declined' | 'revoked'
  username?: string
  nickname?: string
  avatar?: string
  invitedAt?: string
  respondedAt?: string
}

export type VideoAuthor = {
  uid: number
  username?: string
  nickname?: string
  avatar?: string
}

export type VideoVoteSummary = {
  upvotes: number
  downvotes: number
  viewerVote?: string
}

export type VideoCommercialDisclosure = {
  containsCommercialPromotion: boolean
  disclosureLabel?: string
  brandDealId?: string
  brandName?: string
  locked: boolean
}

export type VideoItem = {
  videoUuid: string
  videoId?: number
  shortCode?: string
  status: VideoStatus
  rejectReason?: string
  scheduledPublishAt?: string
  visibility?: VideoVisibility
  requiredTierId?: string
  isTrialPreview?: boolean
  commercialDisclosure?: VideoCommercialDisclosure
  hasPassword?: boolean
  ageRating?: VideoAgeRating
  youthPoolApproved?: boolean
  commentPolicy?: VideoCommentPolicy
  ipRegion?: VideoIpRegion
  format?: VideoFormat
  aspectWidth?: number
  aspectHeight?: number
  expiresAt?: string
  storyArchivedAt?: string
  collaborators?: VideoCollaborator[]
  title: string
  description?: string
  cover?: string
  category?: string
  partition?: string
  subPartition?: string
  copyright?: string
  originalAuthor?: string
  originalLink?: string
  duration: number
  tagIds: number[]
  parts?: VideoPart[]
  author: VideoAuthor
  watchedCount: number
  votes?: VideoVoteSummary
  isFollowing?: boolean
  isBlocked?: boolean
  uploadedAt?: string
  updatedAt?: string
}

export type PendingVideosQuery = {
  page?: number
  pageSize?: number
}

export type PublishedVideosQuery = {
  partition?: string
  subPartition?: string
  category?: string
  authorUid?: number
  tagIds?: string
  query?: string
  page?: number
  pageSize?: number
  sortBy?: 'uploadedAt' | 'watchedCount' | 'relevance'
  sortOrder?: 'asc' | 'desc'
}

export type ApproveVideoRequest = {
  assignVideoId?: number
}

export type RejectVideoRequest = {
  reason?: string
}

// ---------------------------------------------------------------------------
// 2. Comments (1 admin endpoint + 3 public read helpers)
// ---------------------------------------------------------------------------

export type CommentAuthor = {
  uid: number
  username?: string
  nickname?: string
  avatar?: string
  officialBadge?: {
    tier?: string
    title?: string
    category?: string
  }
}

export type CommentReplyTo = {
  uid: number
  username?: string
  nickname?: string
}

export type CommentItem = {
  commentId: string
  targetType?: string
  targetId?: string
  videoUuid?: string
  videoId?: number
  floor?: number
  rootCommentId?: string
  parentCommentId?: string
  replyTo?: CommentReplyTo
  replyCount?: number
  tombstoned?: boolean
  hotScore?: number
  isTargetAuthor?: boolean
  pinned?: boolean
  featured?: boolean
  authorLiked?: boolean
  authorReplied?: boolean
  author: CommentAuthor
  text: string
  images?: string[]
  stickerId?: string
  mentionUids?: number[]
  moderationStatus?: 'approved' | 'pending' | 'rejected'
  paragraphHash?: string
  ipRegion?: VideoIpRegion
  upvotes: number
  downvotes: number
  viewerVote?: 'up' | 'down'
  previewReplies?: CommentItem[]
  createdAt?: string
  updatedAt?: string
}

export type CommentThread = {
  focusCommentId: string
  rootCommentId: string
  comments: CommentItem[]
}

export type ListVideoCommentsQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'hot' | 'floor' | 'createdAt'
  sortOrder?: 'asc' | 'desc'
  authorOnly?: boolean
  previewReplies?: number
}

// ---------------------------------------------------------------------------
// 3. Danmaku (2 admin endpoints + 2 public read helpers)
// ---------------------------------------------------------------------------

export type DanmakuMode = 'scroll' | 'top' | 'bottom'
export type DanmakuFontSize = 'small' | 'medium' | 'large'
export type DanmakuPool = 'standard' | 'advanced_script' | 'subtitle_protected'

export type DanmakuItem = {
  danmakuId: string
  videoUuid?: string
  partId: number
  timeSeconds: number
  text: string
  color: string
  mode: DanmakuMode
  fontSize: DanmakuFontSize
  enableRainbow?: boolean
  pool: DanmakuPool
  upvoteCount: number
  viewerUpvoted?: boolean
  highWeight?: boolean
  dayKey?: string
  createdAt?: string
}

export type ListVideoDanmakuQuery = {
  partId?: number
  pool?: DanmakuPool | ''
  fromSeconds?: number
  toSeconds?: number
  limit?: number
}

export type DanmakuMigratePartsRequest = {
  limit?: number
}

export type DanmakuMigratePartsResult = {
  matchedCount: number
  modifiedCount: number
  remainingCount: number
}

// ---------------------------------------------------------------------------
// 4. Tags (9 admin endpoints + 4 public read helpers)
// ---------------------------------------------------------------------------

export type TagLocalizedName = {
  locale: string
  primaryName: string
  aliases?: string[]
}

export type TagItem = {
  tagId: number
  defaultLocale: string
  displayName: string
  displayLocale: string
  names: TagLocalizedName[]
  coverKey?: string
  parentTagIds?: number[]
  mergedIntoTagId?: number
  locked?: boolean
  usageCount?: number
  subscriberCount?: number
  createdAt?: string
  updatedAt?: string
}

export type TagRelationSummary = {
  tagId: number
  defaultLocale: string
  displayName: string
  displayLocale: string
  mergedIntoTagId?: number
  locked?: boolean
}

export type TagWikiDetail = {
  tagId: number
  canonicalTagId: number
  mergedIntoTagId?: number
  defaultLocale: string
  displayName: string
  displayLocale: string
  names: TagLocalizedName[]
  wikiSummary?: string
  wikiSummaryLocale?: string
  wikiDescription?: string
  wikiDescriptionLocale?: string
  wikiSummaries?: Record<string, string>
  wikiDescriptions?: Record<string, string>
  coverKey?: string
  locked: boolean
  manualLocked: boolean
  heatLocked: boolean
  lockReason?: string
  lockedAt?: string
  usageCount: number
  subscriberCount: number
  subscribed: boolean
  featuredCount: number
  parents: TagRelationSummary[]
  children: TagRelationSummary[]
  synonyms: TagRelationSummary[]
  revisionNumber?: number
  createdAt?: string
  updatedAt?: string
}

export type TagMergeRequest = {
  targetTagId: number
}

export type TagMergeResult = {
  sourceTagId: number
  canonicalTagId: number
  repointedAliasCount: number
  movedSubscribers: number
}

export type TagLockRequest = {
  reason?: string
}

export type TagFeaturedWorkInput = {
  kind: string
  id: string
  order?: number
}

export type TagSetFeaturedRequest = {
  works: TagFeaturedWorkInput[]
}

export type TagFeaturedWorkItem = {
  kind: string
  id: string
  order: number
  addedBy?: string
  addedAt?: string
}

export type TagFeaturedList = {
  tagId: number
  featuredWorks: TagFeaturedWorkItem[]
}

export type TagWorkItem = {
  kind: string
  id: string
  shortCode?: string
  title: string
  summary?: string
  coverUrl?: string
  authorUid?: number
  tagIds?: number[]
  popularity: number
  publishedAt?: string
  featured?: boolean
  order?: number
}

export type SearchTagsQuery = {
  query?: string
  ids?: string
  page?: number
  pageSize?: number
}

export type ListTagWorksQuery = {
  tab?: 'featured' | 'latest' | 'hot'
  kind?: string
  includeChildren?: boolean
  cursor?: string
  limit?: number
}

export const TAG_WORK_KINDS = [
  'video',
  'article',
  'moment',
  'visualwork',
  'circle_post',
  'qa',
  'wiki',
] as const

// ---------------------------------------------------------------------------
// Canonical 16 Backend Admin Endpoints (contract-verified against OpenAPI)
// ---------------------------------------------------------------------------

export const VIDEO_ADMIN_ENDPOINTS = [
  // Videos (4)
  'GET /api/v1/admin/videos/pending',
  'POST /api/v1/admin/videos/{videoUuid}/approve',
  'POST /api/v1/admin/videos/{videoUuid}/reject',
  'DELETE /api/v1/admin/videos/{videoUuid}',
  // Comments (1)
  'DELETE /api/v1/admin/comments/{commentId}',
  // Danmaku (2)
  'DELETE /api/v1/admin/danmaku/{danmakuId}',
  'POST /api/v1/admin/danmaku/migrate-parts',
  // Tags (9)
  'POST /api/v1/admin/tags/{tagId}/merge',
  'DELETE /api/v1/admin/tags/{tagId}/merge',
  'PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}',
  'DELETE /api/v1/admin/tags/{tagId}/parents/{parentTagId}',
  'PUT /api/v1/admin/tags/{tagId}/lock',
  'DELETE /api/v1/admin/tags/{tagId}/lock',
  'PUT /api/v1/admin/tags/{tagId}/featured',
  'DELETE /api/v1/admin/tags/{tagId}/featured/{kind}/{workId}',
  'DELETE /api/v1/admin/tags/{tagId}',
] as const

// ---------------------------------------------------------------------------
// Pure Utility Formatters & Validators
// ---------------------------------------------------------------------------

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const WORK_KIND_RE = /^[a-z][a-z0-9_-]{0,31}$/

export function isValidUuid(raw: string): boolean {
  return UUID_RE.test(raw.trim())
}

export function isValidWorkKind(raw: string): boolean {
  return WORK_KIND_RE.test(raw.trim().toLowerCase())
}

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

export function formatVideoDuration(seconds?: number | null): string {
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds) || seconds < 0) {
    return '00:00'
  }
  const total = Math.floor(seconds)
  const hrs = Math.floor(total / 3600)
  const mins = Math.floor((total % 3600) / 60)
  const secs = total % 60
  return hrs > 0 ? `${hrs}:${pad2(mins)}:${pad2(secs)}` : `${pad2(mins)}:${pad2(secs)}`
}

export function formatDanmakuTime(seconds?: number | null): string {
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds) || seconds < 0) {
    return '00:00.0'
  }
  const mins = Math.floor(seconds / 60)
  const rem = seconds % 60
  const whole = Math.floor(rem)
  const tenths = Math.floor((rem - whole) * 10)
  return `${String(mins).padStart(2, '0')}:${String(whole).padStart(2, '0')}.${tenths}`
}

export function isPlayableMediaUrl(raw?: string | null): boolean {
  if (!raw) return false
  const trimmed = raw.trim()
  if (!trimmed) return false
  return /^https?:\/\//i.test(trimmed) || trimmed.startsWith('/')
}

// ---------------------------------------------------------------------------
// Video Domain API Client Factory
// ---------------------------------------------------------------------------

export function createVideoApi(client: DokiDokiClient) {
  return {
    // --- Videos Admin (4) ---
    listPendingVideos(
      query: PendingVideosQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VideoItem>> {
      return client.requestList<VideoItem>('/api/v1/admin/videos/pending', {
        query: {
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    async pendingVideoCount(signal?: AbortSignal): Promise<number | null> {
      const response = await client.request<VideoItem[]>('/api/v1/admin/videos/pending', {
        query: { page: 1, pageSize: 1 }, signal,
      })
      const meta = response.meta?.page
      if (typeof meta?.total === 'number' && Number.isSafeInteger(meta.total) && meta.total >= 0) return meta.total
      // The backend omits zero totals. A complete first page still has an exact count.
      if (meta?.page === 1 && meta.hasMore === false && Array.isArray(response.data)) return response.data.length
      return null
    },

    approveVideo(videoUuid: string, body?: ApproveVideoRequest): Promise<VideoItem> {
      const payload: ApproveVideoRequest = {}
      if (body?.assignVideoId !== undefined && Number.isSafeInteger(body.assignVideoId) && body.assignVideoId >= 1) {
        payload.assignVideoId = body.assignVideoId
      }
      return client.requestData<VideoItem>(
        `/api/v1/admin/videos/${encodeURIComponent(videoUuid.trim())}/approve`,
        {
          method: 'POST',
          body: Object.keys(payload).length > 0 ? payload : undefined,
        },
      )
    },

    rejectVideo(videoUuid: string, body?: RejectVideoRequest): Promise<VideoItem> {
      const reason = body?.reason?.trim()
      return client.requestData<VideoItem>(
        `/api/v1/admin/videos/${encodeURIComponent(videoUuid.trim())}/reject`,
        {
          method: 'POST',
          body: reason ? { reason } : undefined,
        },
      )
    },

    async deleteVideo(videoUuid: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/videos/${encodeURIComponent(videoUuid.trim())}`,
        {
          method: 'DELETE',
        },
      )
    },

    // --- Videos Public Read Helpers (2) ---
    listPublishedVideos(
      query: PublishedVideosQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VideoItem>> {
      return client.requestList<VideoItem>('/api/v1/videos', {
        query: {
          partition: query.partition || undefined,
          subPartition: query.subPartition || undefined,
          category: query.category || undefined,
          authorUid: query.authorUid,
          tagIds: query.tagIds || undefined,
          query: query.query || undefined,
          page: query.page,
          pageSize: query.pageSize,
          sortBy: query.sortBy,
          sortOrder: query.sortOrder,
        },
        signal,
      })
    },

    getVideoDetail(videoRef: string, signal?: AbortSignal): Promise<VideoItem> {
      return client.requestData<VideoItem>(
        `/api/v1/videos/${encodeURIComponent(videoRef.trim())}`,
        { signal },
      )
    },

    // --- Comments Admin (1) + Public Helpers (3) ---
    async deleteComment(commentId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/comments/${encodeURIComponent(commentId.trim())}`,
        {
          method: 'DELETE',
        },
      )
    },

    listVideoComments(
      videoRef: string,
      query: ListVideoCommentsQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<CommentItem>> {
      return client.requestList<CommentItem>(
        `/api/v1/videos/${encodeURIComponent(videoRef.trim())}/comments`,
        {
          query: {
            page: query.page,
            pageSize: query.pageSize,
            sortBy: query.sortBy,
            sortOrder: query.sortOrder,
            authorOnly: query.authorOnly ? 'true' : undefined,
            previewReplies: query.previewReplies,
          },
          signal,
        },
      )
    },

    getCommentThread(commentId: string, signal?: AbortSignal): Promise<CommentThread> {
      return client.requestData<CommentThread>(
        `/api/v1/comments/${encodeURIComponent(commentId.trim())}/thread`,
        { signal },
      )
    },

    listCommentReplies(
      commentId: string,
      query: { cursor?: string; limit?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<CommentItem>> {
      return client.requestList<CommentItem>(
        `/api/v1/comments/${encodeURIComponent(commentId.trim())}/replies`,
        {
          query: {
            cursor: query.cursor || undefined,
            limit: query.limit,
          },
          signal,
        },
      )
    },

    // --- Danmaku Admin (2) + Public Helpers (2) ---
    async deleteDanmaku(danmakuId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/danmaku/${encodeURIComponent(danmakuId.trim())}`,
        {
          method: 'DELETE',
        },
      )
    },

    migrateDanmakuParts(body?: DanmakuMigratePartsRequest): Promise<DanmakuMigratePartsResult> {
      const payload: DanmakuMigratePartsRequest = {}
      if (body?.limit !== undefined && Number.isInteger(body.limit) && body.limit >= 1 && body.limit <= 50000) {
        payload.limit = body.limit
      }
      return client.requestData<DanmakuMigratePartsResult>('/api/v1/admin/danmaku/migrate-parts', {
        method: 'POST',
        body: Object.keys(payload).length > 0 ? payload : undefined,
      })
    },

    listVideoDanmaku(
      videoRef: string,
      query: ListVideoDanmakuQuery = {},
      signal?: AbortSignal,
    ): Promise<DanmakuItem[]> {
      return client.requestData<DanmakuItem[]>(
        `/api/v1/videos/${encodeURIComponent(videoRef.trim())}/danmaku`,
        {
          query: {
            partId: query.partId,
            pool: query.pool || undefined,
            fromSeconds: query.fromSeconds,
            toSeconds: query.toSeconds,
            limit: query.limit,
          },
          signal,
        },
      )
    },

    listVideoPartDanmaku(
      videoRef: string,
      partId: number,
      query: Omit<ListVideoDanmakuQuery, 'partId'> = {},
      signal?: AbortSignal,
    ): Promise<DanmakuItem[]> {
      return client.requestData<DanmakuItem[]>(
        `/api/v1/videos/${encodeURIComponent(videoRef.trim())}/parts/${partId}/danmaku`,
        {
          query: {
            pool: query.pool || undefined,
            fromSeconds: query.fromSeconds,
            toSeconds: query.toSeconds,
            limit: query.limit,
          },
          signal,
        },
      )
    },

    // --- Tags Admin (9) + Public Helpers (4) ---
    searchTags(
      query: SearchTagsQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<TagItem>> {
      return client.requestList<TagItem>('/api/v1/tags', {
        query: {
          query: query.query || undefined,
          ids: query.ids || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    getTagById(tagId: number, signal?: AbortSignal): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/tags/${tagId}`, { signal })
    },

    getTagWiki(tagId: number, signal?: AbortSignal): Promise<TagWikiDetail> {
      return client.requestData<TagWikiDetail>(`/api/v1/tags/${tagId}/wiki`, { signal })
    },

    listTagWorks(
      tagId: number,
      query: ListTagWorksQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<TagWorkItem>> {
      return client.requestList<TagWorkItem>(`/api/v1/tags/${tagId}/works`, {
        query: {
          tab: query.tab,
          kind: query.kind || undefined,
          includeChildren: query.includeChildren ? 'true' : undefined,
          cursor: query.cursor || undefined,
          limit: query.limit,
        },
        signal,
      })
    },

    mergeTag(tagId: number, body: TagMergeRequest): Promise<TagMergeResult> {
      return client.requestData<TagMergeResult>(`/api/v1/admin/tags/${tagId}/merge`, {
        method: 'POST',
        body: { targetTagId: body.targetTagId },
      })
    },

    unmergeTag(tagId: number): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/admin/tags/${tagId}/merge`, {
        method: 'DELETE',
      })
    },

    addTagParent(tagId: number, parentTagId: number): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/admin/tags/${tagId}/parents/${parentTagId}`, {
        method: 'PUT',
      })
    },

    removeTagParent(tagId: number, parentTagId: number): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/admin/tags/${tagId}/parents/${parentTagId}`, {
        method: 'DELETE',
      })
    },

    lockTag(tagId: number, body?: TagLockRequest): Promise<TagItem> {
      const reason = body?.reason?.trim()
      return client.requestData<TagItem>(`/api/v1/admin/tags/${tagId}/lock`, {
        method: 'PUT',
        body: reason ? { reason } : undefined,
      })
    },

    unlockTag(tagId: number): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/admin/tags/${tagId}/lock`, {
        method: 'DELETE',
      })
    },

    setTagFeaturedWorks(tagId: number, body: TagSetFeaturedRequest): Promise<TagFeaturedList> {
      return client.requestData<TagFeaturedList>(`/api/v1/admin/tags/${tagId}/featured`, {
        method: 'PUT',
        body: {
          works: body.works.map(item => ({
            kind: item.kind.trim().toLowerCase(),
            id: item.id.trim(),
            ...(item.order !== undefined ? { order: item.order } : {}),
          })),
        },
      })
    },

    async removeTagFeaturedWork(tagId: number, kind: string, workId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/tags/${tagId}/featured/${encodeURIComponent(kind.trim().toLowerCase())}/${encodeURIComponent(workId.trim())}`,
        {
          method: 'DELETE',
        },
      )
    },

    async deleteTag(tagId: number): Promise<void> {
      await client.request<void>(`/api/v1/admin/tags/${tagId}`, {
        method: 'DELETE',
      })
    },
  }
}

export type VideoApi = ReturnType<typeof createVideoApi>
