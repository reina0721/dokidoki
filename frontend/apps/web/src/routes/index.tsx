import {
  CommunityAppShell,
  useAppShell,
  type ShellNavDestinationId,
  type ShellStageMode,
} from '@dokidoki/app-shell'
import {
  AnimatedStateIcon,
  Avatar,
  Bookmark,
  Button,
  COVER_SCENE_ACCENT_HEX,
  CollapsibleRegion,
  ContextMenu,
  CoverAtmosphereScope,
  CoverSceneArt,
  DropdownMenu,
  EmptyState,
  Film,
  FluidCollection,
  FluidItem,
  Gamepad2,
  Grid,
  HoldButton,
  HoverCard,
  ImageIcon,
  InlineAlert,
  Layers,
  LayoutGrid,
  LayoutList,
  Link2,
  MessageCircle,
  MoreHorizontal,
  Music,
  Pagination,
  Palette,
  PenTool,
  Play,
  RefreshCw,
  RollingNumber,
  SectionHeader,
  Segmented,
  ShadingIcon,
  SoftIconButton,
  SortControl,
  Sparkles,
  StageTransition,
  TabBar,
  ThumbCard,
  ThumbCardCreatorAction,
  Trash2,
  Tv,
  Upload,
  User,
  parseMarkdownToBlocks,
  runFluidTransition,
  useOptimisticToggle,
  type CoverSceneId,
  type MenuEntry,
  type SortDirection,
  type StageMotionDirection,
  type TabBarItem,
  type ThumbCardGenre,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import {
  CREATED_ARTICLES_STORAGE_KEY,
  CommunityFeedHub,
  type SeedArticleBundle,
} from '@dokidoki/domain-articles'
import {
  CircleQuickPostDrawer,
  CirclesDirectoryStage,
  type QuickPostCreatedItem,
} from '@dokidoki/domain-circles'
import type { TranslationKey } from '@dokidoki/i18n'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'

type CategoryId =
  | 'recommended'
  | 'anime'
  | 'music'
  | 'otomad'
  | 'illustration'
  | 'tech'
  | 'game'
  | 'design'

type FeedSortId = 'hot' | 'newest' | 'favorites'

interface HomeSearchState {
  readonly stage?: ShellStageMode
  readonly tab?: ShellNavDestinationId
  readonly cat?: CategoryId
  readonly q?: string
  readonly sort?: FeedSortId
  readonly order?: SortDirection
  readonly view?: ThumbCardLayout
}

const VALID_NAV_TABS = new Set<ShellNavDestinationId>([
  'discover',
  'following',
  'partitions',
  'library',
  'studio',
])
const VALID_CATEGORIES = new Set<CategoryId>([
  'recommended',
  'anime',
  'music',
  'otomad',
  'illustration',
  'tech',
  'game',
  'design',
])
const VALID_SORTS = new Set<FeedSortId>(['hot', 'newest', 'favorites'])
const VALID_VIEWS = new Set<ThumbCardLayout>(['grid', 'list', 'tile'])

function validateHomeSearch(raw: Record<string, unknown>): HomeSearchState {
  const out: {
    stage?: ShellStageMode
    tab?: ShellNavDestinationId
    cat?: CategoryId
    q?: string
    sort?: FeedSortId
    order?: SortDirection
    view?: ThumbCardLayout
  } = {}

  if (raw.stage === 'community') {
    out.stage = 'community'
  }
  if (typeof raw.tab === 'string' && VALID_NAV_TABS.has(raw.tab as ShellNavDestinationId)) {
    if (raw.tab !== 'discover') out.tab = raw.tab as ShellNavDestinationId
  }
  if (typeof raw.cat === 'string' && VALID_CATEGORIES.has(raw.cat as CategoryId)) {
    if (raw.cat !== 'recommended') out.cat = raw.cat as CategoryId
  }
  if (typeof raw.q === 'string' && raw.q.trim().length > 0) {
    out.q = raw.q.trim()
  }
  if (typeof raw.sort === 'string' && VALID_SORTS.has(raw.sort as FeedSortId)) {
    if (raw.sort !== 'hot') out.sort = raw.sort as FeedSortId
  }
  if (raw.order === 'asc') {
    out.order = 'asc'
  }
  if (typeof raw.view === 'string' && VALID_VIEWS.has(raw.view as ThumbCardLayout)) {
    if (raw.view !== 'grid') out.view = raw.view as ThumbCardLayout
  }
  return out
}

export const Route = createFileRoute('/')({
  validateSearch: validateHomeSearch,
  component: CommunityHomeStage,
})

interface CategorySpec {
  readonly id: CategoryId
  readonly labelKey: TranslationKey
  readonly icon: ReactNode
}

const CATEGORIES: readonly CategorySpec[] = [
  { id: 'recommended', labelKey: 'category.recommended', icon: <Sparkles size={15} /> },
  { id: 'anime', labelKey: 'category.anime', icon: <Tv size={15} /> },
  { id: 'music', labelKey: 'category.music', icon: <Music size={15} /> },
  { id: 'otomad', labelKey: 'category.otomad', icon: <Film size={15} /> },
  { id: 'illustration', labelKey: 'category.illustration', icon: <ImageIcon size={15} /> },
  { id: 'tech', labelKey: 'category.tech', icon: <Layers size={15} /> },
  { id: 'game', labelKey: 'category.game', icon: <Gamepad2 size={15} /> },
  { id: 'design', labelKey: 'category.design', icon: <PenTool size={15} /> },
]

interface CommunityWorkItem {
  readonly id: string
  readonly title: string
  readonly synopsis: string
  readonly creator: string
  readonly creatorSeed: 'pink' | 'blue' | 'purple' | 'green' | 'amber'
  readonly viewsText: string
  readonly hotScore: number
  readonly publishedRank: number
  readonly favoritesScore: number
  readonly genre: ThumbCardGenre
  readonly duration?: string
  readonly pageCount?: number
  readonly readTimeText?: string
  readonly audioSpecText?: string
  readonly resumeProgress?: number
  readonly category: Exclude<CategoryId, 'recommended'>
  readonly badgeKey: TranslationKey
  readonly tags: readonly string[]
  readonly scene: CoverSceneId
  readonly followingOnly?: boolean
}

const COMMUNITY_WORKS: readonly CommunityWorkItem[] = [
  {
    id: 'sakura-express',
    title: '【手书动画】春风穿过海边高架线时的第十七封信',
    synopsis: '全片 142 张水彩原画扫描合成，记录列车驶过海湾樱花雨时的午后光影。',
    creator: '星野绘梨香',
    creatorSeed: 'pink',
    viewsText: '12.8万',
    hotScore: 95,
    publishedRank: 8,
    favoritesScore: 92,
    genre: 'video',
    duration: '04:18',
    resumeProgress: 0.62,
    category: 'anime',
    badgeKey: 'category.anime',
    tags: ['手书动画', '水彩风物', '4K'],
    scene: 'sakura-train',
  },
  {
    id: 'starlight-vocal',
    title: '【原创曲】夜色星轨与不眠合成器 · Starlight Reverie',
    synopsis: '双合成器琶音与清透人声叠录，附工程干声分轨与歌词时间轴。',
    creator: 'AoiSynth',
    creatorSeed: 'blue',
    viewsText: '8.4万',
    hotScore: 88,
    publishedRank: 10,
    favoritesScore: 90,
    genre: 'audio',
    audioSpecText: 'Lossless · 03:52',
    category: 'music',
    badgeKey: 'category.music',
    tags: ['原创编曲', 'Synthpop'],
    scene: 'starlight-live',
  },
  {
    id: 'sky-atelier',
    title: '用透明水彩与数字厚涂重绘盛夏积雨云的通透光感',
    synopsis: '拆解草坡冷暖补色过渡与积雨云边缘明度留白笔刷设置。',
    creator: '白羽插画铺',
    creatorSeed: 'green',
    viewsText: '6.1万',
    hotScore: 81,
    publishedRank: 7,
    favoritesScore: 96,
    genre: 'illustration',
    pageCount: 18,
    category: 'illustration',
    badgeKey: 'category.illustration',
    tags: ['透明水彩', '色彩过程'],
    scene: 'atelier-clouds',
  },
  {
    id: 'neon-otomad',
    title: '【音MAD】雨夜便利店霓虹节拍同步率 120%',
    synopsis: '采样雨滴、自动门铃与复古冰柜嗡鸣构筑高帧率视听切分节奏。',
    creator: '律动观测站',
    creatorSeed: 'purple',
    viewsText: '19.3万',
    hotScore: 99,
    publishedRank: 6,
    favoritesScore: 89,
    genre: 'video',
    duration: '02:34',
    category: 'otomad',
    badgeKey: 'category.otomad',
    tags: ['音MAD', '60fps'],
    scene: 'cyber-rain',
  },
  {
    id: 'lighthouse-diary',
    title: '夏岛灯塔巡礼：用 4K 胶片色调记录海风与白帆',
    synopsis: '海岸步道实景收音配合柔和胶片色调映射与航线考据。',
    creator: '凪砂映像',
    creatorSeed: 'amber',
    viewsText: '5.7万',
    hotScore: 76,
    publishedRank: 9,
    favoritesScore: 84,
    genre: 'video',
    duration: '07:45',
    category: 'anime',
    badgeKey: 'category.anime',
    tags: ['圣地巡礼', '4K胶片'],
    scene: 'summer-sea',
  },
  {
    id: 'matcha-sketchbook',
    title: '周末午后速写本翻页：角色表情与光影色彩练习册',
    synopsis: '收录 24 页茶寮日常角色神态速写与纸纹扫描调色经验。',
    creator: '木槿茶寮',
    creatorSeed: 'green',
    viewsText: '4.9万',
    hotScore: 73,
    publishedRank: 5,
    favoritesScore: 91,
    genre: 'illustration',
    pageCount: 24,
    category: 'illustration',
    badgeKey: 'category.illustration',
    tags: ['速写本', '角色设计'],
    scene: 'cafe-sketch',
  },
  {
    id: 'chiptune-odyssey',
    title: '8-Bit 星际漫游独立音游开发日志与谱面手感调校',
    synopsis: '围绕音频缓冲偏移校准与按键打击反馈曲线的实战复盘。',
    creator: 'Pixel Harbor',
    creatorSeed: 'blue',
    viewsText: '7.2万',
    hotScore: 83,
    publishedRank: 4,
    favoritesScore: 86,
    genre: 'video',
    duration: '14:08',
    category: 'game',
    badgeKey: 'category.game',
    tags: ['独立音游', '开发日志'],
    scene: 'chiptune-night',
  },
  {
    id: 'motion-typography',
    title: '动态图形与二次元片头字卡排版节奏拆解',
    synopsis: '逐帧分析日系动画 OP 标题字距呼吸感与镜头惯性衔接。',
    creator: '澄空视觉组',
    creatorSeed: 'purple',
    viewsText: '9.6万',
    hotScore: 89,
    publishedRank: 3,
    favoritesScore: 94,
    genre: 'article',
    readTimeText: '6 分钟阅读',
    category: 'design',
    badgeKey: 'category.design',
    tags: ['动态设计', '片头排版'],
    scene: 'kinetic-poster',
  },
  {
    id: 'shader-water-study',
    title: '实时渲染笔记：在浏览器里复刻清透水面折射与柔和焦散',
    synopsis: '轻量着色器复刻浅滩阳光焦散与通透水波折射细节。',
    creator: 'KiraLab',
    creatorSeed: 'blue',
    viewsText: '6.8万',
    hotScore: 80,
    publishedRank: 2,
    favoritesScore: 88,
    genre: 'article',
    readTimeText: '8 分钟阅读',
    category: 'tech',
    badgeKey: 'category.tech',
    tags: ['图形渲染', '着色器'],
    scene: 'summer-sea',
    followingOnly: true,
  },
  {
    id: 'acoustic-encore',
    title: '深夜木吉他不插电翻唱：放学后的天台微风',
    synopsis: '双麦克风立体声拾音记录夜晚微风与指弹泛音细节。',
    creator: '眠羊乐团',
    creatorSeed: 'amber',
    viewsText: '11.1万',
    hotScore: 91,
    publishedRank: 1,
    favoritesScore: 93,
    genre: 'audio',
    audioSpecText: '24bit · 04:06',
    category: 'music',
    badgeKey: 'category.music',
    tags: ['不插电', '指弹翻唱'],
    scene: 'sakura-train',
    followingOnly: true,
  },
]

function OptimisticWatchLaterButton({
  workId,
  saved,
  authenticated,
  addLabel,
  removeLabel,
  onRequireLogin,
  onCommitToggle,
}: {
  readonly workId: string
  readonly saved: boolean
  readonly authenticated: boolean
  readonly addLabel: string
  readonly removeLabel: string
  readonly onRequireLogin: () => void
  readonly onCommitToggle: (next: boolean) => void
}) {
  const toggleState = useOptimisticToggle({
    value: saved,
    onCommit: next => {
      onCommitToggle(next)
    },
  })

  return (
    <SoftIconButton
      size="sm"
      active={toggleState.active}
      label={toggleState.active ? removeLabel : addLabel}
      data-testid={`bookmark-btn-${workId}`}
      onClick={() => {
        if (!authenticated) {
          onRequireLogin()
          return
        }
        toggleState.toggle()
      }}
    >
      <AnimatedStateIcon kind="bookmark" active={toggleState.active} size={15} />
    </SoftIconButton>
  )
}

const NAV_ORDER: readonly ShellNavDestinationId[] = [
  'discover',
  'following',
  'partitions',
  'library',
  'studio',
]

function rotateBatch<T>(items: readonly T[], cycle: number): T[] {
  if (items.length <= 1 || cycle === 0) return [...items]
  const offset = ((cycle * 3) % items.length + items.length) % items.length
  return [...items.slice(offset), ...items.slice(0, offset)]
}

function CommunityHomeStage() {
  const {
    ports,
    t,
    isDark,
    effectiveSeedHex,
    session,
    browsingPrefs,
    setStageMode,
    requireAuthThen,
    pushToast,
    showAlert,
    openSettingsCenter,
  } = useAppShell()
  const router = useRouter()
  const urlSearch = Route.useSearch()
  const navigate = Route.useNavigate()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })

  const initialStage: Required<HomeSearchState> = {
    stage: urlSearch.stage ?? 'media',
    tab: urlSearch.tab ?? 'discover',
    cat: urlSearch.cat ?? 'recommended',
    q: urlSearch.q ?? '',
    sort: urlSearch.sort ?? 'hot',
    order: urlSearch.order ?? 'desc',
    view: urlSearch.view ?? 'grid',
  }
  const [localState, setLocalState] = useState<Required<HomeSearchState>>(() => initialStage)
  const intendedSearchRef = useRef<Required<HomeSearchState>>(initialStage)
  const navEpochRef = useRef(0)
  const navPendingRef = useRef(false)
  const [searchInput, setSearchInput] = useState(() => urlSearch.q ?? '')
  const [stageDirection, setStageDirection] = useState<StageMotionDirection>('forward')
  const [feedCycle, setFeedCycle] = useState(0)
  const [discoverPage, setDiscoverPage] = useState(1)
  const [spotlightCheered, setSpotlightCheered] = useState(false)
  const [spotlightCheers, setSpotlightCheers] = useState(1284)
  const [watchLaterIds, setWatchLaterIds] = useState<readonly string[]>(['sakura-express'])
  const [quickPostOpen, setQuickPostOpen] = useState(false)
  const [quickPostCircleSlug, setQuickPostCircleSlug] = useState<string | undefined>(undefined)
  const [extraQuickArticles, setExtraQuickArticles] = useState<readonly SeedArticleBundle[]>([])

  useEffect(() => {
    if (!browsingPrefs.syncUrlSearch || navPendingRef.current) return
    const synced: Required<HomeSearchState> = {
      stage: urlSearch.stage ?? 'media',
      tab: urlSearch.tab ?? 'discover',
      cat: urlSearch.cat ?? 'recommended',
      q: urlSearch.q ?? '',
      sort: urlSearch.sort ?? 'hot',
      order: urlSearch.order ?? 'desc',
      view: urlSearch.view ?? 'grid',
    }
    intendedSearchRef.current = synced
    setLocalState(synced)
    setSearchInput(urlSearch.q ?? '')
  }, [
    browsingPrefs.syncUrlSearch,
    urlSearch.cat,
    urlSearch.order,
    urlSearch.q,
    urlSearch.sort,
    urlSearch.stage,
    urlSearch.tab,
    urlSearch.view,
  ])

  const activeStage = localState.stage
  const activeNav = localState.tab
  const activeCategory = localState.cat
  const appliedQuery = localState.q
  const sortBy = localState.sort
  const sortOrder = localState.order
  const viewMode = localState.view

  // Never call router navigate() inside a React setState updater (avoids cross-component render updates);
  // accumulate monotonic pending search state in `intendedSearchRef` so rapid multi-param clicks
  // (e.g. view -> category -> search) never drop parameters while an earlier async navigation is in flight.
  const commitStageState = useCallback(
    (patch: Partial<Required<HomeSearchState>>, replaceHistory = false) => {
      const merged: Required<HomeSearchState> = { ...intendedSearchRef.current, ...patch }
      intendedSearchRef.current = merged
      setLocalState(merged)
      if (browsingPrefs.syncUrlSearch) {
        const epoch = ++navEpochRef.current
        navPendingRef.current = true
        void Promise.resolve(
          navigate({
            to: '/',
            search: validateHomeSearch(merged),
            replace: replaceHistory,
          }),
        ).finally(() => {
          if (navEpochRef.current === epoch) {
            navPendingRef.current = false
          }
        })
      }
    },
    [browsingPrefs.syncUrlSearch, navigate],
  )

  const handleStageModeSwitch = useCallback(
    (nextStage: ShellStageMode) => {
      if (nextStage === activeStage) return
      setStageMode(nextStage)
      setStageDirection(nextStage === 'community' ? 'forward' : 'backward')
      commitStageState({ stage: nextStage })
    },
    [activeStage, commitStageState, setStageMode],
  )

  const handleSelectNav = useCallback(
    (nextNav: ShellNavDestinationId) => {
      if (nextNav === activeNav) return
      const prevIdx = NAV_ORDER.indexOf(activeNav)
      const nextIdx = NAV_ORDER.indexOf(nextNav)
      setStageDirection(nextIdx >= prevIdx ? 'forward' : 'backward')
      commitStageState({ tab: nextNav })
    },
    [activeNav, commitStageState],
  )

  const handleSelectCategory = useCallback(
    (nextCategory: CategoryId) => {
      if (nextCategory === activeCategory && activeNav === 'discover') return
      const prevIdx = CATEGORIES.findIndex(c => c.id === activeCategory)
      const nextIdx = CATEGORIES.findIndex(c => c.id === nextCategory)
      setStageDirection(nextIdx >= prevIdx ? 'forward' : 'backward')
      setDiscoverPage(1)
      commitStageState({ cat: nextCategory, tab: 'discover' })
    },
    [activeCategory, activeNav, commitStageState],
  )

  const handleSelectDiscoverPage = useCallback(
    (nextPage: number) => {
      setStageDirection(nextPage >= discoverPage ? 'forward' : 'backward')
      setDiscoverPage(nextPage)
    },
    [discoverPage],
  )

  const handleToggleSpotlightCheer = useCallback(() => {
    setSpotlightCheered(prev => {
      const next = !prev
      setSpotlightCheers(count => (next ? count + 1 : Math.max(0, count - 1)))
      return next
    })
  }, [])

  const handleRefreshFeed = useCallback(async () => {
    await new Promise<void>(resolve => {
      setTimeout(resolve, 240)
    })
    setStageDirection('refresh')
    setFeedCycle(prev => prev + 1)
    pushToast(t('home.feedRefreshed'), 'info')
  }, [pushToast, t])

  const toggleWatchLater = useCallback(
    (work: CommunityWorkItem) => {
      const exists = watchLaterIds.includes(work.id)
      runFluidTransition(() => {
        if (exists) {
          setWatchLaterIds(prev => prev.filter(id => id !== work.id))
        } else {
          setWatchLaterIds(prev => (prev.includes(work.id) ? prev : [work.id, ...prev]))
        }
      }, 'dkf-fluid-mutate')
      if (exists) {
        pushToast(t('home.removedFromWatchLater', { title: work.title }), 'info')
      } else {
        pushToast(t('home.addedToWatchLater', { title: work.title }), 'success')
      }
    },
    [pushToast, t, watchLaterIds],
  )

  const handleCreateStudioDraft = useCallback(async () => {
    await new Promise<void>(resolve => {
      setTimeout(resolve, 220)
    })
    await ports.storage.setJSON('studio:draft:latest', {
      updatedAt: Date.now(),
      status: 'draft',
    })
    pushToast(t('home.draftCreated'), 'success')
  }, [ports.storage, pushToast, t])

  const handleQuickPostCreated = useCallback(
    async (created: QuickPostCreatedItem) => {
      const publicCode = `cv${created.articleNo}`
      const blocks = parseMarkdownToBlocks(created.body)
      const bundle: SeedArticleBundle = {
        articleId: created.postId,
        articleNo: created.articleNo,
        shortCode: created.shortCode,
        publicCode,
        title: created.title,
        summary: created.body.slice(0, 160),
        scene: 'chiptune-night',
        circle: {
          circleId: created.circleId,
          slug: created.circleSlug,
          name: created.circleName,
          flairId: created.flairId ?? '',
          flairName: created.flairName ?? '',
          joinMode: 'open',
          circleOnly: created.circleOnly,
          templateValues: { ...created.templateValues },
        },
        author: {
          uid: 9001,
          nickname: created.authorName,
          seed: 'pink',
        },
        collaborators: [],
        tags: created.flairName ? [created.flairName] : ['圈内讨论'],
        wordCount: Math.max(80, created.body.length),
        readingMinutes: Math.max(1, Math.ceil(created.body.length / 380)),
        pinned: false,
        essence: false,
        hasMath: created.body.includes('$'),
        hasCode: created.body.includes('```'),
        visibility: 'public',
        currentRevision: 1,
        workingDraftVersion: 1,
        hasUnpublishedDraft: false,
        replyCount: 0,
        annotationCount: 0,
        likeCount: 1,
        favoriteCount: 0,
        viewCount: 1,
        hotScore: 85,
        lastRepliedAt: '2026-04-15 12:30',
        publishedAt: '2026-04-15 12:30',
        toc: [],
        blocks,
        attachments: [],
        embeddedCards: [],
        revisions: [],
        comments: [],
        annotations: [],
      }
      setExtraQuickArticles(prev => [bundle, ...prev])
      const prevSaved =
        (await ports.storage.getJSON<readonly SeedArticleBundle[]>(CREATED_ARTICLES_STORAGE_KEY)) ??
        []
      await ports.storage.setJSON(CREATED_ARTICLES_STORAGE_KEY, [bundle, ...prevSaved])
    },
    [ports.storage],
  )

  const tabItems = useMemo<readonly TabBarItem<CategoryId>[]>(
    () =>
      CATEGORIES.map(cat => ({
        id: cat.id,
        label: t(cat.labelKey),
      })),
    [t],
  )

  const sortWorks = useCallback(
    (list: readonly CommunityWorkItem[]): CommunityWorkItem[] => {
      if (sortBy === 'hot' && sortOrder === 'desc') {
        return [...list]
      }
      const sign = sortOrder === 'desc' ? -1 : 1
      return [...list].sort((a, b) => {
        const va =
          sortBy === 'newest'
            ? a.publishedRank
            : sortBy === 'favorites'
              ? a.favoritesScore
              : a.hotScore
        const vb =
          sortBy === 'newest'
            ? b.publishedRank
            : sortBy === 'favorites'
              ? b.favoritesScore
              : b.hotScore
        return (va - vb) * sign
      })
    },
    [sortBy, sortOrder],
  )

  const discoverWorks = useMemo(() => {
    const base = COMMUNITY_WORKS.filter(item => !item.followingOnly)
    const byCategory =
      activeCategory === 'recommended'
        ? base
        : COMMUNITY_WORKS.filter(item => item.category === activeCategory)
    const seenIds = new Set(byCategory.map(item => item.id))
    const pool =
      byCategory.length >= 2
        ? byCategory
        : [...byCategory, ...base.filter(item => !seenIds.has(item.id)).slice(0, 4)]
    const rotated = rotateBatch(pool, feedCycle + (discoverPage - 1))
    const sorted = sortWorks(rotated)
    if (!appliedQuery) return sorted
    const needle = appliedQuery.toLowerCase()
    return sorted.filter(
      item =>
        item.title.toLowerCase().includes(needle) ||
        item.creator.toLowerCase().includes(needle) ||
        item.tags.some(tag => tag.toLowerCase().includes(needle)),
    )
  }, [activeCategory, appliedQuery, discoverPage, feedCycle, sortWorks])

  const followingWorks = useMemo(
    () => sortWorks(rotateBatch(COMMUNITY_WORKS.slice(0, 6), feedCycle)),
    [feedCycle, sortWorks],
  )

  const savedWorks = useMemo(
    () => COMMUNITY_WORKS.filter(item => watchLaterIds.includes(item.id)),
    [watchLaterIds],
  )

  const buildCardMenuItems = (work: CommunityWorkItem, saved: boolean): readonly MenuEntry[] => [
    {
      id: 'save',
      label: saved ? t('home.watchLaterRemove') : t('home.watchLaterAdd'),
      icon: <Bookmark size={14} />,
      onSelect: () =>
        requireAuthThen(t('home.watchLaterAdd'), () => {
          toggleWatchLater(work)
        }),
    },
    {
      id: 'copy-link',
      label: t('home.copyWorkLink'),
      icon: <Link2 size={14} />,
      onSelect: () => {
        void navigator.clipboard?.writeText?.(`https://dokidoki.moe/v/${work.id}`).catch(() => {})
        pushToast(`${t('common.copied')}: https://dokidoki.moe/v/${work.id}`, 'success')
      },
    },
    {
      id: 'creator-filter',
      label: `${t('home.openCreatorSpace')} · @${work.creator}`,
      icon: <User size={14} />,
      onSelect: () => {
        setSearchInput(work.creator)
        commitStageState({ q: work.creator, tab: 'discover' })
      },
    },
  ]

  const renderWorkCard = (work: CommunityWorkItem, index: number) => {
    const saved = watchLaterIds.includes(work.id)
    const menuItems = buildCardMenuItems(work, saved)

    const creatorBadge = (
      <HoverCard
        trigger={
          <ThumbCardCreatorAction
            testId={`work-creator-${work.id}`}
            onClick={() => {
              setSearchInput(work.creator)
              commitStageState({ q: work.creator, tab: 'discover' })
            }}
          >
            <Avatar size="xs" fallback={work.creator.slice(0, 1)} illustrationSeed={work.creatorSeed} />
            <span style={{ overflow: 'clip', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {work.creator}
            </span>
          </ThumbCardCreatorAction>
        }
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
            <Avatar
              size="md"
              fallback={work.creator.slice(0, 1)}
              illustrationSeed={work.creatorSeed}
              verified
            />
            <div style={{ minWidth: 0 }}>
              <div style={{ fontSize: '14px', fontWeight: 750, color: 'var(--dkf-text-1)' }}>
                {work.creator}
              </div>
              <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                {t(work.badgeKey)} · {work.viewsText}
              </div>
            </div>
          </div>
          <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)', lineHeight: 1.5 }}>
            {work.synopsis}
          </div>
          <Button
            size="sm"
            variant="secondary"
            shape="capsule"
            onClick={() => {
              setSearchInput(work.creator)
              commitStageState({ q: work.creator, tab: 'discover' })
            }}
          >
            {t('home.openCreatorSpace')}
          </Button>
        </div>
      </HoverCard>
    )

    return (
      <FluidItem key={work.id} itemKey={work.id} index={index}>
        <ContextMenu items={menuItems} testId={`work-ctx-${work.id}`}>
          <ThumbCard
            layout={viewMode}
            genre={work.genre}
            data-testid={`work-card-${work.id}`}
            cover={<CoverSceneArt scene={work.scene} />}
            title={work.title}
            description={work.synopsis}
            tags={work.tags}
            creator={work.creator}
            creatorNode={creatorBadge}
            viewsText={work.viewsText}
            duration={work.duration}
            pageCount={work.pageCount}
            readTimeText={work.readTimeText}
            audioSpecText={work.audioSpecText}
            resumeProgress={work.resumeProgress}
            badge={t(work.badgeKey)}
            onClick={() => {
              void showAlert({
                severity: 'info',
                title: t('alert.defaultTitle'),
                description: t('alert.workPreviewNote', {
                  title: work.title,
                  creator: work.creator,
                }),
                acknowledgeLabel: t('alert.acknowledge'),
              })
            }}
            footerAction={
              <DropdownMenu
                align="end"
                items={menuItems}
                testId={`work-menu-${work.id}`}
                trigger={
                  <SoftIconButton
                    size="xs"
                    label={t('common.moreActions')}
                  >
                    <MoreHorizontal size={15} />
                  </SoftIconButton>
                }
              />
            }
            topRightAction={
              <OptimisticWatchLaterButton
                workId={work.id}
                saved={saved}
                authenticated={session.authenticated}
                addLabel={t('home.watchLaterAdd')}
                removeLabel={t('home.watchLaterRemove')}
                onRequireLogin={() =>
                  requireAuthThen(t('home.watchLaterAdd'), () => {
                    toggleWatchLater(work)
                  })
                }
                onCommitToggle={() => {
                  toggleWatchLater(work)
                }}
              />
            }
          />
        </ContextMenu>
      </FluidItem>
    )
  }

  const viewAndSortControls = (
    <>
      <SortControl<FeedSortId>
        size="sm"
        sortBy={sortBy}
        sortOrder={sortOrder}
        testId="stage-sort-control"
        onSortChange={(nextSort, nextOrder) => {
          runFluidTransition(() => {
            commitStageState({ sort: nextSort, order: nextOrder }, true)
          }, 'dkf-fluid-reorder')
        }}
        options={[
          { id: 'hot', label: t('home.sortHot') },
          { id: 'newest', label: t('home.sortNewest') },
          { id: 'favorites', label: t('home.sortFavorites') },
        ]}
      />
      <Segmented<ThumbCardLayout>
        size="sm"
        ariaLabel="Card view layout"
        value={viewMode}
        onValueChange={nextView => {
          runFluidTransition(() => {
            commitStageState({ view: nextView }, true)
          }, 'dkf-fluid-layout')
        }}
        testId="stage-view-segmented"
        options={[
          { id: 'list', label: t('home.viewList'), icon: <LayoutList size={14} /> },
          { id: 'grid', label: t('home.viewGrid'), icon: <LayoutGrid size={14} /> },
          { id: 'tile', label: t('home.viewTile'), icon: <Grid size={14} /> },
        ]}
      />
    </>
  )

  const spotlightWork =
    activeStage === 'media' &&
    activeNav === 'discover' &&
    activeCategory === 'recommended' &&
    !appliedQuery &&
    !browsingPrefs.hideRecommendations
      ? discoverWorks[0]
      : undefined

  const stageKey = `${activeStage}:${activeNav}:${activeCategory}:${feedCycle}:${discoverPage}:${appliedQuery}`

  return (
    <CommunityAppShell
      activeNav={activeNav}
      onSelectNav={handleSelectNav}
      stageMode={activeStage}
      onStageModeChange={handleStageModeSwitch}
      onDirectJump={target => {
        void router.navigate({ href: target.href })
      }}
      routeLoading={isRouteLoading}
      searchQuery={searchInput}
      onSearchQueryChange={next => {
        setSearchInput(next)
        if (!next.trim() && appliedQuery) {
          commitStageState({ q: '' }, true)
        }
      }}
      onSearchSubmit={query => {
        setStageDirection('refresh')
        setDiscoverPage(1)
        commitStageState({ q: query, tab: 'discover' })
      }}
    >
      <div className="dkf-home-stage" data-testid="community-home-stage" data-stage-mode={activeStage}>
        {/* Responsive compact Dual-Stage switcher on viewports < 980px where TopBar capsule hides it */}
        <div className="dkf-mobile-stage-bar">
          <Segmented<ShellStageMode>
            size="sm"
            variant="soft"
            ariaLabel={t('stage.switcherLabel')}
            value={activeStage}
            onValueChange={handleStageModeSwitch}
            testId="mobile-stage-segmented"
            options={[
              { id: 'media', label: t('stage.modeMedia'), icon: <Film size={14} /> },
              { id: 'community', label: t('stage.modeCommunity'), icon: <MessageCircle size={14} /> },
            ]}
          />
        </div>

        {activeStage === 'media' ? (
          <div className="dkf-stage-toolbar">
            <div className="dkf-stage-toolbar__tabs">
              <TabBar
                items={tabItems}
                value={activeCategory}
                onValueChange={handleSelectCategory}
                ariaLabel={t('home.partitionsSection')}
                testId="home-category-tabs"
              />
            </div>

            <div className="dkf-stage-toolbar__actions">
              <Button
                size="sm"
                variant="tertiary"
                shape="capsule"
                onClick={() => openSettingsCenter('appearance')}
                data-testid="stage-appearance-btn"
              >
                <Palette size={15} />
                <span>{t('nav.appearance')}</span>
              </Button>

              <Button
                size="sm"
                variant="secondary"
                shape="capsule"
                onAsyncClick={handleRefreshFeed}
                data-testid="refresh-feed-btn"
              >
                <RefreshCw size={14} />
                <span>{t('home.refreshFeed')}</span>
              </Button>
            </div>
          </div>
        ) : null}

        <CollapsibleRegion open={Boolean(appliedQuery)} testId="active-search-collapsible">
          {appliedQuery ? (
            <InlineAlert
              tone="accent"
              testId="active-search-banner"
              action={
                <Button
                  size="sm"
                  variant="tertiary"
                  shape="capsule"
                  onClick={() => {
                    setSearchInput('')
                    commitStageState({ q: '' }, true)
                  }}
                >
                  {t('home.clearSearch')}
                </Button>
              }
            >
              {t('home.searchResultNotice', { query: appliedQuery })}
            </InlineAlert>
          ) : null}
        </CollapsibleRegion>

        <StageTransition stageKey={stageKey} direction={stageDirection}>
          {activeStage === 'community' ? (
            activeNav === 'partitions' ? (
              <CirclesDirectoryStage
                onOpenCircle={slug => {
                  void router.navigate({ href: `/circles/${encodeURIComponent(slug)}` })
                }}
                onOpenQuickPost={slug => {
                  setQuickPostCircleSlug(slug)
                  setQuickPostOpen(true)
                }}
                onOpenFullWorkbench={() => {
                  void router.navigate({ href: '/studio/articles' })
                }}
              />
            ) : (
              <CommunityFeedHub
                activeNav={activeNav}
                searchQuery={appliedQuery}
                extraArticles={extraQuickArticles}
                onOpenArticle={ref => {
                  void router.navigate({ href: `/articles/${encodeURIComponent(ref)}` })
                }}
                onOpenCircle={slug => {
                  void router.navigate({ href: `/circles/${encodeURIComponent(slug)}` })
                }}
                onOpenAnthology={anthId => {
                  void router.navigate({ href: `/anthologies/${encodeURIComponent(anthId)}` })
                }}
                onOpenQuickPost={() => {
                  setQuickPostCircleSlug(undefined)
                  setQuickPostOpen(true)
                }}
                onOpenWorkbench={ref => {
                  void router.navigate({
                    href: ref ? `/studio/articles/${encodeURIComponent(ref)}` : '/studio/articles',
                  })
                }}
              />
            )
          ) : (
            <>
              {activeNav === 'discover' ? (
                <section className="dkf-stage-section" aria-label={t('home.latestSection')}>
                  {spotlightWork ? (
                    <CoverAtmosphereScope
                      coverHex={COVER_SCENE_ACCENT_HEX[spotlightWork.scene]}
                      dark={isDark}
                      fallbackSeedHex={effectiveSeedHex}
                      testId="home-featured-spotlight"
                      className="dkf-featured-spotlight"
                    >
                      <ShadingIcon preset="sparkles" position="bottom-right" size={116} motion="elastic-steps" />
                      <div className="dkf-featured-spotlight__media">
                        <CoverSceneArt scene={spotlightWork.scene} />
                      </div>
                      <div className="dkf-featured-spotlight__content">
                        <span className="dkf-cover-scope__badge">
                          <Sparkles size={12} aria-hidden="true" />
                          <span>{t('home.featuredSpotlight')}</span>
                        </span>
                        <h2 className="dkf-featured-spotlight__title">{spotlightWork.title}</h2>
                        <p className="dkf-featured-spotlight__desc">{spotlightWork.synopsis}</p>
                        <div className="dkf-featured-spotlight__meta">
                          <span>{spotlightWork.creator}</span>
                          <span>·</span>
                          <span className="dkf-tabular">{spotlightWork.viewsText}</span>
                        </div>
                        <div className="dkf-featured-spotlight__actions">
                          <Button
                            size="sm"
                            variant="primary"
                            shape="capsule"
                            leadingIcon={<Play size={14} />}
                            onClick={() => {
                              void showAlert({
                                severity: 'info',
                                title: t('alert.defaultTitle'),
                                description: t('alert.workPreviewNote', {
                                  title: spotlightWork.title,
                                  creator: spotlightWork.creator,
                                }),
                                acknowledgeLabel: t('alert.acknowledge'),
                              })
                            }}
                          >
                            {t('home.browseDiscover')}
                          </Button>
                          <Button
                            size="sm"
                            variant={spotlightCheered ? 'primary' : 'secondary'}
                            shape="capsule"
                            aria-pressed={spotlightCheered}
                            data-testid="home-spotlight-cheer-btn"
                            leadingIcon={<AnimatedStateIcon kind="heart" active={spotlightCheered} size={14} />}
                            onClick={handleToggleSpotlightCheer}
                          >
                            <RollingNumber
                              value={spotlightCheers}
                              formatted={spotlightCheers.toLocaleString('en-US')}
                              testId="home-spotlight-cheer-count"
                            />
                          </Button>
                        </div>
                      </div>
                    </CoverAtmosphereScope>
                  ) : null}

                  <SectionHeader
                    size="lg"
                    icon={<Sparkles size={18} />}
                    title={t('home.latestSection')}
                    watermark="DISCOVER"
                    badge={discoverWorks.length}
                    actions={viewAndSortControls}
                  />

                  {discoverWorks.length > 0 ? (
                    <FluidCollection scopeId="home-discover">
                      <div className="dkf-video-grid dkf-stagger-grid" data-view={viewMode} data-testid="discover-video-grid">
                        {discoverWorks.map((work, idx) => renderWorkCard(work, idx))}
                      </div>
                    </FluidCollection>
                  ) : (
                    <EmptyState
                      variant="search"
                      testId="discover-empty-search"
                      title={t('home.noSearchMatches')}
                      description={t('home.noSearchMatchesDesc')}
                      action={
                        <Button
                          variant="primary"
                          shape="capsule"
                          onClick={() => {
                            setSearchInput('')
                            commitStageState({ q: '', cat: 'recommended' })
                          }}
                        >
                          {t('home.clearSearch')}
                        </Button>
                      }
                    />
                  )}
                </section>
              ) : null}

              {activeNav === 'following' ? (
                <section className="dkf-stage-section" aria-label={t('home.followingSection')}>
                  <SectionHeader
                    size="lg"
                    icon={<User size={18} />}
                    title={t('home.followingSection')}
                    badge={followingWorks.length}
                    actions={viewAndSortControls}
                  />
                  <FluidCollection scopeId="home-following">
                    <div className="dkf-video-grid dkf-stagger-grid" data-view={viewMode} data-testid="following-video-grid">
                      {followingWorks.map((work, idx) => renderWorkCard(work, idx))}
                    </div>
                  </FluidCollection>
                </section>
              ) : null}

              {activeNav === 'partitions' ? (
                <section className="dkf-stage-section" aria-label={t('home.partitionsSection')}>
                  <SectionHeader
                    size="lg"
                    icon={<Layers size={18} />}
                    title={t('home.partitionsSection')}
                    badge={CATEGORIES.length - 1}
                  />
                  <div className="dkf-partition-grid" data-testid="partitions-grid">
                    {CATEGORIES.filter(c => c.id !== 'recommended').map(cat => (
                      <div key={cat.id} className="dkf-partition-tile">
                        <div className="dkf-partition-tile__meta">
                          <span className="dkf-partition-tile__icon" aria-hidden="true">
                            {cat.icon}
                          </span>
                          <h3 className="dkf-partition-tile__title">{t(cat.labelKey)}</h3>
                        </div>
                        <Button
                          size="sm"
                          variant="secondary"
                          shape="capsule"
                          onClick={() => handleSelectCategory(cat.id)}
                        >
                          {t('home.enterChannel')}
                        </Button>
                      </div>
                    ))}
                  </div>
                </section>
              ) : null}

              {activeNav === 'library' ? (
                <section className="dkf-stage-section" aria-label={t('home.librarySection')}>
                  <SectionHeader
                    size="lg"
                    icon={<Bookmark size={18} />}
                    title={t('home.librarySection')}
                    badge={savedWorks.length}
                    actions={
                      savedWorks.length > 0 ? (
                        <>
                          <HoldButton
                            size="sm"
                            severity="danger"
                            leadingIcon={<Trash2 size={13} />}
                            testId="home-clear-watch-later-hold"
                            onHoldComplete={() => {
                              runFluidTransition(() => {
                                setWatchLaterIds([])
                              }, 'dkf-fluid-mutate')
                              pushToast(t('home.watchLaterCleared'), 'info')
                            }}
                          >
                            {t('home.clearWatchLaterHold')}
                          </HoldButton>
                          {viewAndSortControls}
                        </>
                      ) : undefined
                    }
                  />
                  {savedWorks.length > 0 ? (
                    <FluidCollection scopeId="home-library">
                      <div className="dkf-video-grid dkf-stagger-grid" data-view={viewMode} data-testid="library-video-grid">
                        {savedWorks.map((work, idx) => renderWorkCard(work, idx))}
                      </div>
                    </FluidCollection>
                  ) : (
                    <EmptyState
                      testId="library-empty-banner"
                      title={t('home.librarySection')}
                      description={t('home.emptyLibrary')}
                      action={
                        <Button
                          variant="primary"
                          shape="capsule"
                          onClick={() => handleSelectNav('discover')}
                        >
                          {t('home.browseDiscover')}
                        </Button>
                      }
                    />
                  )}
                </section>
              ) : null}

              {activeNav === 'studio' ? (
                <section className="dkf-stage-section" aria-label={t('home.studioSection')}>
                  {!browsingPrefs.hideRecommendations ? (
                    <SectionHeader
                      size="lg"
                      icon={<Upload size={18} />}
                      title={t('home.studioSection')}
                    />
                  ) : null}
                  <div className="dkf-surface-banner" data-testid="studio-launch-banner">
                    <ShadingIcon preset="sparkles" position="bottom-right" size={112} motion="elastic-steps" />
                    <h2 className="dkf-surface-banner__title">{t('home.studioSection')}</h2>
                    <p className="dkf-surface-banner__desc">{t('home.studioReadyDesc')}</p>
                    <Button
                      variant="primary"
                      shape="capsule"
                      data-testid="studio-create-draft-btn"
                      onAsyncClick={async () => {
                        if (session.authenticated) {
                          await handleCreateStudioDraft()
                        } else {
                          requireAuthThen(t('home.startUpload'), handleCreateStudioDraft)
                        }
                      }}
                    >
                      <Upload size={15} />
                      <span>{t('home.startUpload')}</span>
                    </Button>
                  </div>
                </section>
              ) : null}
            </>
          )}
        </StageTransition>

        {activeStage === 'media' && activeNav === 'discover' && discoverWorks.length > 0 && !appliedQuery ? (
          <div className="dkf-stage-pagination">
            <Pagination
              page={discoverPage}
              totalPages={6}
              onPageChange={handleSelectDiscoverPage}
              testId="home-discover-pagination"
            />
          </div>
        ) : null}

        <CircleQuickPostDrawer
          open={quickPostOpen}
          onOpenChange={setQuickPostOpen}
          defaultCircleRef={quickPostCircleSlug}
          onCreated={created => {
            void handleQuickPostCreated(created)
          }}
          onUpgradeToWorkbench={() => {
            void router.navigate({ href: '/studio/articles?handoff=1' })
          }}
        />
      </div>
    </CommunityAppShell>
  )
}
