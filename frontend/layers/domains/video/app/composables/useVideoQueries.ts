import { useApiClient, usePagedQuery } from '@dokidoki/platform-data'
import { useQuery } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import {
  createVideoApi,
  type CommentItem,
  type DanmakuItem,
  type DanmakuPool,
  type TagItem,
  type TagWikiDetail,
  type TagWorkItem,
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

export function usePendingVideosCountQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const api = useVideoApi()
  return useQuery<number>({
    queryKey: ['video', 'pending', 'kpi-count'],
    staleTime: 30_000,
    enabled: () => Boolean(toValue(enabled)),
    queryFn: async ({ signal }) => {
      const page = await api.listPendingVideos({ page: 1, pageSize: 1 }, signal)
      return page.total ?? page.items.length
    },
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
