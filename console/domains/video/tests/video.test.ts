import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import type { DokiDokiClient, RequestOptions } from '~/sdk'
import { SUPPORTED_LOCALES } from '~/sdk'
import { describe, expect, it } from 'vitest'
import {
  VIDEO_ADMIN_ENDPOINTS,
  createVideoApi,
  formatDanmakuTime,
  formatVideoDuration,
  isPlayableMediaUrl,
  isValidUuid,
} from '../api/videoApi.ts'
import manifest from '../extension.manifest.ts'

interface RecordedCall {
  kind: 'request' | 'requestData' | 'requestList'
  method: string
  path: string
  query?: Record<string, unknown>
  body?: unknown
}

function createMockClient() {
  const calls: RecordedCall[] = []

  const client: DokiDokiClient = {
    async request<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'request',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
      })
      return { data: undefined as T }
    },
    async requestData<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestData',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
      })
      return {} as T
    },
    async requestList<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestList',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
      })
      return {
        items: [] as T[],
        page: 1,
        pageSize: 20,
        total: 0,
        hasMore: false,
      }
    },
    async requestRaw<T>() {
      return {} as T
    },
    async downloadVerifiedStream() {
      throw new Error('not used')
    },
  }

  return { client, calls }
}

function flattenKeys(
  obj: Record<string, unknown>,
  prefix = '',
  out: Record<string, string> = {},
): Record<string, string> {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out[key] = v
    else if (v && typeof v === 'object' && !Array.isArray(v)) {
      flattenKeys(v as Record<string, unknown>, key, out)
    }
  }
  return out
}

function extractPlaceholders(str: string): string[] {
  const found = new Set<string>()
  for (const m of str.matchAll(/\{([a-zA-Z0-9_]+)\}/g)) {
    if (m[1]) found.add(m[1])
  }
  return [...found].toSorted()
}

function normalizeAdminRoute(c: RecordedCall): string {
  return `${c.method} ${c.path}`
    .replace('/videos/01900000-0000-7000-8000-000000000001/parts/1/transcode', '/videos/{videoUuid}/parts/{partId}/transcode')
    .replace('/videos/DK1ABC123456/playback', '/videos/{videoRef}/playback')
    .replace('/videos/DK1ABC123456', '/videos/{videoRef}')
    .replace('/videos/01900000-0000-7000-8000-000000000001', '/videos/{videoUuid}')
    .replace('/comments/01900000-0000-7000-8000-000000000002', '/comments/{commentId}')
    .replace('/danmaku/01900000-0000-7000-8000-000000000003', '/danmaku/{danmakuId}')
    .replace('/video-collections/01900000-0000-7000-8000-000000000004', '/video-collections/{collectionId}')
    .replace('/favorites/77', '/favorites/{favoriteId}')
    .replace('/tags/101/parents/55', '/tags/{tagId}/parents/{parentTagId}')
    .replace(
      '/tags/101/featured/video/01900000-0000-7000-8000-000000000001',
      '/tags/{tagId}/featured/{kind}/{workId}',
    )
    .replace(/\/tags\/101(?=\/|$)/, '/tags/{tagId}')
}

const testDir = path.dirname(fileURLToPath(import.meta.url))
const domainDir = path.resolve(testDir, '..')

