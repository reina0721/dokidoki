import type { DokiDokiClient, NormalizedPage, components } from '~/sdk'

type ApiSchemas = components['schemas']

// ---------------------------------------------------------------------------
// 1. Videos (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type VideoItem = ApiSchemas['VideosVideoData']
export type VideoStatus = VideoItem['status']
export type VideoVisibility = NonNullable<VideoItem['visibility']>
export type VideoAgeRating = NonNullable<VideoItem['ageRating']>
export type VideoFormat = NonNullable<VideoItem['format']>
export type VideoChapter = ApiSchemas['VideosChapter']
export type VideoPartSegments = ApiSchemas['VideosPartSegments']
export type VideoPart = ApiSchemas['VideosPart']
export type VideoCommentPolicy = ApiSchemas['VideosCommentPolicy']
export type VideoCommentPolicyMode = VideoCommentPolicy['mode']
export type VideoIpRegion = ApiSchemas['VideosIPRegion']
export type VideoCollaborator = ApiSchemas['VideosCollaboratorData']
export type VideoAuthor = ApiSchemas['VideosAuthorData']
export type VideoVoteSummary = ApiSchemas['VideosVoteSummaryData']
export type VideoCommercialDisclosure = ApiSchemas['VideosCommercialDisclosureData']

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

export type ApproveVideoRequest = ApiSchemas['VideosApproveRequest']
export type RejectVideoRequest = ApiSchemas['VideosRejectRequest']

// ---------------------------------------------------------------------------
// 2. Comments (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type CommentAuthor = ApiSchemas['CommentsAuthor']
export type CommentReplyTo = ApiSchemas['CommentsReplyTo']
export type CommentItem = ApiSchemas['CommentsItem']
export type CommentThread = ApiSchemas['CommentsThread']

export type ListVideoCommentsQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'hot' | 'floor' | 'createdAt'
  sortOrder?: 'asc' | 'desc'
  authorOnly?: boolean
  previewReplies?: number
}

// ---------------------------------------------------------------------------
// 3. Danmaku (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type DanmakuItem = ApiSchemas['DanmakuItem']
export type DanmakuMode = DanmakuItem['mode']
export type DanmakuFontSize = DanmakuItem['fontSize']
export type DanmakuPool = DanmakuItem['pool']

export type ListVideoDanmakuQuery = {
  partId?: number
  pool?: DanmakuPool | ''
  fromSeconds?: number
  toSeconds?: number
  limit?: number
}

export type DanmakuMigratePartsRequest = ApiSchemas['DanmakuMigratePartsRequest']
export type DanmakuMigratePartsResult = ApiSchemas['DanmakuMigratePartsResult']

// ---------------------------------------------------------------------------
// 4. Tags (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type TagLocalizedName = ApiSchemas['TagsLocalizedName']
export type TagItem = ApiSchemas['TagsItem']
export type TagRelationSummary = ApiSchemas['TagsRelationSummary']
export type TagWikiDetail = ApiSchemas['TagsWikiDetail']
export type TagMergeRequest = ApiSchemas['TagsMergeRequest']
export type TagMergeResult = ApiSchemas['TagsMergeResult']
export type TagLockRequest = ApiSchemas['TagsLockRequest']
export type TagFeaturedWorkInput = ApiSchemas['TagsFeaturedWorkInput']
export type TagSetFeaturedRequest = ApiSchemas['TagsSetFeaturedRequest']
export type TagFeaturedWorkItem = ApiSchemas['TagsFeaturedWorkItem']
export type TagFeaturedList = ApiSchemas['TagsFeaturedList']
export type TagWorkItem = ApiSchemas['TagsWorkItem']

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

export function createVideoApi(client: DokiDokiClient) {
  return {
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
        query: { page: 1, pageSize: 1 },
        signal,
      })
      const meta = response.meta?.page
      if (typeof meta?.total === 'number' && Number.isSafeInteger(meta.total) && meta.total >= 0) return meta.total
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

    async deleteDanmaku(danmakuId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/danmaku/${encodeURIComponent(danmakuId.trim())}`,
        {
          method: 'DELETE',
        },
      )
    },

    migrateDanmakuParts(body?: Partial<DanmakuMigratePartsRequest>): Promise<DanmakuMigratePartsResult> {
      const payload: Partial<DanmakuMigratePartsRequest> = {}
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
