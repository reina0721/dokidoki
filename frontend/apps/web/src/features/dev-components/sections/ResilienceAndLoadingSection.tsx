import { useAppShell } from '@dokidoki/app-shell'
import {
  AlertTriangle,
  AsyncStage,
  Badge,
  Button,
  COVER_SCENE_ACCENT_HEX,
  Clock,
  CoverSceneArt,
  EmptyState,
  ErrorState,
  FluidCollection,
  FluidItem,
  InfiniteFeedFooter,
  InlineAlert,
  MediaImage,
  PillSwitcher,
  RefreshCw,
  SectionErrorBoundary,
  SectionHeader,
  SkeletonCommentThread,
  SkeletonCreatorHero,
  SkeletonFormPanel,
  SkeletonMediaTheaterStage,
  SkeletonSpotlightStage,
  SkeletonThumbCard,
  StageBootVeil,
  Switch,
  ThumbCard,
  Upload,
  WifiOff,
  clearKnownDecodedImageCache,
  runFluidTransition,
  useIntentPreload,
  type CoverSceneId,
  type EmptyStateVariant,
  type InfiniteFeedStatus,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { useCallback, useEffect, useRef, useState } from 'react'
import type { PlaygroundSectionProps } from './shared.ts'

type SkeletonGenreId = 'thumb' | 'spotlight' | 'theater' | 'creator' | 'comments' | 'form'

interface DemoFeedCard {
  readonly id: string
  readonly title: string
  readonly creator: string
  readonly viewsText: string
  readonly duration: string
  readonly scene: CoverSceneId
  readonly badge: string
}

const DEMO_STAGE_BATCH_A: readonly DemoFeedCard[] = [
  {
    id: 'tmp-sakura',
    title: '【手书动画】春风穿过海边高架线时的第十七封信',
    creator: '星野绘梨香',
    viewsText: '12.8万',
    duration: '04:18',
    scene: 'sakura-train',
    badge: '动画',
  },
  {
    id: 'tmp-starlight',
    title: '【原创曲】夜色星轨与不眠合成器 · Starlight Reverie',
    creator: 'AoiSynth',
    viewsText: '8.4万',
    duration: '03:52',
    scene: 'starlight-live',
    badge: '音乐',
  },
  {
    id: 'tmp-atelier',
    title: '用透明水彩与数字厚涂重绘盛夏积雨云的通透光感',
    creator: '白羽插画铺',
    viewsText: '6.1万',
    duration: '18P',
    scene: 'atelier-clouds',
    badge: '插画',
  },
]

const DEMO_STAGE_BATCH_B: readonly DemoFeedCard[] = [
  DEMO_STAGE_BATCH_A[2]!,
  DEMO_STAGE_BATCH_A[0]!,
  DEMO_STAGE_BATCH_A[1]!,
]

const INFINITE_FEED_POOL: readonly DemoFeedCard[] = [
  ...DEMO_STAGE_BATCH_A,
  {
    id: 'tmp-cyber',
    title: '【音MAD】雨夜便利店霓虹节拍同步率 120%',
    creator: '律动观测站',
    viewsText: '19.3万',
    duration: '02:34',
    scene: 'cyber-rain',
    badge: '音MAD',
  },
  {
    id: 'tmp-sea',
    title: '夏岛灯塔巡礼：用 4K 胶片色调记录海风与白帆',
    creator: '凪砂映像',
    viewsText: '5.7万',
    duration: '07:45',
    scene: 'summer-sea',
    badge: '巡礼',
  },
  {
    id: 'tmp-sketch',
    title: '周末午后速写本翻页：角色表情与光影色彩练习册',
    creator: '木槿茶寮',
    viewsText: '4.9万',
    duration: '24P',
    scene: 'cafe-sketch',
    badge: '速写',
  },
]

const PROGRESSIVE_COVER_SVG =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 640 360'><defs><linearGradient id='g' x1='0' y1='0' x2='1' y2='1'><stop offset='0%' stop-color='mistyrose'/><stop offset='50%' stop-color='lavender'/><stop offset='100%' stop-color='lightskyblue'/></linearGradient></defs><rect width='640' height='360' fill='url(#g)'/><circle cx='490' cy='104' r='56' fill='white' opacity='0.65'/><path d='M0 264 Q170 210 350 250 T640 232 L640 360 L0 360 Z' fill='white' opacity='0.48'/></svg>",
  )

const PROGRESSIVE_LQIP_SVG =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 18'><rect width='32' height='18' fill='lavender'/><circle cx='24' cy='5' r='5' fill='mistyrose'/></svg>",
  )