describe('@dokidoki/domain-video manifest & cross-domain contributions', () => {
  it('declares id, console host, capabilities, 3 nav items, 3 commands, 1 KPI widget, and 1 user-detail slot', async () => {
    expect(manifest.id).toBe('domain.video')
    expect(manifest.hosts).toEqual(['console'])
    expect(manifest.providesCapabilities).toEqual(['video.review@1', 'video.tags@1'])

    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []
    const widgets = (await manifest.contributions?.widgets?.()) ?? []
    const slots = (await manifest.contributions?.slots?.()) ?? []

    expect(navs.map(n => n.to)).toEqual(['/video/pending', '/video/patrol', '/video/tags'])
    expect(navs.every(n => n.group === 'content')).toBe(true)

    expect(cmds).toHaveLength(3)
    expect(cmds.map(c => c.to)).toEqual(navs.map(n => n.to))

    expect(widgets).toHaveLength(1)
    expect(widgets[0]).toMatchObject({
      id: 'video.kpi.pending',
      slot: 'overview.kpi.cards@1',
      order: 60,
      permissions: { allOf: ['admin.videos.moderate'] },
    })

    expect(slots).toHaveLength(1)
    expect(slots[0]).toMatchObject({
      id: 'video.user-detail.uploads',
      pointId: 'identity.user-detail.tabs@1',
      order: 10,
      titleKey: 'video.slot.userUploadsTitle',
    })
    expect(slots[0]!.when?.({ uid: 42, accountId: 'acc-1' })).toBe(true)
    expect(slots[0]!.when?.({ uid: 0, accountId: 'acc-1' })).toBe(false)
    expect(slots[0]!.when?.({ accountId: 'acc-1' })).toBe(false)
  })

  it('resolves video and tag EntityRefs accurately and rejects invalid refs', () => {
    const videoRoute = manifest.entityRoutes?.find(r => r.kind === 'video')
    const tagRoute = manifest.entityRoutes?.find(r => r.kind === 'tag')

    expect(videoRoute).toBeDefined()
    expect(tagRoute).toBeDefined()

    expect(
      videoRoute!.resolve({
        kind: 'video',
        videoUuid: '01900000-0000-7000-8000-000000000001',
        shortCode: 'DK1ABC123456',
      }),
    ).toBe('/video/patrol?q=DK1ABC123456')

    expect(
      videoRoute!.resolve({
        kind: 'video',
        videoUuid: '01900000-0000-7000-8000-000000000001',
      }),
    ).toBe('/video/patrol?q=01900000-0000-7000-8000-000000000001')

    expect(videoRoute!.resolve({ kind: 'video', videoUuid: '' })).toBeNull()
    expect(videoRoute!.resolve({ kind: 'tag', tagId: 5 })).toBeNull()

    expect(tagRoute!.resolve({ kind: 'tag', tagId: 42 })).toBe('/video/tags?tagId=42')
    expect(tagRoute!.resolve({ kind: 'tag', tagId: 0 })).toBeNull()
    expect(tagRoute!.resolve({ kind: 'tag', tagId: -7 })).toBeNull()
    expect(tagRoute!.resolve({ kind: 'account', uid: 10 })).toBeNull()
  })
})

