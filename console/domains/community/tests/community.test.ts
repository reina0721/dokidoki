import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseEntityQuickJump, type DokiDokiClient, type RequestOptions } from '~/sdk'
import { describe, expect, it } from 'vitest'
import {
  COMMUNITY_ADMIN_ENDPOINTS,
  createCommunityApi,
  localDateTimeInputToMs,
  msToLocalDateTimeInput,
  parseCsvPositiveInts,
  parseCsvStrings,
} from '../api/communityApi.ts'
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

function extractPlaceholders(template: string): string[] {
  return [...template.matchAll(/\{([a-zA-Z0-9_]+)\}/g)]
    .map(m => m[1]!)
    .toSorted()
}

function normalizeRoute(c: RecordedCall): string {
  return `${c.method} ${c.path}`
    .replace('/moments/moment-1', '/moments/{momentId}')
    .replace('/articles/pending/article-1', '/articles/pending/{articleId}')
    .replace('/articles/article-1', '/articles/{articleId}')
    .replace('/visual-works/work-1', '/visual-works/{workId}')
    .replace('/qa/questions/question-1', '/qa/questions/{questionId}')
    .replace('/qa/answers/answer-1', '/qa/answers/{answerId}')
    .replace('/answers/answer-1', '/answers/{answerId}')
    .replace('/wiki/entries/sakura-entry', '/wiki/entries/{entryRef}')
    .replace('/wiki/proposals/proposal-1', '/wiki/proposals/{proposalId}')
    .replace('/cocreate/polls/poll-1', '/cocreate/polls/{pollId}')
    .replace('/cocreate/debates/debate-1', '/cocreate/debates/{debateId}')
    .replace('/cocreate/forms/form-1', '/cocreate/forms/{formId}')
    .replace('/partitions/anime', '/partitions/{slug}')
    .replace('/discovery/weekly-picks/12', '/discovery/weekly-picks/{issueNumber}')
    .replace('/discovery/items/video/vid-1', '/discovery/items/{kind}/{targetId}')
    .replace('/feed-groups/group-1', '/feed-groups/{groupId}')
    .replace('/circles/circle-1', '/circles/{circleId}')
    .replace('/topics/spring-festival/hosts/42', '/topics/{topicRef}/hosts/{uid}')
    .replace('/search/documents/article/doc-99', '/search/documents/{kind}/{id}')
    .replace('/notifications/system/bcast-1', '/notifications/system/{broadcastId}')
    .replace('/quizzes/questions/question-1', '/quizzes/questions/{questionId}')
    .replace('/tasks/task-1', '/tasks/{taskId}')
    .replace(/\/users\/42(?=\/|$)/, '/users/{uid}')
    .replace('/annual-reports/2025/generate', '/annual-reports/{year}/generate')
    .replace('/vanity/vault/entry-1', '/vanity/vault/{entryId}')
    .replace('/vanity/vouchers/VOUCH-1/revoke', '/vanity/vouchers/{code}/revoke')
    .replace('/vanity/handles/squatted', '/vanity/handles/{handle}')
    .replace('/achievements/early_adopter', '/achievements/{achievementId}')
    .replace('/time-capsules/cap-1', '/time-capsules/{capsuleId}')
    .replace('/airdrops/airdrop-1', '/airdrops/{airdropId}')
    .replace('/site/festival-themes/sakura-2026', '/site/festival-themes/{themeId}')
    .replace('/bots/bot-1', '/bots/{botId}')
    .replace('/webhooks/wh-1', '/webhooks/{webhookId}')
    .replace('/feeds/items/item-1', '/feeds/items/{itemId}')
    .replace('/federation/domains/mastodon.social', '/federation/domains/{domain}')
    .replace('/federation/actors/alice/disable', '/federation/actors/{handle}/disable')
}

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url))
const DOMAIN_DIR = path.resolve(TEST_DIR, '..')