function CrashableDemoWidget({
  crashMode,
  onTriggerCrash,
  onTriggerChunkSkew,
}: {
  readonly crashMode: 'healthy' | 'runtime' | 'chunk'
  readonly onTriggerCrash: () => void
  readonly onTriggerChunkSkew: () => void
}) {
  if (crashMode === 'runtime') {
    throw new Error('Demo widget render crash')
  }
  if (crashMode === 'chunk') {
    throw new TypeError('Failed to fetch dynamically imported module: /assets/studio-canvas-old.js')
  }

  return (
    <div className="dkf-pg-resilience-well" data-testid="temporal-healthy-widget">
      <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
        <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <strong style={{ fontSize: '14px', color: 'var(--dkf-text-1)' }}>
            受局部异常边界保护的互动卡片区
          </strong>
          <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
            点击右侧按钮模拟局部渲染崩溃或发版后旧分包漂移，验证外层顶栏与悬浮 Dock 仍完整可用。
          </span>
        </div>
        <div className="dkf-pg-row">
          <Button
            size="sm"
            variant="secondary"
            severity="danger"
            shape="capsule"
            leadingIcon={<AlertTriangle size={14} />}
            testId="temporal-trigger-crash-btn"
            onClick={onTriggerCrash}
          >
            模拟局部报错
          </Button>
          <Button
            size="sm"
            variant="secondary"
            severity="warning"
            shape="capsule"
            leadingIcon={<RefreshCw size={14} />}
            testId="temporal-trigger-chunk-btn"
            onClick={onTriggerChunkSkew}
          >
            模拟分包漂移
          </Button>
        </div>
      </div>
    </div>
  )
}

