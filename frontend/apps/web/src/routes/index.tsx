import { CommunityAppShell, useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  Bookmark,
  Button,
  CoverSceneArt,
  Film,
  Gamepad2,
  ImageIcon,
  Layers,
  Music,
  Palette,
  PenTool,
  RefreshCw,
  SoftIconButton,
  Sparkles,
  StageTransition,
  TabBar,
  ThumbCard,
  Tv,
  Upload,
  type CoverSceneId,
  type StageMotionDirection,
  type TabBarItem,
} from '@dokidoki/design-system'
import type { TranslationKey } from '@dokidoki/i18n'
import { createFileRoute } from '@tanstack/react-router'
import { useCallback, useMemo, useState, type ReactNode } from 'react'

export const Route = createFileRoute('/')({
  component: CommunityHomeStage,
})

type CategoryId =
  | 'recommended'
  | 'anime'
  | 'music'
  | 'otomad'
  | 'illustration'
  | 'tech'
  | 'game'
  | 'design'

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
  readonly creator: string
  readonly viewsText: string
  readonly duration: string
  readonly category: Exclude<CategoryId, 'recommended'>
  readonly badgeKey: TranslationKey
  readonly scene: CoverSceneId
  readonly followingOnly?: boolean
}

const COMMUNITY_WORKS: readonly CommunityWorkItem[] = [
  {
    id: 'sakura-express',
    title: '【手书动画】春风穿过海边高架线时的第十七封信',
    creator: '星野绘梨香',
    viewsText: '12.8万',
    duration: '04:18',
    category: 'anime',
    badgeKey: 'category.anime',
    scene: 'sakura-train',
  },
  {
    id: 'starlight-vocal',
    title: '【原创曲】夜色星轨与不眠合成器 · Starlight Reverie',
    creator: 'AoiSynth',
    viewsText: '8.4万',
    duration: '03:52',
    category: 'music',
    badgeKey: 'category.music',
    scene: 'starlight-live',
  },
  {
    id: 'sky-atelier',
    title: '用透明水彩与数字厚涂重绘盛夏积雨云的通透光感',
    creator: '白羽插画铺',
    viewsText: '6.1万',
    duration: '11:26',
    category: 'illustration',
    badgeKey: 'category.illustration',
    scene: 'atelier-clouds',
  },
  {
    id: 'neon-otomad',
    title: '【音MAD】雨夜便利店霓虹节拍同步率 120%',
    creator: '律动观测站',
    viewsText: '19.3万',
    duration: '02:34',
    category: 'otomad',
    badgeKey: 'category.otomad',
    scene: 'cyber-rain',
  },
  {
    id: 'lighthouse-diary',
    title: '夏岛灯塔巡礼：用 4K 胶片色调记录海风与白帆',
    creator: '凪砂映像',
    viewsText: '5.7万',
    duration: '07:45',
    category: 'anime',
    badgeKey: 'category.anime',
    scene: 'summer-sea',
  },
  {
    id: 'matcha-sketchbook',
    title: '周末午后速写本翻页：角色表情与光影色彩练习册',
    creator: '木槿茶寮',
    viewsText: '4.9万',
    duration: '09:12',
    category: 'illustration',
    badgeKey: 'category.illustration',
    scene: 'cafe-sketch',
  },
  {
    id: 'chiptune-odyssey',
    title: '8-Bit 星际漫游独立音游开发日志与谱面手感调校',
    creator: 'Pixel Harbor',
    viewsText: '7.2万',
    duration: '14:08',
    category: 'game',
    badgeKey: 'category.game',
    scene: 'chiptune-night',
  },
  {
    id: 'motion-typography',
    title: '动态图形与二次元片头字卡排版节奏拆解',
    creator: '澄空视觉组',
    viewsText: '9.6万',
    duration: '08:30',
    category: 'design',
    badgeKey: 'category.design',
    scene: 'kinetic-poster',
  },
  {
    id: 'shader-water-study',
    title: '实时渲染笔记：在浏览器里复刻清透水面折射与柔和焦散',
    creator: 'KiraLab',
    viewsText: '6.8万',
    duration: '12:50',
    category: 'tech',
    badgeKey: 'category.tech',
    scene: 'summer-sea',
    followingOnly: true,
  },
  {
    id: 'acoustic-encore',
    title: '深夜木吉他不插电翻唱：放学后的天台微风',
    creator: '眠羊乐团',
    viewsText: '11.1万',
    duration: '04:06',
    category: 'music',
    badgeKey: 'category.music',
    scene: 'sakura-train',
    followingOnly: true,
  },
]

const NAV_ORDER: readonly ShellNavDestinationId[] = [
  'discover',
  'following',
  'partitions',
  'library',
  'studio',
]

function rotateBatch<T>(items: readonly T[], cycle: number): T[] {
  if (items.length <= 1) return [...items]
  const offset = ((cycle * 3) % items.length + items.length) % items.length
  return [...items.slice(offset), ...items.slice(0, offset)]
}