describe('@dokidoki/domain-community manifest, routes & contributions', () => {
  it('declares console host, capabilities, 5 nav items, 5 commands, and 5 page files', async () => {
    expect(manifest.id).toBe('domain.community')
    expect(manifest.hosts).toEqual(['console'])
    expect(manifest.providesCapabilities).toEqual([
      'community.content@1',
      'community.culture@1',
      'community.federation@1',
    ])

    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []

    expect(navs.map(n => n.to)).toEqual([
      '/community/content',
      '/community/structure',
      '/community/search-ops',
      '/community/culture',
      '/community/open-federation',
    ])
    expect(navs.every(n => n.group === 'community')).toBe(true)

    expect(cmds).toHaveLength(5)
    expect(cmds.map(c => c.to)).toEqual(navs.map(n => n.to))

    const expectedPages = [
      'pages/community/content.vue',
      'pages/community/structure.vue',
      'pages/community/search-ops.vue',
      'pages/community/culture.vue',
      'pages/community/open-federation.vue',
    ]
    for (const rel of expectedPages) {
      expect(fs.existsSync(path.join(DOMAIN_DIR, rel)), `Missing page ${rel}`).toBe(true)
    }
  })

  it('resolves circle and article EntityRefs and parses cv/DA1 quick-jump tokens', () => {
    const circleRoute = manifest.entityRoutes?.find(r => r.kind === 'circle')
    expect(circleRoute).toBeDefined()
    expect(circleRoute!.resolve({ kind: 'circle', circleId: 'circle-abc-1' }))
      .toBe('/community/structure?tab=circles&circleId=circle-abc-1')
    expect(circleRoute!.resolve({ kind: 'circle', circleId: 'sakura/club & friends' }))
      .toBe(`/community/structure?tab=circles&circleId=${encodeURIComponent('sakura/club & friends')}`)
    expect(circleRoute!.resolve({ kind: 'circle', circleId: '' })).toBeNull()
    expect(circleRoute!.resolve({ kind: 'circle', circleId: '   ' })).toBeNull()
    expect(circleRoute!.resolve({ kind: 'account', uid: 1001 })).toBeNull()

    const articleRoute = manifest.entityRoutes?.find(r => r.kind === 'article')
    expect(articleRoute).toBeDefined()
    expect(articleRoute!.resolve({ kind: 'article', articleRef: 'cv10042' }))
      .toBe('/community/content?tab=articles&articleId=cv10042')
    expect(articleRoute!.resolve({ kind: 'article', articleRef: 'DA1abcdefghj' }))
      .toBe('/community/content?tab=articles&articleId=DA1abcdefghj')
    expect(articleRoute!.resolve({ kind: 'article', articleRef: '  cv88  ' }))
      .toBe('/community/content?tab=articles&articleId=cv88')
    expect(articleRoute!.resolve({ kind: 'article', articleRef: '   ' })).toBeNull()
    expect(articleRoute!.resolve({ kind: 'account', uid: 1001 })).toBeNull()

    expect(parseEntityQuickJump('cv10042')).toEqual({ kind: 'article', articleRef: 'cv10042' })
    expect(parseEntityQuickJump('CV88')).toEqual({ kind: 'article', articleRef: 'cv88' })
    expect(parseEntityQuickJump('cv0')).toBeNull()
    expect(parseEntityQuickJump('DA1abcdefghj')).toEqual({ kind: 'article', articleRef: 'DA1abcdefghj' })
    expect(parseEntityQuickJump('DA10OIlshort')).toBeNull()
  })
})