export function ResilienceAndLoadingSection({
  globalDisabled,
  viewMode,
}: PlaygroundSectionProps & {
  readonly viewMode: ThumbCardLayout
}) {
  const {
    t,
    networkStatus,
    simulatedOffline,
    setSimulatedOffline,
    upsertBackgroundTask,
    pushToast,
  } = useAppShell()

  // 1. Multi-genre skeleton gallery & AsyncStage handoff bench
  const [skeletonGenre, setSkeletonGenre] = useState<SkeletonGenreId>('thumb')
  const [stageLoading, setStageLoading] = useState(false)
  const [stageHasData, setStageHasData] = useState(true)
  const [stageBatchFlip, setStageBatchFlip] = useState(false)
  const [stageError, setStageError] = useState(false)
  const stageTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  // 2. Opt-in StageBootVeil container demo
  const [veilReady, setVeilReady] = useState(true)
  const veilTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  // 3. MediaImage cached vs progressive tint/LQIP reveal + Intent Preload telemetry
  const [mediaMountKey, setMediaMountKey] = useState(1)
  const [mediaSrcActive, setMediaSrcActive] = useState(true)
  const [preloadCount, setPreloadCount] = useState(0)
  const intentDemo = useIntentPreload(async () => {
    await new Promise<void>(resolve => setTimeout(resolve, 90))
    setPreloadCount(c => c + 1)
  })

  // 4. Infinite feed continuation bench
  const [feedItems, setFeedItems] = useState<readonly DemoFeedCard[]>(() =>
    INFINITE_FEED_POOL.slice(0, 3),
  )
  const [feedStatus, setFeedStatus] = useState<InfiniteFeedStatus>('idle')
  const [failNextPage, setFailNextPage] = useState(false)

  // 5. Semantic EmptyState gallery + SectionErrorBoundary + Background tasks
  const [emptyVariant, setEmptyVariant] = useState<EmptyStateVariant>('search')
  const [crashMode, setCrashMode] = useState<'healthy' | 'runtime' | 'chunk'>('healthy')
  const taskTimerRef = useRef<ReturnType<typeof setInterval> | null>(null)

  useEffect(() => {
    return () => {
      if (stageTimerRef.current !== null) clearTimeout(stageTimerRef.current)
      if (veilTimerRef.current !== null) clearTimeout(veilTimerRef.current)
      if (taskTimerRef.current !== null) clearInterval(taskTimerRef.current)
    }
  }, [])

  const clearStageTimer = () => {
    if (stageTimerRef.current !== null) {
      clearTimeout(stageTimerRef.current)
      stageTimerRef.current = null
    }
  }

  const runColdLoad = useCallback((durationMs: number) => {
    clearStageTimer()
    setStageError(false)
    setStageHasData(false)
    setStageLoading(true)
    stageTimerRef.current = setTimeout(() => {
      stageTimerRef.current = null
      setStageBatchFlip(v => !v)
      setStageHasData(true)
      setStageLoading(false)
    }, durationMs)
  }, [])

  const runSwrRefresh = useCallback(() => {
    clearStageTimer()
    setStageError(false)
    setStageHasData(true)
    setStageLoading(true)
    stageTimerRef.current = setTimeout(() => {
      stageTimerRef.current = null
      runFluidTransition(() => {
        setStageBatchFlip(v => !v)
      }, 'dkf-fluid-reorder')
      setStageLoading(false)
      pushToast('SWR 保活刷新完成：未闪回骨架，卡片顺滑重排', 'success')
    }, 520)
  }, [pushToast])

  const triggerBootVeilDemo = () => {
    if (veilTimerRef.current !== null) clearTimeout(veilTimerRef.current)
    setVeilReady(false)
    veilTimerRef.current = setTimeout(() => {
      veilTimerRef.current = null
      setVeilReady(true)
    }, 760)
  }

  const handleFeedLoadMore = useCallback(async () => {
    if (feedStatus === 'loading' || feedStatus === 'end') return
    setFeedStatus('loading')
    await new Promise<void>(resolve => setTimeout(resolve, 420))
    if (failNextPage) {
      setFeedStatus('error')
      return
    }
    setFeedItems(prev => {
      const nextSlice = INFINITE_FEED_POOL.slice(0, prev.length + 3)
      if (nextSlice.length >= INFINITE_FEED_POOL.length) {
        setFeedStatus('end')
      } else {
        setFeedStatus('idle')
      }
      return nextSlice
    })
  }, [failNextPage, feedStatus])

  const handleLaunchBackgroundUpload = () => {
    if (taskTimerRef.current !== null) clearInterval(taskTimerRef.current)
    const taskId = 'demo-4k-upload'
    let progress = 14
    upsertBackgroundTask({
      id: taskId,
      title: '海湾樱花列车_4K60fps.mp4',
      detail: '分片上传中 · 跨页切换不中断',
      progress,
      status: 'running',
    })
    taskTimerRef.current = setInterval(() => {
      progress = Math.min(100, progress + 22)
      upsertBackgroundTask({
        id: taskId,
        title: '海湾樱花列车_4K60fps.mp4',
        detail: progress >= 100 ? '全部校验通过，已准备发布' : '分片上传中 · 跨页切换不中断',
        progress,
        status: progress >= 100 ? 'completed' : 'running',
      })
      if (progress >= 100 && taskTimerRef.current !== null) {
        clearInterval(taskTimerRef.current)
        taskTimerRef.current = null
      }
    }, 450)
  }

  const activeStageItems = stageBatchFlip ? DEMO_STAGE_BATCH_B : DEMO_STAGE_BATCH_A

  return (
    <section id="section-temporal" data-testid="section-temporal" className="dkf-pg-section">
      <SectionHeader
        icon={<Clock size={18} />}
        title="时间维度、同相骨架接棒、渐进显影与边缘韧性实验室"
        watermark="TEMPORAL & RESILIENCE"
        badge="全链路韧性"
      />

      {/* 1. AsyncStage Frame-0 Handoff + SWR Keep-Alive + StageBootVeil */}
      <div className="dkf-pg-card" data-testid="temporal-async-stage-lab">
        <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
          <span className="dkf-pg-card__title">
            1. 声明式异步交接 AsyncStage（60ms 快请求零闪 / 680ms 冷加载同相骨架接棒 / SWR 保活刷新不回退骨架）
          </span>
          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              disabled={globalDisabled}
              testId="temporal-fast-load-btn"
              onClick={() => runColdLoad(60)}
            >
              60ms 极快加载（免闪骨架）
            </Button>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              disabled={globalDisabled}
              testId="temporal-cold-load-btn"
              onClick={() => runColdLoad(680)}
            >
              680ms 冷加载交接
            </Button>
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              disabled={globalDisabled}
              testId="temporal-swr-refresh-btn"
              onClick={runSwrRefresh}
            >
              SWR 保活重排刷新
            </Button>
            <Button
              size="sm"
              variant="tertiary"
              shape="capsule"
              disabled={globalDisabled}
              testId="temporal-hold-skeleton-btn"
              onClick={() => {
                clearStageTimer()
                setStageError(false)
                setStageHasData(false)
                setStageLoading(true)
              }}
            >
              定格骨架对照
            </Button>
          </div>
        </div>

        <AsyncStage
          testId="temporal-async-stage"
          loading={stageLoading}
          hasData={stageHasData}
          error={stageError ? new Error('demo') : null}
          delayMs={120}
          minDwellMs={260}
          revealMotion="optical"
          skeleton={
            <div className="dkf-video-grid" data-view={viewMode} data-testid="temporal-skeleton-grid">
              {[0, 1, 2].map(idx => (
                <SkeletonThumbCard
                  key={idx}
                  layout={viewMode}
                  waveIndex={idx}
                  testId={`temporal-skeleton-card-${idx}`}
                />
              ))}
            </div>
          }
          errorFallback={
            <ErrorState
              title="作品列表加载超时"
              description="请检查网络后原位重试"
              onRetry={() => runColdLoad(360)}
            />
          }
        >
          <FluidCollection scopeId="temporal-async-demo">
            <div className="dkf-video-grid" data-view={viewMode} data-testid="temporal-live-grid">
              {activeStageItems.map((item, idx) => (
                <FluidItem key={item.id} itemKey={item.id} index={idx}>
                  <ThumbCard
                    layout={viewMode}
                    testId={`temporal-live-card-${item.id}`}
                    cover={<CoverSceneArt scene={item.scene} />}
                    title={item.title}
                    creator={item.creator}
                    viewsText={item.viewsText}
                    duration={item.duration}
                    badge={item.badge}
                    onClick={() => pushToast(`打开作品：${item.title}`, 'info')}
                  />
                </FluidItem>
              ))}
            </div>
          </FluidCollection>
        </AsyncStage>
      </div>

      {/* 2. Multi-Genre 1:1 Skeleton Family + Opt-In StageBootVeil */}
      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card" data-testid="temporal-skeleton-family-lab">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">
              2. 同相净灰多体裁 1:1 骨架家族（全视口共享相位，减动效优雅退守柔和呼吸）
            </span>
            <PillSwitcher<SkeletonGenreId>
              size="sm"
              tone="soft"
              ariaLabel="骨架体裁切换"
              value={skeletonGenre}
              onValueChange={setSkeletonGenre}
              testId="temporal-skeleton-genre-seg"
              options={[
                { id: 'thumb', label: '卡片' },
                { id: 'spotlight', label: '主推舞台' },
                { id: 'theater', label: '视频剧场' },
                { id: 'creator', label: '创作者头图' },
                { id: 'comments', label: '嵌套评论' },
                { id: 'form', label: '表单设置' },
              ]}
            />
          </div>

          <div className="dkf-pg-resilience-well">
            {skeletonGenre === 'thumb' ? (
              <div className="dkf-video-grid" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))' }}>
                <SkeletonThumbCard layout="grid" waveIndex={0} testId="temporal-family-thumb-0" />
                <SkeletonThumbCard layout="grid" waveIndex={1} testId="temporal-family-thumb-1" />
              </div>
            ) : skeletonGenre === 'spotlight' ? (
              <SkeletonSpotlightStage testId="temporal-family-spotlight" />
            ) : skeletonGenre === 'theater' ? (
              <SkeletonMediaTheaterStage testId="temporal-family-theater" />
            ) : skeletonGenre === 'creator' ? (
              <SkeletonCreatorHero testId="temporal-family-creator" />
            ) : skeletonGenre === 'comments' ? (
              <SkeletonCommentThread replies={2} testId="temporal-family-comments" />
            ) : (
              <SkeletonFormPanel fields={3} testId="temporal-family-form" />
            )}
          </div>
        </div>

        <div className="dkf-pg-card" data-testid="temporal-boot-veil-lab">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">
              3. 按需舞台开幕帷幕 StageBootVeil（常规 SSR 秒出不挂载 · 重型工作台光学揭幕）
            </span>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              disabled={globalDisabled}
              testId="temporal-trigger-veil-btn"
              onClick={triggerBootVeilDemo}
            >
              演练舞台开幕帷幕
            </Button>
          </div>

          <div className="dkf-pg-veil-stage" data-testid="temporal-veil-container">
            <StageBootVeil
              scope="container"
              ready={veilReady}
              minDwellMs={240}
              label="正在初始化互动节点工作台⋯⋯"
              testId="temporal-demo-boot-veil"
            />
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <Badge tone="soft">重型纯客户端舞台已就绪</Badge>
              <strong style={{ fontSize: '15px', color: 'var(--dkf-text-1)' }}>
                退场首帧即刻释放指针，底层按钮可直接点击不吞事件
              </strong>
              <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                常规社区发现页保持 SSR 零遮挡秒出；仅重型编辑器或高耗冷初始化舞台显式挂载帷幕。
              </span>
              <div>
                <Button
                  size="sm"
                  variant="secondary"
                  shape="capsule"
                  testId="temporal-veil-inner-btn"
                  onClick={() => pushToast('帷幕揭开后底层舞台立即响应点击', 'success')}
                >
                  验证底层立即响应
                </Button>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* 3. Progressive MediaImage Reveal & Intent Preload Telemetry */}
      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card" data-testid="temporal-media-reveal-lab">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">
              4. 媒体渐进显影（已缓存 0ms 直出不闪白 · 局部钳制主色柔光 + 模糊缩略占位 · 异步解码）
            </span>
            <div className="dkf-pg-row">
              <Button
                size="sm"
                variant="secondary"
                shape="capsule"
                testId="temporal-media-remount-cached-btn"
                onClick={() => setMediaMountKey(k => k + 1)}
              >
                模拟切页重挂载（已缓存）
              </Button>
              <Button
                size="sm"
                variant="tertiary"
                shape="capsule"
                testId="temporal-media-reset-cache-btn"
                onClick={() => {
                  clearKnownDecodedImageCache()
                  setMediaSrcActive(false)
                  setTimeout(() => {
                    setMediaSrcActive(true)
                    setMediaMountKey(k => k + 1)
                  }, 120)
                }}
              >
                清缓存重演显影
              </Button>
            </div>
          </div>

          <div className="dkf-pg-grid-2">
            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <MediaImage
                key={`cached-${mediaMountKey}`}
                src={mediaSrcActive ? PROGRESSIVE_COVER_SVG : undefined}
                alt="主色柔光与模糊缩略占位演示封面"
                aspectRatio="16 / 9"
                placeholderColor={COVER_SCENE_ACCENT_HEX['sakura-train']}
                placeholderSrc={PROGRESSIVE_LQIP_SVG}
                priority
                testId="temporal-progressive-media"
              />
              <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                局部主色微光 + 缩略模糊底（严守圆角内不染脏白画布）
              </span>
            </div>

            <div className="dkf-pg-resilience-well" style={{ justifyContent: 'space-between' }}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                <strong style={{ fontSize: '13.5px', color: 'var(--dkf-text-1)' }}>
                  按需重模块「意图预热」探测
                </strong>
                <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                  将鼠标悬停或键盘 Tab 聚焦下方按钮，提前静默预热灯箱 / 颜文字 / 裁切器等分包，点击当帧即可展开动画。
                </span>
              </div>
              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <Button
                  size="sm"
                  variant="primary"
                  shape="capsule"
                  testId="temporal-intent-preload-trigger"
                  {...intentDemo.handlers}
                  onClick={() => pushToast('目标分包已提前就绪，当帧顺滑展开', 'success')}
                >
                  悬停 / 聚焦预热分包
                </Button>
                <Badge
                  tone={intentDemo.status === 'ready' ? 'success' : 'neutral'}
                  testId="temporal-intent-preload-status"
                >
                  {intentDemo.status === 'ready'
                    ? `已预热 (${preloadCount})`
                    : intentDemo.status === 'warming'
                      ? '静默预热中⋯⋯'
                      : '待触发'}
                </Badge>
              </div>
            </div>
          </div>
        </div>

        {/* 4. Infinite Feed Continuation Bench */}
        <div className="dkf-pg-card" data-testid="temporal-infinite-feed-lab">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">
              5. 无限流前瞻续载、原位失败重试（保留前序作品）与温暖收尾
            </span>
            <div className="dkf-pg-row">
              <span className="dkf-pg-inline-switch">
                <Switch
                  size="sm"
                  checked={failNextPage}
                  onCheckedChange={setFailNextPage}
                  ariaLabel="模拟下一页失败"
                  testId="temporal-feed-fail-switch"
                />
                <span>模拟下一页失败</span>
              </span>
              <Button
                size="sm"
                variant="tertiary"
                shape="capsule"
                testId="temporal-feed-reset-btn"
                onClick={() => {
                  setFeedItems(INFINITE_FEED_POOL.slice(0, 3))
                  setFeedStatus('idle')
                }}
              >
                重置流
              </Button>
            </div>
          </div>

          <div className="dkf-pg-feed-mini-grid" data-testid="temporal-infinite-feed-items">
            {feedItems.map(item => (
              <div key={item.id} className="dkf-pg-diag-chip">
                <span style={{ fontWeight: 650, color: 'var(--dkf-text-1)' }}>{item.title}</span>
                <Badge tone="neutral">{item.badge}</Badge>
              </div>
            ))}
          </div>

          <InfiniteFeedFooter
            status={feedStatus}
            autoLoad={false}
            testId="temporal-infinite-footer"
            onLoadMore={handleFeedLoadMore}
            onRetry={async () => {
              setFailNextPage(false)
              setFeedStatus('loading')
              await new Promise<void>(resolve => setTimeout(resolve, 360))
              setFeedItems(INFINITE_FEED_POOL)
              setFeedStatus('end')
            }}
          />
        </div>
      </div>

      {/* 5. Semantic Empty States, Fault Isolation Boundary, Offline Strip & Background Tasks */}
      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card" data-testid="temporal-empty-variants-lab">
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <span className="dkf-pg-card__title">6. 五语义空状态矩阵（初次空白 / 筛选无匹配 / 需登录 / 受限 / 失效）</span>
            <PillSwitcher<EmptyStateVariant>
              size="sm"
              tone="soft"
              ariaLabel="空状态语义切换"
              value={emptyVariant}
              onValueChange={setEmptyVariant}
              testId="temporal-empty-variant-seg"
              options={[
                { id: 'empty', label: '初次' },
                { id: 'search', label: '无匹配' },
                { id: 'auth', label: '需登录' },
                { id: 'restricted', label: '受限' },
                { id: 'unavailable', label: '失效' },
              ]}
            />
          </div>

          <EmptyState
            variant={emptyVariant}
            testId="temporal-empty-preview"
            title={
              emptyVariant === 'empty'
                ? '这里还没有收藏的作品'
                : emptyVariant === 'search'
                  ? t('home.noSearchMatches')
                  : emptyVariant === 'auth'
                    ? '登录后查看你的专属关注动态'
                    : emptyVariant === 'restricted'
                      ? t('empty.restrictedTitle')
                      : t('empty.unavailableTitle')
            }
            description={
              emptyVariant === 'empty'
                ? '去首页挑几部喜欢的动画或插画集点亮书签吧。'
                : emptyVariant === 'search'
                  ? t('home.noSearchMatchesDesc')
                  : emptyVariant === 'auth'
                    ? '点击下方按钮在原位完成登录，不会离开当前页面。'
                    : emptyVariant === 'restricted'
                      ? t('empty.restrictedDesc')
                      : t('empty.unavailableDesc')
            }
            onClearFilters={
              emptyVariant === 'search'
                ? () => pushToast('已一键清空当前全部筛选条件', 'info')
                : undefined
            }
          />
        </div>

        <div className="dkf-pg-card" data-testid="temporal-resilience-lab">
          <div className="dkf-pg-card__title">
            7. 局部异常隔离、非阻断离线反馈与跨路由后台任务胶囊
          </div>

          <SectionErrorBoundary
            compact
            testId="temporal-section-error-boundary"
            onReset={() => setCrashMode('healthy')}
            onChunkError={() => {
              pushToast('检测到版本更新分包漂移，已触发防环保护并展示原位刷新入口', 'warning')
              return false
            }}
          >
            <CrashableDemoWidget
              crashMode={crashMode}
              onTriggerCrash={() => setCrashMode('runtime')}
              onTriggerChunkSkew={() => setCrashMode('chunk')}
            />
          </SectionErrorBoundary>

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <Button
              size="sm"
              variant={networkStatus === 'offline' ? 'primary' : 'secondary'}
              severity={networkStatus === 'offline' ? 'warning' : undefined}
              shape="capsule"
              leadingIcon={<WifiOff size={14} />}
              testId="temporal-toggle-offline-btn"
              onClick={() => setSimulatedOffline(!simulatedOffline)}
            >
              {networkStatus === 'offline' ? '恢复在线（看重连提示）' : '模拟网络离线断连'}
            </Button>

            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              leadingIcon={<Upload size={14} />}
              testId="temporal-spawn-bg-task-btn"
              onClick={handleLaunchBackgroundUpload}
            >
              推送后台上传任务到顶栏
            </Button>
          </div>

          <InlineAlert tone="info" title="外壳级跨端韧性">
            离线提示条在顶栏下方以 0fr ↔ 1fr 平滑呼吸展开且不打断输入；后台任务进度胶囊驻留外壳顶栏，切页到 /dev 或首页依然持续跟踪。
          </InlineAlert>
        </div>
      </div>
    </section>
  )
}
