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

export type AdminVideosQuery = {
  status?: 'all' | VideoStatus | ''
  visibility?: 'all' | VideoVisibility | ''
  format?: VideoFormat | ''
  ageRating?: VideoAgeRating | ''
  partition?: string
  authorUid?: number
  q?: string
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
export type AdminUpdateVideoRequest = ApiSchemas['VideosAdminUpdateRequest']
export type AdminBatchModerateVideosRequest = ApiSchemas['VideosAdminBatchModerateRequest']
export type AdminBatchModerateVideosResult = ApiSchemas['VideosAdminBatchModerateResult']

// ---------------------------------------------------------------------------
// 1b. Transcode & Admin Playback (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AdminPlaybackData = ApiSchemas['TranscodeAdminPlaybackData']
export type TranscodeJobItem = ApiSchemas['TranscodeJobData']
export type TranscodeJobStatus = TranscodeJobItem['status']
export type AdminTriggerTranscodeRequest = ApiSchemas['TranscodeAdminTriggerRequest']

export type AdminTranscodeJobsQuery = {
  status?: 'all' | TranscodeJobStatus | ''
  videoUuid?: string
  page?: number
  pageSize?: number
}

// ---------------------------------------------------------------------------
// 2. Comments (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type CommentAuthor = ApiSchemas['CommentsAuthor']
export type CommentReplyTo = ApiSchemas['CommentsReplyTo']
export type CommentItem = ApiSchemas['CommentsItem']
export type CommentThread = ApiSchemas['CommentsThread']
export type AdminBatchDeleteCommentsRequest = ApiSchemas['CommentsAdminBatchDeleteRequest']
export type AdminBatchDeleteCommentsResult = ApiSchemas['CommentsAdminBatchDeleteResult']

export type ListVideoCommentsQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'hot' | 'floor' | 'createdAt'
  sortOrder?: 'asc' | 'desc'
  authorOnly?: boolean
  previewReplies?: number
}

export type AdminCommentsQuery = {
  targetType?: string
  targetRef?: string
  authorUid?: number
  q?: string
  status?: 'all' | 'active' | 'tombstoned' | ''
  page?: number
  pageSize?: number
}

// ---------------------------------------------------------------------------
// 3. Danmaku (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type DanmakuItem = ApiSchemas['DanmakuItem']
export type AdminDanmakuItem = ApiSchemas['DanmakuAdminItem']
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

export type AdminDanmakuQuery = {
  videoRef?: string
  partId?: number
  authorUid?: number
  q?: string
  pool?: DanmakuPool | ''
  page?: number
  pageSize?: number
}

export type AdminBatchDeleteDanmakuRequest = ApiSchemas['DanmakuAdminBatchDeleteRequest']
export type AdminBatchDeleteDanmakuResult = ApiSchemas['DanmakuStudioBatchActionResult']
export type DanmakuMigratePartsRequest = ApiSchemas['DanmakuMigratePartsRequest']
export type DanmakuMigratePartsResult = ApiSchemas['DanmakuMigratePartsResult']

// ---------------------------------------------------------------------------
// 3b. Collections, Subtitles & Public Favorites Patrol
// ---------------------------------------------------------------------------

export type VideoCollectionItem = ApiSchemas['VideoCollectionsCollectionData']
export type SubtitleTrackItem = ApiSchemas['SubtitlesTrackData']
export type FavoriteFolderItem = ApiSchemas['FavoritesFolderData']
export type AdminUpdateFavoriteRequest = ApiSchemas['FavoritesAdminUpdateFolderRequest']

export type AdminCollectionsQuery = {
  visibility?: 'all' | 'public' | 'private' | ''
  ownerUid?: number
  q?: string
  page?: number
  pageSize?: number
}

export type AdminSubtitlesQuery = {
  videoRef?: string
  lang?: string
  source?: 'creator' | 'crowd' | 'asr' | ''
  q?: string
  page?: number
  pageSize?: number
}

export type AdminFavoritesQuery = {
  visibility?: 'all' | 'public' | 'private' | ''
  ownerUid?: number
  q?: string
  page?: number
  pageSize?: number
}