describe('@dokidoki/domain-community five-locale i18n parity & UI hygiene', () => {
  const LOCALES = ['en', 'zh-Hans', 'zh-Hant', 'ja', 'ko'] as const

  it('keeps identical community.* keys and identical {param} placeholders across all 5 locales', () => {
    const maps = Object.fromEntries(
      LOCALES.map((loc) => {
        const raw = JSON.parse(
          fs.readFileSync(path.join(DOMAIN_DIR, 'locales', `${loc}.json`), 'utf8'),
        ) as Record<string, unknown>
        return [loc, flattenKeys(raw)]
      }),
    ) as Record<(typeof LOCALES)[number], Record<string, string>>

    const enKeys = Object.keys(maps.en).toSorted()
    expect(enKeys.length).toBeGreaterThan(200)
    expect(enKeys.every(k => k.startsWith('community.'))).toBe(true)

    for (const loc of LOCALES) {
      const locKeys = Object.keys(maps[loc]).toSorted()
      expect(locKeys, `Locale key mismatch for ${loc}`).toEqual(enKeys)

      for (const key of enKeys) {
        expect(maps[loc][key]?.trim().length, `Empty value in ${loc}: ${key}`).toBeGreaterThan(0)
        expect(
          extractPlaceholders(maps[loc][key]!),
          `Placeholder mismatch in ${loc} for ${key}`,
        ).toEqual(extractPlaceholders(maps.en[key]!))
      }
    }
  })

  it('defines every referenced community.* key in locales/en.json and avoids forbidden markup', () => {
    const enJson = JSON.parse(
      fs.readFileSync(path.join(DOMAIN_DIR, 'locales', 'en.json'), 'utf8'),
    ) as Record<string, unknown>
    const enKeys = flattenKeys(enJson)

    const sourceFiles: string[] = []
    const walk = (dir: string) => {
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        if (entry.name === 'tests' || entry.name === 'locales' || entry.name === 'node_modules') continue
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) walk(full)
        else if (entry.name.endsWith('.vue') || entry.name.endsWith('.ts')) sourceFiles.push(full)
      }
    }
    walk(DOMAIN_DIR)

    const missing: string[] = []
    const forbiddenHits: string[] = []

    for (const file of sourceFiles) {
      const content = fs.readFileSync(file, 'utf8')
      const rel = path.relative(DOMAIN_DIR, file)

      for (const m of content.matchAll(/(?:t\(\s*|labelKey:\s*|titleKey:\s*|subtitleKey:\s*)['"](community\.[a-zA-Z0-9_.]+)['"]/g)) {
        const key = m[1]
        if (key && !(key in enKeys)) {
          missing.push(`${rel} -> ${key}`)
        }
      }

      if (rel.endsWith('.vue')) {
        if (/<md-/i.test(content)) forbiddenHits.push(`${rel}: raw <md-*> tag`)
        if (/<hr[\s/>]/i.test(content)) forbiddenHits.push(`${rel}: <hr> tag`)
        if (/border\s*:\s*1px\s+solid/i.test(content)) forbiddenHits.push(`${rel}: 1px solid border`)
      }
    }

    expect(missing).toEqual([])
    expect(forbiddenHits).toEqual([])
  })
})

describe('@dokidoki/domain-community 119-route admin API coverage', () => {
  it('wires all 119 backend admin endpoints with exact HTTP methods, paths, and payloads', async () => {
    expect(COMMUNITY_ADMIN_ENDPOINTS).toHaveLength(119)
    expect(new Set(COMMUNITY_ADMIN_ENDPOINTS).size).toBe(119)

    const { client, calls } = createMockClient()
    const api = createCommunityApi(client)

    // =========================================================================
    // Page 1: Content Governance (33)
    // =========================================================================
    // Moments (5)
    await api.listAdminMoments({ status: 'pending', page: 1, pageSize: 20 })
    await api.listPendingMoments({ page: 1, pageSize: 20 })
    await api.approveMoment('moment-1', { ageRating: 'all', youthPoolApproved: true })
    await api.rejectMoment('moment-1', { reason: 'off-topic' })
    await api.deleteMoment('moment-1')
    // Articles (7)
    await api.listAdminArticles({ status: 'all', page: 1, pageSize: 20 })
    await api.getAdminArticle('article-1')
    await api.listPendingArticles({ page: 1, pageSize: 20 })
    await api.getPendingArticle('article-1')
    await api.approveArticle('article-1', { youthPoolApproved: true })
    await api.rejectArticle('article-1', { reason: 'spam' })
    await api.deleteArticle('article-1')
    // Visual Works (4)
    await api.listAdminVisualWorks({ status: 'pending', kind: 'illustration', sensitivity: 'all_ages', page: 1, pageSize: 20 })
    await api.approveVisualWork('work-1', { ageRating: 'all', youthPoolApproved: false })
    await api.rejectVisualWork('work-1', { reason: 'uncredited artwork' })
    await api.deleteVisualWork('work-1')
    // Q&A Governance (5)
    await api.listAdminQaQuestions({ status: 'open', page: 1, pageSize: 20 })
    await api.deleteQaQuestion('question-1')
    await api.deleteQaAnswer('answer-1')
    await api.collapseAnswer('answer-1', { reason: 'low-effort' })
    await api.uncollapseAnswer('answer-1')
    // Wiki (6)
    await api.listAdminWikiProposals({ status: 'pending', page: 1, pageSize: 20 })
    await api.lockWikiEntry('sakura-entry', { reason: 'edit war' })
    await api.unlockWikiEntry('sakura-entry')
    await api.rollbackWikiEntry('sakura-entry', { targetRevision: 2, reason: 'revert vandalism' })
    await api.approveWikiProposal('proposal-1', { reviewNote: 'looks accurate', forceMerge: false })
    await api.rejectWikiProposal('proposal-1', { reviewNote: 'needs citation' })
    // Co-Create (6)
    await api.listAdminCocreatePolls({ page: 1, pageSize: 20 })
    await api.deleteAdminCocreatePoll('poll-1')
    await api.listAdminCocreateDebates({ page: 1, pageSize: 20 })
    await api.deleteAdminCocreateDebate('debate-1')
    await api.listAdminCocreateForms({ page: 1, pageSize: 20 })
    await api.deleteAdminCocreateForm('form-1')

    // =========================================================================
    // Page 2: Discovery, Circles & Structure (20)
    // =========================================================================
    // Discovery Partitions, Weekly Picks & Items Catalog (9)
    await api.createPartition({ slug: 'anime', titles: { en: 'Anime', 'zh-Hans': '动画' }, visible: true, ageRating: 'all' })
    await api.updatePartition('anime', { sortOrder: 10, visible: true })
    await api.deletePartition('anime')
    await api.createWeeklyPickIssue({ issueNumber: 12, title: 'Spring Picks', status: 'draft', items: [{ kind: 'video', targetId: 'vid-1' }] })
    await api.updateWeeklyPickIssue(12, { status: 'published' })
    await api.deleteWeeklyPickIssue(12)
    await api.listAdminDiscoveryItems({ kind: 'video', status: 'all', page: 1, pageSize: 20 })
    await api.upsertDiscoveryItem({ kind: 'video', targetId: 'vid-1', title: 'Sakura PV', partition: 'anime', ageRating: 'all', youthApproved: true })
    await api.deleteDiscoveryItem('video', 'vid-1')
    // Feed Groups (4)
    await api.listPendingFeedGroups({ page: 1, pageSize: 20 })
    await api.approveFeedGroup('group-1')
    await api.rejectFeedGroup('group-1', { clearCover: true, resetName: false, reason: 'nsfw cover' })
    await api.deleteFeedGroup('group-1')
    // Circles (5)
    await api.listAdminCircles({ status: 'all', page: 1, pageSize: 20 })
    await api.listPendingCircles({ page: 1, pageSize: 20 })
    await api.updateAdminCircle('circle-1', { status: 'frozen', reason: 'policy review' })
    await api.approveCircle('circle-1')
    await api.rejectCircle('circle-1', { reason: 'duplicate circle' })
    // Topics Hosts (2)
    await api.assignTopicHost('spring-festival', 42)
    await api.revokeTopicHost('spring-festival', 42)

    // =========================================================================
    // Page 3: Search, Translation & Broadcasts (15)
    // =========================================================================
    // Search Ops (10)
    await api.getSearchStats()
    await api.syncSearchSchema({ reindex: true, kind: 'video' })
    await api.listSearchSynonyms()
    await api.updateSearchSynonyms([{ groupId: 'g1', terms: ['anime', 'animation'], enabled: true }])
    await api.listAdminHotTerms(100)
    await api.updateSearchHotTerms([{ query: 'sakura', pinned: true, pinOrder: 1, boost: 1.5 }])
    await api.listAdminSearchDocuments({ kind: 'article', q: 'spring', page: 1, pageSize: 20 })
    await api.upsertSearchDocument({ id: 'doc-99', kind: 'article', title: 'Spring Guide', tags: ['spring'] })
    await api.reindexSearchDocument('article', 'doc-99')
    await api.deleteSearchDocument('article', 'doc-99')
    // Translation Cache (2)
    await api.getTranslationCacheStats()
    await api.purgeTranslationCache('expired')
    // System Notifications Broadcast (3)
    await api.listSystemNotifications({ page: 1, pageSize: 20 })
    await api.sendSystemNotification({ eventType: 'system_notice', title: 'Maintenance', summary: 'Planned window', broadcast: true })
    await api.recallSystemNotification('bcast-1')

    // =========================================================================
    // Page 4: Culture, Growth, Vanity & Playgrounds (37)
    // =========================================================================
    // Growth (10)
    await api.listQuizQuestions({ category: 'etiquette', active: true, page: 1, pageSize: 20 })
    await api.createQuizQuestion({ category: 'etiquette', prompt: 'Be kind?', options: ['Yes', 'No'], correctIndex: 0, difficulty: 'easy', active: true })
    await api.updateQuizQuestion('question-1', { difficulty: 'medium', active: true })
    await api.deleteQuizQuestion('question-1')
    await api.listTasks('daily')
    await api.createTask({ kind: 'daily', title: 'Watch 1 video', actionKey: 'video.watch', targetCount: 1, expReward: 20, coinReward: 1, active: true })
    await api.updateTask('task-1', { expReward: 25 })
    await api.deleteTask('task-1')
    await api.adjustUserExp(42, { delta: 100, reason: 'event bonus' })
    await api.generateAnnualReports(2025, { uid: 42 })
    // Reactions / Coins (2)
    await api.getAdminUserCoinWallet(42)
    await api.grantUserCoins(42, { amount: 50, reason: 'creator milestone' })
    // Vanity IDs (9)
    await api.listVanitySkipRules('uid')
    await api.replaceVanitySkipRules({ kind: 'uid', rules: [{ patternType: 'repeating', minDigits: 3, enabled: true }] })
    await api.listVanityVault({ kind: 'uid', status: 'available', tier: 'legendary', page: 1, pageSize: 20 })
    await api.createVanityVaultEntry({ kind: 'uid', number: 8888, status: 'reserved', tier: 'legendary', note: 'VIP' })
    await api.deleteVanityVaultEntry('entry-1')
    await api.listVanityVouchers({ status: 'active', page: 1, pageSize: 20 })
    await api.issueVanityVoucher({ targetUid: 8888, allowedTiers: ['legendary'], expiresInDays: 30 })
    await api.revokeVanityVoucher('VOUCH-1')
    await api.releaseVanityHandle('squatted')
    // Playgrounds (16)
    await api.listAdminAchievements()
    await api.createAchievement({ achievementId: 'early_adopter', title: 'Early Adopter', criteriaType: 'manual', enabled: true })
    await api.updateAchievement('early_adopter', { description: 'Founding creator', enabled: true })
    await api.deleteAchievement('early_adopter')
    await api.grantUserAchievement(42, 'early_adopter', { reason: 'founding contributor' })
    await api.listAdminRaffles({ status: 'open', page: 1, pageSize: 20 })
    await api.listAdminTimeCapsules({ visibility: 'public', page: 1, pageSize: 20 })
    await api.deleteAdminTimeCapsule('cap-1')
    await api.listAirdrops()
    await api.createAirdrop({ title: 'Spring Drop', passphrase: 'sakura-2026', rewardType: 'coins', rewardRef: '50', totalQuota: 100, startAt: 1700000000000, endAt: 1700086400000 })
    await api.updateAirdrop('airdrop-1', { enabled: false })
    await api.deleteAirdrop('airdrop-1')
    await api.listFestivalThemes()
    await api.createFestivalTheme({ themeId: 'sakura-2026', name: 'Sakura Week', accentColor: '#FF6699', priority: 10, startAt: 1700000000000, endAt: 1700604800000, enabled: true })
    await api.updateFestivalTheme('sakura-2026', { killSwitch: false })
    await api.deleteFestivalTheme('sakura-2026')

    // =========================================================================
    // Page 5: Open Platform & Federation (14)
    // =========================================================================
    // Open Platform Bots, Webhooks & Feeds (9)
    await api.listAdminBots()
    await api.createAdminBot({ handle: 'helper_bot', name: 'Helper', allowedCommands: ['ping', 'help'], active: true })
    await api.updateAdminBot('bot-1', { active: false, rotateSecret: true })
    await api.deleteAdminBot('bot-1')
    await api.listAdminWebhooks({ ownerType: 'all', page: 1, pageSize: 20 })
    await api.patchAdminWebhook('wh-1', { enabled: false })
    await api.listAdminFeedItems({ scope: 'circle', page: 1, pageSize: 20 })
    await api.seedFeedItem({ scope: 'circle', scopeRef: 'circle-1', title: 'Weekly Digest', linkPath: '/circles/circle-1' })
    await api.deleteAdminFeedItem('item-1')
    // ActivityPub Federation Domains & Actors (5)
    await api.listFederationDomains()
    await api.upsertFederationDomain('mastodon.social', { action: 'allow', reason: 'trusted peer' })
    await api.deleteFederationDomain('mastodon.social')
    await api.listAdminFederationActors({ enabled: true, page: 1, pageSize: 20 })
    await api.disableAdminFederationActor('alice')

    expect(calls).toHaveLength(119)
    expect(calls.map(normalizeRoute)).toEqual([...COMMUNITY_ADMIN_ENDPOINTS])

    // Spot-check critical query & body formatting
    expect(calls[12]?.query).toMatchObject({ status: 'pending', kind: 'illustration', sensitivity: 'all_ages' })
    expect(calls[14]?.body).toEqual({ reason: 'uncredited artwork' })
    expect(calls.find(c => c.path === '/api/v1/admin/search/synonyms' && c.method === 'PUT')?.body).toEqual({
      groups: [{ groupId: 'g1', terms: ['anime', 'animation'], enabled: true }],
    })
    expect(calls.find(c => c.path === '/api/v1/admin/search/hot-terms' && c.method === 'PUT')?.body).toEqual({
      items: [{ query: 'sakura', pinned: true, pinOrder: 1, boost: 1.5 }],
    })
    expect(calls.find(c => c.path === '/api/v1/admin/translate/cache')?.query).toEqual({ scope: 'expired' })
    expect(calls.find(c => c.path === '/api/v1/admin/quizzes/questions' && c.method === 'GET')?.query).toMatchObject({
      category: 'etiquette',
      active: 'true',
    })
    expect(calls.find(c => c.path === '/api/v1/admin/federation/domains/mastodon.social' && c.method === 'PUT')?.body).toEqual({
      action: 'allow',
      reason: 'trusted peer',
    })
  })

  it('parses CSV inputs and converts local datetime values cleanly', () => {
    expect(parseCsvStrings(' anime, music , , anime, art ')).toEqual(['anime', 'music', 'art'])
    expect(parseCsvPositiveInts('100, -5, abc, 42, 42, 0, 7')).toEqual([100, 42, 7])

    const sampleMs = localDateTimeInputToMs('2026-04-15T09:30')
    expect(sampleMs).toBeTypeOf('number')
    expect(msToLocalDateTimeInput(sampleMs)).toBe('2026-04-15T09:30')
    expect(localDateTimeInputToMs('')).toBeUndefined()
    expect(msToLocalDateTimeInput(undefined)).toBe('')
  })

  it('supports venue/risk filters, article revision diffs, and circle autonomous mod-log queries', async () => {
    const { client, calls } = createMockClient()
    const api = createCommunityApi(client)

    await api.listAdminArticles({
      status: 'published',
      venue: 'circle',
      circleId: 'circle-1',
      flagged: true,
      hasAttachments: true,
      tag: 'latex',
      q: 'cv10042',
      page: 1,
      pageSize: 20,
    })
    await api.listArticleRevisions('article-1', { page: 1, pageSize: 10 })
    await api.diffArticleRevisions('article-1', 1, 2)
    await api.listCircleModLogs('circle-1', { page: 1, pageSize: 10 })

    expect(calls[0]).toMatchObject({
      kind: 'requestList',
      method: 'GET',
      path: '/api/v1/admin/articles',
      query: {
        status: 'published',
        venue: 'circle',
        circleId: 'circle-1',
        flagged: 'true',
        hasAttachments: 'true',
        tag: 'latex',
        q: 'cv10042',
      },
    })
    expect(calls[1]).toMatchObject({
      kind: 'requestList',
      method: 'GET',
      path: '/api/v1/articles/article-1/revisions',
    })
    expect(calls[2]).toMatchObject({
      kind: 'requestData',
      method: 'GET',
      path: '/api/v1/articles/article-1/revisions/1/diff/2',
    })
    expect(calls[3]).toMatchObject({
      kind: 'requestList',
      method: 'GET',
      path: '/api/v1/circles/circle-1/mod-logs',
    })
  })
})
