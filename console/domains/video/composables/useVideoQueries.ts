import { useApiClient, usePagedQuery } from '~/platform/data'
import { useQuery } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import {
  createVideoApi,
  type AdminCollectionsQuery,
  type AdminCommentsQuery,
  type AdminDanmakuItem,
  type AdminDanmakuQuery,
  type AdminFavoritesQuery,
  type AdminPlaybackData,
  type AdminSubtitlesQuery,
  type AdminTranscodeJobsQuery,
  type AdminVideosQuery,
  type CommentItem,
  type DanmakuItem,
  type DanmakuPool,
  type FavoriteFolderItem,
  type SubtitleTrackItem,
  type TagItem,
  type TagWikiDetail,
  type TagWikiRevision,
  type TagWorkItem,
  type TranscodeJobItem,
  type VideoCollectionItem,
  type VideoItem,
} from '../api/videoApi.ts'

export function useVideoApi() {
  return createVideoApi(useApiClient())
}

export function usePendingVideosPagedQuery(options: {
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<VideoItem>({
    queryKey: computed(() => [
      'video',
      'pending',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/videos/pending',
    query: () => ({
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

export function useAdminVideosPagedQuery(
  params: MaybeRefOrGetter<AdminVideosQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<VideoItem>({
    queryKey: computed(() => ['video', 'admin-catalog', toValue(params)]),
    path: '/api/v1/admin/videos',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        visibility: p.visibility && p.visibility !== 'all' ? p.visibility : undefined,
        format: p.format || undefined,
        ageRating: p.ageRating || undefined,
        partition: p.partition?.trim() || undefined,
        authorUid: p.authorUid,
        q: p.q?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useAdminVideoPlaybackQuery(
  videoRef: MaybeRefOrGetter<string>,
  partId: MaybeRefOrGetter<string | number | undefined>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useVideoApi()
  return useQuery<AdminPlaybackData | null>({
    queryKey: computed(() => [
      'video',
      'admin-playback',
      toValue(videoRef).trim(),
      String(toValue(partId) ?? ''),
    ]),
    retry: false,
    staleTime: 60_000,
    enabled: () => Boolean(toValue(videoRef).trim()) && Boolean(toValue(enabled)),
    queryFn: async ({ signal }) => {
      const refVal = toValue(videoRef).trim()
      if (!refVal) return null
      try {
        return await api.getAdminVideoPlayback(refVal, toValue(partId), signal)
      } catch {
        return null
      }
    },
  })
}

export function useAdminTranscodeJobsPagedQuery(
  params: MaybeRefOrGetter<AdminTranscodeJobsQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<TranscodeJobItem>({
    queryKey: computed(() => ['video', 'admin-transcode-jobs', toValue(params)]),
    path: '/api/v1/admin/transcode/jobs',
    query: () => {
      const p = toValue(params)
      return {
        status: p.status && p.status !== 'all' ? p.status : undefined,
        videoUuid: p.videoUuid?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function usePendingVideosCountQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const api = useVideoApi()
  return useQuery<number | null>({
    queryKey: ['video', 'pending', 'kpi-count'],
    staleTime: 30_000,
    enabled: () => Boolean(toValue(enabled)),
    queryFn: ({ signal }) => api.pendingVideoCount(signal),
  })
}

export function usePublishedVideosPagedQuery(options: {
  authorUid?: MaybeRefOrGetter<number | undefined>
  query?: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  sortBy?: MaybeRefOrGetter<'uploadedAt' | 'watchedCount' | 'relevance'>
  sortOrder?: MaybeRefOrGetter<'asc' | 'desc'>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<VideoItem>({
    queryKey: computed(() => [
      'video',
      'published',
      toValue(options.authorUid) ?? '',
      toValue(options.query) ?? '',
      toValue(options.page),
      toValue(options.pageSize),
      toValue(options.sortBy) ?? 'uploadedAt',
      toValue(options.sortOrder) ?? 'desc',
    ]),
    path: '/api/v1/videos',
    query: () => ({
      authorUid: toValue(options.authorUid),
      query: toValue(options.query) || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
      sortBy: toValue(options.sortBy) ?? 'uploadedAt',
      sortOrder: toValue(options.sortOrder) ?? 'desc',
    }),
    enabled: options.enabled,
  })
}

export function useAdminCommentsPagedQuery(
  params: MaybeRefOrGetter<AdminCommentsQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<CommentItem>({
    queryKey: computed(() => ['video', 'admin-comments', toValue(params)]),
    path: '/api/v1/admin/comments',
    query: () => {
      const p = toValue(params)
      return {
        targetType: p.targetType?.trim() || undefined,
        targetRef: p.targetRef?.trim() || undefined,
        authorUid: p.authorUid,
        q: p.q?.trim() || undefined,
        status: p.status && p.status !== 'all' ? p.status : undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useVideoCommentsPagedQuery(options: {
  videoRef: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  sortBy: MaybeRefOrGetter<'hot' | 'floor' | 'createdAt'>
  sortOrder: MaybeRefOrGetter<'asc' | 'desc'>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<CommentItem>({
    queryKey: computed(() => [
      'video',
      'comments',
      toValue(options.videoRef).trim(),
      toValue(options.page),
      toValue(options.pageSize),
      toValue(options.sortBy),
      toValue(options.sortOrder),
    ]),
    path: () => `/api/v1/videos/${encodeURIComponent(toValue(options.videoRef).trim())}/comments`,
    query: () => ({
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
      sortBy: toValue(options.sortBy),
      sortOrder: toValue(options.sortOrder),
      previewReplies: 3,
    }),
    enabled: () => Boolean(toValue(options.videoRef).trim()) && (options.enabled === undefined ? true : Boolean(toValue(options.enabled))),
  })
}

export function useAdminDanmakuPagedQuery(
  params: MaybeRefOrGetter<AdminDanmakuQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<AdminDanmakuItem>({
    queryKey: computed(() => ['video', 'admin-danmaku', toValue(params)]),
    path: '/api/v1/admin/danmaku',
    query: () => {
      const p = toValue(params)
      return {
        videoRef: p.videoRef?.trim() || undefined,
        partId: p.partId,
        authorUid: p.authorUid,
        q: p.q?.trim() || undefined,
        pool: p.pool || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useVideoDanmakuQuery(options: {
  videoRef: MaybeRefOrGetter<string>
  partId: MaybeRefOrGetter<number>
  pool: MaybeRefOrGetter<DanmakuPool | ''>
  fromSeconds?: MaybeRefOrGetter<number | undefined>
  toSeconds?: MaybeRefOrGetter<number | undefined>
  limit?: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  const api = useVideoApi()
  return useQuery<DanmakuItem[]>({
    queryKey: computed(() => [
      'video',
      'danmaku',
      toValue(options.videoRef).trim(),
      toValue(options.partId),
      toValue(options.pool),
      toValue(options.fromSeconds) ?? '',
      toValue(options.toSeconds) ?? '',
      toValue(options.limit) ?? 200,
    ]),
    enabled: () =>
      Boolean(toValue(options.videoRef).trim())
      && (options.enabled === undefined ? true : Boolean(toValue(options.enabled))),
    queryFn: ({ signal }) =>
      api.listVideoDanmaku(
        toValue(options.videoRef).trim(),
        {
          partId: toValue(options.partId),
          pool: toValue(options.pool) || undefined,
          fromSeconds: toValue(options.fromSeconds),
          toSeconds: toValue(options.toSeconds),
          limit: toValue(options.limit) ?? 200,
        },
        signal,
      ),
  })
}

export function useAdminCollectionsPagedQuery(
  params: MaybeRefOrGetter<AdminCollectionsQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<VideoCollectionItem>({
    queryKey: computed(() => ['video', 'admin-collections', toValue(params)]),
    path: '/api/v1/admin/video-collections',
    query: () => {
      const p = toValue(params)
      return {
        visibility: p.visibility && p.visibility !== 'all' ? p.visibility : undefined,
        ownerUid: p.ownerUid,
        q: p.q?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useAdminSubtitlesPagedQuery(
  params: MaybeRefOrGetter<AdminSubtitlesQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<SubtitleTrackItem>({
    queryKey: computed(() => ['video', 'admin-subtitles', toValue(params)]),
    path: '/api/v1/admin/subtitles',
    query: () => {
      const p = toValue(params)
      return {
        videoRef: p.videoRef?.trim() || undefined,
        lang: p.lang?.trim() || undefined,
        source: p.source || undefined,
        q: p.q?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useAdminFavoritesPagedQuery(
  params: MaybeRefOrGetter<AdminFavoritesQuery>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return usePagedQuery<FavoriteFolderItem>({
    queryKey: computed(() => ['video', 'admin-favorites', toValue(params)]),
    path: '/api/v1/admin/favorites',
    query: () => {
      const p = toValue(params)
      return {
        visibility: p.visibility && p.visibility !== 'all' ? p.visibility : undefined,
        ownerUid: p.ownerUid,
        q: p.q?.trim() || undefined,
        page: p.page ?? 1,
        pageSize: p.pageSize ?? 20,
      }
    },
    enabled,
  })
}

export function useTagsSearchPagedQuery(options: {
  query: MaybeRefOrGetter<string>
  ids?: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<TagItem>({
    queryKey: computed(() => [
      'video',
      'tags',
      'search',
      toValue(options.query).trim(),
      toValue(options.ids)?.trim() ?? '',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/tags',
    query: () => ({
      query: toValue(options.query).trim() || undefined,
      ids: toValue(options.ids)?.trim() || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

export function useTagWikiQuery(tagId: MaybeRefOrGetter<number | null>) {
  const api = useVideoApi()
  return useQuery<TagWikiDetail | null>({
    queryKey: computed(() => ['video', 'tags', 'wiki', toValue(tagId) ?? 0]),
    enabled: () => {
      const id = toValue(tagId)
      return typeof id === 'number' && Number.isInteger(id) && id > 0
    },
    queryFn: async ({ signal }) => {
      const id = toValue(tagId)
      if (!id) return null
      return api.getTagWiki(id, signal)
    },
  })
}

export function useTagWikiRevisionsQuery(
  tagId: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useVideoApi()
  return useQuery<TagWikiRevision[]>({
    queryKey: computed(() => ['video', 'tags', 'wiki-revisions', toValue(tagId) ?? 0]),
    enabled: () => {
      const id = toValue(tagId)
      return typeof id === 'number' && Number.isInteger(id) && id > 0 && Boolean(toValue(enabled))
    },
    queryFn: async ({ signal }) => {
      const id = toValue(tagId)
      if (!id) return []
      const page = await api.listTagWikiRevisions(id, { page: 1, pageSize: 30 }, signal)
      return [...page.items]
    },
  })
}

export function useTagFeaturedWorksQuery(tagId: MaybeRefOrGetter<number | null>) {
  const api = useVideoApi()
  return useQuery<TagWorkItem[]>({
    queryKey: computed(() => ['video', 'tags', 'featured-works', toValue(tagId) ?? 0]),
    enabled: () => {
      const id = toValue(tagId)
      return typeof id === 'number' && Number.isInteger(id) && id > 0
    },
    queryFn: async ({ signal }) => {
      const id = toValue(tagId)
      if (!id) return []
      const page = await api.listTagWorks(id, { tab: 'featured', limit: 50 }, signal)
      return [...page.items]
    },
  })
}