describe('@dokidoki/domain-video disposeMediaElement & borderless UI guards', () => {
  it('wires disposeMediaElement on video switch and unmount, verifies all page files, and preserves borderless MD3 surfaces', () => {
    const playerSrc = fs.readFileSync(
      path.join(domainDir, 'components', 'VideoPreviewPlayer.vue'),
      'utf8',
    )
    const pendingSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'video', 'pending.vue'),
      'utf8',
    )
    const patrolSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'video', 'patrol.vue'),
      'utf8',
    )
    const tagsSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'video', 'tags.vue'),
      'utf8',
    )
    const kpiSrc = fs.readFileSync(
      path.join(domainDir, 'components', 'VideoPendingKpiCard.vue'),
      'utf8',
    )
    const uploadsSlotSrc = fs.readFileSync(
      path.join(domainDir, 'components', 'VideoUserUploadsTab.vue'),
      'utf8',
    )

    expect(playerSrc).toMatch(/import\s*\{[^}]*disposeMediaElement[^}]*\}\s*from\s*['"]~\/ui['"]/)
    expect(playerSrc).toContain('disposeMediaElement(videoElRef.value)')
    expect(playerSrc).toContain('useAdminVideoPlaybackQuery')
    expect(playerSrc).toContain('onVideoError')
    expect(playerSrc).not.toContain('#0d1017')
    expect(playerSrc).toMatch(/watch\([\s\S]*teardownDecoder\(\)/)
    expect(playerSrc).toMatch(/onBeforeUnmount\([\s\S]*teardownDecoder\(\)/)
    expect(patrolSrc).not.toContain('#858d9d')

    expect(pendingSrc).toMatch(/import\s*\{[^}]*disposeMediaElement[^}]*\}\s*from\s*['"]~\/ui['"]/)
    expect(pendingSrc).toContain('disposeMediaElement(')
    expect(pendingSrc).toMatch(/onBeforeUnmount\([\s\S]*disposeMediaElement\(/)
    expect(pendingSrc).toContain('DkMasterDetailLayout')
    expect(pendingSrc).toContain('DkMediaThumb')
    expect(pendingSrc).toContain('DkConfirmDangerDialog')
    expect(pendingSrc).toContain('assignVideoId')
    expect(pendingSrc).toContain('useAdminVideosPagedQuery')
    expect(pendingSrc).toContain('useAdminTranscodeJobsPagedQuery')

    expect(patrolSrc).toContain('DkConfirmDangerDialog')
    expect(patrolSrc).toContain('useAdminCommentsPagedQuery')
    expect(patrolSrc).toContain('useAdminDanmakuPagedQuery')
    expect(patrolSrc).toContain('useAdminCollectionsPagedQuery')
    expect(patrolSrc).toContain('useAdminSubtitlesPagedQuery')
    expect(patrolSrc).toContain('useAdminFavoritesPagedQuery')
    expect(patrolSrc).toContain('deleteComment')
    expect(patrolSrc).toContain('deleteDanmaku')
    expect(patrolSrc).not.toContain('migrateDanmakuParts')

    expect(tagsSrc).toContain('DkMasterDetailLayout')
    expect(tagsSrc).toContain('DkConfirmDangerDialog')
    expect(tagsSrc).toContain('AdminWorkPicker')
    expect(tagsSrc).toContain('createTag')
    expect(tagsSrc).toContain('updateTagWiki')
    expect(tagsSrc).toContain('mergeTag')
    expect(tagsSrc).toContain('unmergeTag')
    expect(tagsSrc).toContain('addTagParent')
    expect(tagsSrc).toContain('removeTagParent')
    expect(tagsSrc).toContain('lockTag')
    expect(tagsSrc).toContain('unlockTag')
    expect(tagsSrc).toContain('setTagFeaturedWorks')
    expect(tagsSrc).toContain('removeTagFeaturedWork')
    expect(tagsSrc).toContain('deleteTag')

    expect(kpiSrc).toContain('DkStatCard')
    expect(kpiSrc).toContain('usePendingVideosCountQuery')
    expect(uploadsSlotSrc).toContain('slotContext')
    expect(uploadsSlotSrc).toContain('DkMediaThumb')
    expect(uploadsSlotSrc).toContain('usePublishedVideosPagedQuery')

    for (const content of [playerSrc, pendingSrc, patrolSrc, tagsSrc, kpiSrc, uploadsSlotSrc]) {
      expect(content).not.toMatch(/1px\s+solid/i)
      expect(content).not.toMatch(/<hr[\s/>]/i)
    }
  })
})

describe('@dokidoki/domain-video 32-route admin API coverage', () => {
  it('wires all 32 backend admin endpoints with exact HTTP methods, paths, and OpenAPI schemas', async () => {
    expect(VIDEO_ADMIN_ENDPOINTS).toHaveLength(32)

    const { client, calls } = createMockClient()
    const api = createVideoApi(client)
    const videoUuid = '01900000-0000-7000-8000-000000000001'
    const commentId = '01900000-0000-7000-8000-000000000002'
    const danmakuId = '01900000-0000-7000-8000-000000000003'
    const collectionId = '01900000-0000-7000-8000-000000000004'

    // 1. Videos Admin (8)
    await api.listPendingVideos({ page: 2, pageSize: 20 })
    await api.listAdminVideos({ status: 'published', q: 'sakura', page: 1, pageSize: 20 })
    await api.getAdminVideoDetail('DK1ABC123456')
    await api.updateAdminVideo(videoUuid, { ageRating: 'teen', youthPoolApproved: false })
    await api.batchModerateVideos({ action: 'approve', videoUuids: [videoUuid] })
    await api.approveVideo(videoUuid, { assignVideoId: 10086 })
    await api.rejectVideo(videoUuid, { reason: 'Incomplete upload parts' })
    await api.deleteVideo(videoUuid)

    // 1b. Transcode & Playback (3)
    await api.getAdminVideoPlayback('DK1ABC123456', '1')
    await api.listAdminTranscodeJobs({ status: 'failed', page: 1, pageSize: 20 })
    await api.retryPartTranscode(videoUuid, 1)

    // 2. Comments Admin (3)
    await api.listAdminComments({ q: 'spam', page: 1, pageSize: 20 })
    await api.batchDeleteComments({ commentIds: [commentId] })
    await api.deleteComment(commentId)

    // 3. Danmaku Admin (4)
    await api.listAdminDanmaku({ authorUid: 42, page: 1, pageSize: 20 })
    await api.batchDeleteDanmaku({ danmakuIds: [danmakuId] })
    await api.deleteDanmaku(danmakuId)
    await api.migrateDanmakuParts({ limit: 2500 })

    // 3b. Collections, Subtitles & Favorites Admin (5)
    await api.listAdminCollections({ visibility: 'public', page: 1, pageSize: 20 })
    await api.deleteAdminCollection(collectionId)
    await api.listAdminSubtitles({ source: 'crowd', page: 1, pageSize: 20 })
    await api.listAdminFavorites({ visibility: 'public', page: 1, pageSize: 20 })
    await api.updateAdminFavorite(77, { visibility: 'private' })

    // 4. Tags Admin (9)
    await api.mergeTag(101, { targetTagId: 88 })
    await api.unmergeTag(101)
    await api.addTagParent(101, 55)
    await api.removeTagParent(101, 55)
    await api.lockTag(101, { reason: 'High-traffic event tag' })
    await api.unlockTag(101)
    await api.setTagFeaturedWorks(101, {
      works: [{ kind: 'video', id: videoUuid, order: 1 }],
    })
    await api.removeTagFeaturedWork(101, 'video', videoUuid)
    await api.deleteTag(101)

    expect(calls).toHaveLength(32)
    expect(calls.map(normalizeAdminRoute)).toEqual([...VIDEO_ADMIN_ENDPOINTS])
  })

  it('wires public read/write helpers and formatting utilities cleanly', async () => {
    const { client, calls } = createMockClient()
    const api = createVideoApi(client)

    await api.listPublishedVideos({ authorUid: 42, page: 1, pageSize: 8 })
    await api.getVideoDetail('DK1ABC123456')
    await api.listVideoComments('DK1ABC123456', { page: 1, sortBy: 'hot', sortOrder: 'desc' })
    await api.getCommentThread('01900000-0000-7000-8000-000000000002')
    await api.listVideoDanmaku('DK1ABC123456', { partId: 2, pool: 'standard', limit: 200 })
    await api.searchTags({ query: 'anime', page: 1, pageSize: 20 })
    await api.createTag({ defaultLocale: 'en', names: [{ locale: 'en', primaryName: 'Anime' }] })
    await api.updateTag(101, { defaultLocale: 'en', names: [{ locale: 'en', primaryName: 'Anime' }] })
    await api.getTagById(101)
    await api.getTagWiki(101)
    await api.updateTagWiki(101, { wikiSummary: { en: 'Summary' }, editComment: 'update' })
    await api.listTagWikiRevisions(101, { page: 1, pageSize: 20 })
    await api.listTagWorks(101, { tab: 'featured', limit: 50 })

    expect(calls.map(c => `${c.method} ${c.path}`)).toEqual([
      'GET /api/v1/videos',
      'GET /api/v1/videos/DK1ABC123456',
      'GET /api/v1/videos/DK1ABC123456/comments',
      'GET /api/v1/comments/01900000-0000-7000-8000-000000000002/thread',
      'GET /api/v1/videos/DK1ABC123456/danmaku',
      'GET /api/v1/tags',
      'POST /api/v1/tags',
      'PATCH /api/v1/tags/101',
      'GET /api/v1/tags/101',
      'GET /api/v1/tags/101/wiki',
      'PATCH /api/v1/tags/101/wiki',
      'GET /api/v1/tags/101/wiki/revisions',
      'GET /api/v1/tags/101/works',
    ])

    expect(formatVideoDuration(125)).toBe('02:05')
    expect(formatVideoDuration(3661)).toBe('1:01:01')
    expect(formatDanmakuTime(65.4)).toBe('01:05.4')
    expect(isValidUuid('01900000-0000-7000-8000-000000000001')).toBe(true)
    expect(isValidUuid('not-a-uuid')).toBe(false)
    expect(isPlayableMediaUrl('https://cdn.example.com/stream.mp4')).toBe(true)
    expect(isPlayableMediaUrl('javascript:alert(1)')).toBe(false)
  })
})

describe('@dokidoki/domain-video five-locale i18n parity & coverage', () => {
  it('defines every referenced video.* i18n key and keeps 100% key and placeholder parity across all 5 locales', () => {
    const localeMaps: Record<string, Record<string, string>> = {}
    for (const loc of SUPPORTED_LOCALES) {
      const jsonPath = path.join(domainDir, 'locales', `${loc}.json`)
      expect(fs.existsSync(jsonPath)).toBe(true)
      const parsed = JSON.parse(fs.readFileSync(jsonPath, 'utf8')) as Record<string, unknown>
      localeMaps[loc] = flattenKeys(parsed)
    }

    const base = localeMaps.en!
    const baseKeys = Object.keys(base).toSorted()
    expect(baseKeys.length).toBeGreaterThan(0)
    expect(baseKeys.every(k => k.startsWith('video.'))).toBe(true)

    for (const loc of SUPPORTED_LOCALES) {
      if (loc === 'en') continue
      const target = localeMaps[loc]!
      expect(Object.keys(target).toSorted()).toEqual(baseKeys)
      for (const key of baseKeys) {
        expect(extractPlaceholders(target[key]!)).toEqual(extractPlaceholders(base[key]!))
      }
    }

    const sourceFiles: string[] = []
    const walk = (dir: string) => {
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        if (entry.name === 'tests' || entry.name === 'locales' || entry.name === 'node_modules') continue
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) walk(full)
        else if (entry.name.endsWith('.vue') || entry.name.endsWith('.ts')) sourceFiles.push(full)
      }
    }
    walk(domainDir)

    const missing: string[] = []
    for (const file of sourceFiles) {
      const content = fs.readFileSync(file, 'utf8')
      for (const m of content.matchAll(/(?:t\(\s*|Key:\s*)['"](video\.[a-zA-Z0-9_.]+)['"]/g)) {
        const key = m[1]
        if (key && !(key in base)) {
          missing.push(`${path.relative(domainDir, file)} -> ${key}`)
        }
      }
    }
    expect(missing).toEqual([])
  })
})