function CommunityHomeStage() {
  const { ports, t, requireAuthThen, pushToast, setAppearanceOpen } = useAppShell()

  const [activeNav, setActiveNav] = useState<ShellNavDestinationId>('discover')
  const [activeCategory, setActiveCategory] = useState<CategoryId>('recommended')
  const [stageDirection, setStageDirection] = useState<StageMotionDirection>('forward')
  const [feedCycle, setFeedCycle] = useState(0)
  const [searchInput, setSearchInput] = useState('')
  const [appliedQuery, setAppliedQuery] = useState('')
  const [watchLaterIds, setWatchLaterIds] = useState<readonly string[]>(['sakura-express'])

  const handleSelectNav = useCallback(
    (nextNav: ShellNavDestinationId) => {
      if (nextNav === activeNav) return
      const prevIdx = NAV_ORDER.indexOf(activeNav)
      const nextIdx = NAV_ORDER.indexOf(nextNav)
      setStageDirection(nextIdx >= prevIdx ? 'forward' : 'backward')
      setActiveNav(nextNav)
    },
    [activeNav],
  )

  const handleSelectCategory = useCallback(
    (nextCategory: CategoryId) => {
      if (nextCategory === activeCategory && activeNav === 'discover') return
      const prevIdx = CATEGORIES.findIndex(c => c.id === activeCategory)
      const nextIdx = CATEGORIES.findIndex(c => c.id === nextCategory)
      setStageDirection(nextIdx >= prevIdx ? 'forward' : 'backward')
      setActiveCategory(nextCategory)
      if (activeNav !== 'discover') {
        setActiveNav('discover')
      }
    },
    [activeCategory, activeNav],
  )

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
      if (exists) {
        setWatchLaterIds(prev => prev.filter(id => id !== work.id))
        pushToast(t('home.removedFromWatchLater', { title: work.title }), 'info')
      } else {
        setWatchLaterIds(prev => (prev.includes(work.id) ? prev : [work.id, ...prev]))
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

  const tabItems = useMemo<readonly TabBarItem<CategoryId>[]>(
    () =>
      CATEGORIES.map(cat => ({
        id: cat.id,
        label: t(cat.labelKey),
      })),
    [t],
  )

  const discoverWorks = useMemo(() => {
    const base = COMMUNITY_WORKS.filter(item => !item.followingOnly)
    const byCategory =
      activeCategory === 'recommended'
        ? base
        : COMMUNITY_WORKS.filter(item => item.category === activeCategory)
    const pool = byCategory.length >= 2 ? byCategory : [...byCategory, ...base.slice(0, 4)]
    const rotated = rotateBatch(pool, feedCycle)
    if (!appliedQuery) return rotated
    const needle = appliedQuery.toLowerCase()
    const matched = rotated.filter(
      item =>
        item.title.toLowerCase().includes(needle) ||
        item.creator.toLowerCase().includes(needle),
    )
    return matched
  }, [activeCategory, appliedQuery, feedCycle])

  const followingWorks = useMemo(
    () => rotateBatch(COMMUNITY_WORKS.slice(0, 6), feedCycle),
    [feedCycle],
  )

  const savedWorks = useMemo(
    () => COMMUNITY_WORKS.filter(item => watchLaterIds.includes(item.id)),
    [watchLaterIds],
  )

  const renderWorkCard = (work: CommunityWorkItem) => {
    const saved = watchLaterIds.includes(work.id)
    return (
      <ThumbCard
        key={work.id}
        data-testid={`work-card-${work.id}`}
        cover={<CoverSceneArt scene={work.scene} />}
        title={work.title}
        creator={work.creator}
        viewsText={work.viewsText}
        duration={work.duration}
        badge={t(work.badgeKey)}
        onClick={() => pushToast(t('home.openedWork', { title: work.title }), 'info')}
        topRightAction={
          <SoftIconButton
            size="sm"
            active={saved}
            label={saved ? t('home.watchLaterRemove') : t('home.watchLaterAdd')}
            data-testid={`bookmark-btn-${work.id}`}
            onClick={() =>
              requireAuthThen(t('home.watchLaterAdd'), () => {
                toggleWatchLater(work)
              })
            }
          >
            <Bookmark size={15} />
          </SoftIconButton>
        }
      />
    )
  }

  const stageKey = `${activeNav}:${activeCategory}:${feedCycle}:${appliedQuery}`

  return (
    <CommunityAppShell
      activeNav={activeNav}
      onSelectNav={handleSelectNav}
      searchQuery={searchInput}
      onSearchQueryChange={next => {
        setSearchInput(next)
        if (!next.trim() && appliedQuery) {
          setAppliedQuery('')
        }
      }}
      onSearchSubmit={query => {
        setStageDirection('refresh')
        setAppliedQuery(query)
        if (activeNav !== 'discover') {
          setActiveNav('discover')
        }
      }}
    >
      <div className="dkf-home-stage" data-testid="community-home-stage">
        <div className="dkf-stage-toolbar">
          <div className="dkf-stage-toolbar__tabs">
            <TabBar
              items={tabItems}
              value={activeCategory}
              onValueChange={handleSelectCategory}
              ariaLabel={t('home.partitionsSection')}
            />
          </div>

          <div className="dkf-stage-toolbar__actions">
            <Button
              size="sm"
              variant="ghost"
              shape="capsule"
              onClick={() => setAppearanceOpen(true)}
              data-testid="stage-appearance-btn"
            >
              <Palette size={15} />
              <span>{t('nav.appearance')}</span>
            </Button>

            <Button
              size="sm"
              variant="tonal"
              shape="capsule"
              onAsyncClick={handleRefreshFeed}
              data-testid="refresh-feed-btn"
            >
              <RefreshCw size={14} />
              <span>{t('home.refreshFeed')}</span>
            </Button>
          </div>
        </div>

        {appliedQuery ? (
          <div className="dkf-stage-search-bar" data-testid="active-search-banner">
            <span>{t('home.searchResultNotice', { query: appliedQuery })}</span>
            <Button
              size="sm"
              variant="ghost"
              shape="capsule"
              onClick={() => {
                setSearchInput('')
                setAppliedQuery('')
              }}
            >
              {t('home.clearSearch')}
            </Button>
          </div>
        ) : null}

        <StageTransition stageKey={stageKey} direction={stageDirection}>
          {activeNav === 'discover' ? (
            <section className="dkf-stage-section" aria-label={t('home.latestSection')}>
              <header className="dkf-stage-header">
                <h2 className="dkf-stage-heading">
                  <span className="dkf-stage-heading__dot" aria-hidden="true" />
                  <span>{t('home.latestSection')}</span>
                </h2>
              </header>
              <div className="dkf-video-grid" data-testid="discover-video-grid">
                {discoverWorks.map(renderWorkCard)}
              </div>
            </section>
          ) : null}

          {activeNav === 'following' ? (
            <section className="dkf-stage-section" aria-label={t('home.followingSection')}>
              <header className="dkf-stage-header">
                <h2 className="dkf-stage-heading">
                  <span className="dkf-stage-heading__dot" aria-hidden="true" />
                  <span>{t('home.followingSection')}</span>
                </h2>
              </header>
              <div className="dkf-video-grid" data-testid="following-video-grid">
                {followingWorks.map(renderWorkCard)}
              </div>
            </section>
          ) : null}

          {activeNav === 'partitions' ? (
            <section className="dkf-stage-section" aria-label={t('home.partitionsSection')}>
              <header className="dkf-stage-header">
                <h2 className="dkf-stage-heading">
                  <span className="dkf-stage-heading__dot" aria-hidden="true" />
                  <span>{t('home.partitionsSection')}</span>
                </h2>
              </header>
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
                      variant="tonal"
                      shape="capsule"
                      onClick={() => handleSelectCategory(cat.id)}
                    >
                      {t('common.confirm')}
                    </Button>
                  </div>
                ))}
              </div>
            </section>
          ) : null}

          {activeNav === 'library' ? (
            <section className="dkf-stage-section" aria-label={t('home.librarySection')}>
              <header className="dkf-stage-header">
                <h2 className="dkf-stage-heading">
                  <span className="dkf-stage-heading__dot" aria-hidden="true" />
                  <span>{t('home.librarySection')}</span>
                </h2>
              </header>
              {savedWorks.length > 0 ? (
                <div className="dkf-video-grid" data-testid="library-video-grid">
                  {savedWorks.map(renderWorkCard)}
                </div>
              ) : (
                <div className="dkf-surface-banner" data-testid="library-empty-banner">
                  <p className="dkf-surface-banner__desc">{t('home.emptyLibrary')}</p>
                  <Button
                    variant="filled"
                    shape="capsule"
                    onClick={() => handleSelectNav('discover')}
                  >
                    {t('home.browseDiscover')}
                  </Button>
                </div>
              )}
            </section>
          ) : null}

          {activeNav === 'studio' ? (
            <section className="dkf-stage-section" aria-label={t('home.studioSection')}>
              <div className="dkf-surface-banner" data-testid="studio-launch-banner">
                <h2 className="dkf-surface-banner__title">{t('home.studioSection')}</h2>
                <p className="dkf-surface-banner__desc">{t('home.studioReadyDesc')}</p>
                <Button
                  variant="filled"
                  shape="capsule"
                  data-testid="studio-create-draft-btn"
                  onAsyncClick={() =>
                    new Promise<void>(resolve => {
                      requireAuthThen(t('home.startUpload'), async () => {
                        await handleCreateStudioDraft()
                      })
                      resolve()
                    })
                  }
                >
                  <Upload size={15} />
                  <span>{t('home.startUpload')}</span>
                </Button>
              </div>
            </section>
          ) : null}
        </StageTransition>
      </div>
    </CommunityAppShell>
  )
}