// ---------------------------------------------------------------------------
// 4. Tags (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type TagLocalizedName = ApiSchemas['TagsLocalizedName']
export type TagItem = ApiSchemas['TagsItem']
export type TagRelationSummary = ApiSchemas['TagsRelationSummary']
export type TagWikiDetail = ApiSchemas['TagsWikiDetail']
export type TagWikiRevision = ApiSchemas['TagsWikiRevision']
export type TagCreateRequest = ApiSchemas['TagsCreateRequest']
export type TagUpdateRequest = ApiSchemas['TagsUpdateRequest']
export type TagUpdateWikiRequest = ApiSchemas['TagsUpdateWikiRequest']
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
  // Videos (8)
  'GET /api/v1/admin/videos/pending',
  'GET /api/v1/admin/videos',
  'GET /api/v1/admin/videos/{videoRef}',
  'PATCH /api/v1/admin/videos/{videoUuid}',
  'POST /api/v1/admin/videos/batch-moderate',
  'POST /api/v1/admin/videos/{videoUuid}/approve',
  'POST /api/v1/admin/videos/{videoUuid}/reject',
  'DELETE /api/v1/admin/videos/{videoUuid}',
  // Transcode & Playback (3)
  'GET /api/v1/admin/videos/{videoRef}/playback',
  'GET /api/v1/admin/transcode/jobs',
  'POST /api/v1/admin/videos/{videoUuid}/parts/{partId}/transcode',
  // Comments (3)
  'GET /api/v1/admin/comments',
  'POST /api/v1/admin/comments/batch-delete',
  'DELETE /api/v1/admin/comments/{commentId}',
  // Danmaku (4)
  'GET /api/v1/admin/danmaku',
  'POST /api/v1/admin/danmaku/batch-delete',
  'DELETE /api/v1/admin/danmaku/{danmakuId}',
  'POST /api/v1/admin/danmaku/migrate-parts',
  // Collections, Subtitles & Favorites (5)
  'GET /api/v1/admin/video-collections',
  'DELETE /api/v1/admin/video-collections/{collectionId}',
  'GET /api/v1/admin/subtitles',
  'GET /api/v1/admin/favorites',
  'PATCH /api/v1/admin/favorites/{favoriteId}',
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

    listAdminVideos(
      query: AdminVideosQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VideoItem>> {
      return client.requestList<VideoItem>('/api/v1/admin/videos', {
        query: {
          status: query.status && query.status !== 'all' ? query.status : undefined,
          visibility: query.visibility && query.visibility !== 'all' ? query.visibility : undefined,
          format: query.format || undefined,
          ageRating: query.ageRating || undefined,
          partition: query.partition?.trim() || undefined,
          authorUid: query.authorUid,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    getAdminVideoDetail(videoRef: string, signal?: AbortSignal): Promise<VideoItem> {
      return client.requestData<VideoItem>(
        `/api/v1/admin/videos/${encodeURIComponent(videoRef.trim())}`,
        { signal },
      )
    },

    updateAdminVideo(videoUuid: string, body: AdminUpdateVideoRequest): Promise<VideoItem> {
      return client.requestData<VideoItem>(
        `/api/v1/admin/videos/${encodeURIComponent(videoUuid.trim())}`,
        {
          method: 'PATCH',
          body,
        },
      )
    },

    batchModerateVideos(body: AdminBatchModerateVideosRequest): Promise<AdminBatchModerateVideosResult> {
      return client.requestData<AdminBatchModerateVideosResult>(
        '/api/v1/admin/videos/batch-moderate',
        {
          method: 'POST',
          body,
        },
      )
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

    getAdminVideoPlayback(
      videoRef: string,
      partId?: string | number,
      signal?: AbortSignal,
    ): Promise<AdminPlaybackData> {
      return client.requestData<AdminPlaybackData>(
        `/api/v1/admin/videos/${encodeURIComponent(videoRef.trim())}/playback`,
        {
          query: partId !== undefined && String(partId).trim() !== '' ? { partId: String(partId).trim() } : undefined,
          signal,
        },
      )
    },

    listAdminTranscodeJobs(
      query: AdminTranscodeJobsQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<TranscodeJobItem>> {
      return client.requestList<TranscodeJobItem>('/api/v1/admin/transcode/jobs', {
        query: {
          status: query.status && query.status !== 'all' ? query.status : undefined,
          videoUuid: query.videoUuid?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    retryPartTranscode(
      videoUuid: string,
      partId: string | number,
      body?: AdminTriggerTranscodeRequest,
    ): Promise<TranscodeJobItem> {
      return client.requestData<TranscodeJobItem>(
        `/api/v1/admin/videos/${encodeURIComponent(videoUuid.trim())}/parts/${encodeURIComponent(String(partId).trim())}/transcode`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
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

    listAdminComments(
      query: AdminCommentsQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<CommentItem>> {
      return client.requestList<CommentItem>('/api/v1/admin/comments', {
        query: {
          targetType: query.targetType?.trim() || undefined,
          targetRef: query.targetRef?.trim() || undefined,
          authorUid: query.authorUid,
          q: query.q?.trim() || undefined,
          status: query.status && query.status !== 'all' ? query.status : undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    batchDeleteComments(body: AdminBatchDeleteCommentsRequest): Promise<AdminBatchDeleteCommentsResult> {
      return client.requestData<AdminBatchDeleteCommentsResult>('/api/v1/admin/comments/batch-delete', {
        method: 'POST',
        body,
      })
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

    listAdminDanmaku(
      query: AdminDanmakuQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<AdminDanmakuItem>> {
      return client.requestList<AdminDanmakuItem>('/api/v1/admin/danmaku', {
        query: {
          videoRef: query.videoRef?.trim() || undefined,
          partId: query.partId,
          authorUid: query.authorUid,
          q: query.q?.trim() || undefined,
          pool: query.pool || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    batchDeleteDanmaku(body: AdminBatchDeleteDanmakuRequest): Promise<AdminBatchDeleteDanmakuResult> {
      return client.requestData<AdminBatchDeleteDanmakuResult>('/api/v1/admin/danmaku/batch-delete', {
        method: 'POST',
        body,
      })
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

    listAdminCollections(
      query: AdminCollectionsQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VideoCollectionItem>> {
      return client.requestList<VideoCollectionItem>('/api/v1/admin/video-collections', {
        query: {
          visibility: query.visibility && query.visibility !== 'all' ? query.visibility : undefined,
          ownerUid: query.ownerUid,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    async deleteAdminCollection(collectionId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/video-collections/${encodeURIComponent(collectionId.trim())}`,
        { method: 'DELETE' },
      )
    },

    listAdminSubtitles(
      query: AdminSubtitlesQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<SubtitleTrackItem>> {
      return client.requestList<SubtitleTrackItem>('/api/v1/admin/subtitles', {
        query: {
          videoRef: query.videoRef?.trim() || undefined,
          lang: query.lang?.trim() || undefined,
          source: query.source || undefined,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    async deleteSubtitleTrack(videoRef: string, subtitleId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/videos/${encodeURIComponent(videoRef.trim())}/subtitles/${encodeURIComponent(subtitleId.trim())}`,
        { method: 'DELETE' },
      )
    },

    listAdminFavorites(
      query: AdminFavoritesQuery = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<FavoriteFolderItem>> {
      return client.requestList<FavoriteFolderItem>('/api/v1/admin/favorites', {
        query: {
          visibility: query.visibility && query.visibility !== 'all' ? query.visibility : undefined,
          ownerUid: query.ownerUid,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    updateAdminFavorite(
      favoriteId: number,
      body: AdminUpdateFavoriteRequest,
    ): Promise<FavoriteFolderItem> {
      return client.requestData<FavoriteFolderItem>(`/api/v1/admin/favorites/${favoriteId}`, {
        method: 'PATCH',
        body,
      })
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

    createTag(body: TagCreateRequest): Promise<TagItem> {
      return client.requestData<TagItem>('/api/v1/tags', {
        method: 'POST',
        body,
      })
    },

    updateTag(tagId: number, body: TagUpdateRequest): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/tags/${tagId}`, {
        method: 'PATCH',
        body,
      })
    },

    getTagById(tagId: number, signal?: AbortSignal): Promise<TagItem> {
      return client.requestData<TagItem>(`/api/v1/tags/${tagId}`, { signal })
    },

    getTagWiki(tagId: number, signal?: AbortSignal): Promise<TagWikiDetail> {
      return client.requestData<TagWikiDetail>(`/api/v1/tags/${tagId}/wiki`, { signal })
    },

    updateTagWiki(tagId: number, body: TagUpdateWikiRequest): Promise<TagWikiDetail> {
      return client.requestData<TagWikiDetail>(`/api/v1/tags/${tagId}/wiki`, {
        method: 'PATCH',
        body,
      })
    },

    listTagWikiRevisions(
      tagId: number,
      query: { page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<TagWikiRevision>> {
      return client.requestList<TagWikiRevision>(`/api/v1/tags/${tagId}/wiki/revisions`, {
        query: {
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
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
