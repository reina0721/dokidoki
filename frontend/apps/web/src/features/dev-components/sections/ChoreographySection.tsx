import { useAppShell } from '@dokidoki/app-shell'
import {
  AnimatedStateIcon,
  Badge,
  Button,
  COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES,
  CollapsibleRegion,
  CoverAtmosphereScope,
  CoverSceneArt,
  FluidCollection,
  FluidItem,
  HoldButton,
  InlineAlert,
  MorphSwap,
  PillSwitcher,
  Plus,
  RefreshCw,
  RollingNumber,
  SectionHeader,
  Segmented,
  Sparkles,
  Switch,
  ThumbCard,
  Trash2,
  Zap,
  runFluidTransition,
  useOptimisticToggle,
  useSpinDelay,
  type CoverSceneId,
  type ThumbCardGenre,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { useState } from 'react'
import type { PlaygroundSectionProps } from './shared.ts'

interface FluidSampleWork {
  readonly id: string
  readonly title: string
  readonly creator: string
  readonly genre: ThumbCardGenre
  readonly viewsText: string
  readonly duration?: string
  readonly pageCount?: number
  readonly readTimeText?: string
  readonly audioSpecText?: string
  readonly resumeProgress?: number
  readonly scene: CoverSceneId
  readonly badge: string
}

const INITIAL_FLUID_WORKS: readonly FluidSampleWork[] = [
  {
    id: 'fl-video',
    title: '海湾樱花列车 4K 手书正片',
    creator: '星野绘梨香',
    genre: 'video',
    viewsText: '12.8万',
    duration: '04:18',
    resumeProgress: 0.62,
    scene: 'sakura-train',
    badge: '视频',
  },
  {
    id: 'fl-illust',
    title: '盛夏积雨云水彩画集 · 全 18 页原图',
    creator: '白羽插画铺',
    genre: 'illustration',
    viewsText: '6.1万',
    pageCount: 18,
    scene: 'atelier-clouds',
    badge: '插画集',
  },
  {
    id: 'fl-article',
    title: '专栏：动画片头动态字卡的节奏与呼吸感拆解',
    creator: '澄空视觉组',
    genre: 'article',
    viewsText: '9.6万',
    readTimeText: '6 分钟阅读',
    scene: 'kinetic-poster',
    badge: '专栏',
  },
  {
    id: 'fl-audio',
    title: 'Starlight Reverie · 无损伴奏与分轨工程',
    creator: 'AoiSynth',
    genre: 'audio',
    viewsText: '8.4万',
    audioSpecText: 'Lossless · 03:52',
    scene: 'starlight-live',
    badge: '音频',
  },
]

export function ChoreographySection({ globalDisabled }: PlaygroundSectionProps) {
  const { isDark, effectiveSeedHex, pushToast } = useAppShell()

  // FluidCollection state
  const [fluidLayout, setFluidLayout] = useState<ThumbCardLayout>('grid')
  const [fluidItems, setFluidItems] = useState<readonly FluidSampleWork[]>(INITIAL_FLUID_WORKS)
  const [addedSeq, setAddedSeq] = useState(1)

  // MorphSwap & CollapsibleRegion state
  const [morphMode, setMorphMode] = useState<'draft' | 'syncing' | 'published'>('draft')
  const [collapseOpen, setCollapseOpen] = useState(true)

  // HoldButton state
  const [holdCount, setHoldCount] = useState(0)

  // SpinDelay anti-flicker demo state
  const [fastBusy, setFastBusy] = useState(false)
  const [slowBusy, setSlowBusy] = useState(false)
  const fastSpinnerVisible = useSpinDelay(fastBusy, { delayMs: 120, minDwellMs: 260 })
  const slowSpinnerVisible = useSpinDelay(slowBusy, { delayMs: 120, minDwellMs: 260 })

  // Optimistic toggle + rollback demo state
  const [committedLiked, setCommittedLiked] = useState(false)
  const [likeCount, setLikeCount] = useState(128)
  const [simulateRollback, setSimulateRollback] = useState(false)

  // RollingNumber odometer showcase state (compact count, page, timecode)
  const [odometerCompact, setOdometerCompact] = useState(128400)
  const [odometerSeconds, setOdometerSeconds] = useState(258)

  const formatCompactZh = (n: number) =>
    n >= 10000 ? `${(n / 10000).toFixed(1)}万` : n.toLocaleString('en-US')
  const formatClock = (totalSec: number) => {
    const safe = Math.max(0, totalSec)
    const mm = String(Math.floor(safe / 60)).padStart(2, '0')
    const ss = String(safe % 60).padStart(2, '0')
    return `${mm}:${ss}`
  }

  const optimisticLike = useOptimisticToggle({
    value: committedLiked,
    onCommit: async next => {
      await new Promise<void>(r => setTimeout(r, 260))
      if (simulateRollback) {
        throw new Error('network_timeout')
      }
      setCommittedLiked(next)
      setLikeCount(prev => (next ? prev + 1 : Math.max(0, prev - 1)))
    },
    onRollback: (_err, _attempted, retry) => {
      pushToast('点赞同步失败，已温和回退原状态', 'warning', {
        action: {
          label: '重试',
          onClick: retry,
        },
      })
    },
  })

  // CoverAtmosphereScope preset
  const [atmosphereId, setAtmosphereId] = useState<
    (typeof COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES)[number]['id']
  >('sakura')
  const activeAtmosphere =
    COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES.find(p => p.id === atmosphereId) ??
    COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES[0]

  const displayedLikes =
    optimisticLike.active === committedLiked
      ? likeCount
      : optimisticLike.active
        ? likeCount + 1
        : Math.max(0, likeCount - 1)

  const handleShuffle = () => {
    runFluidTransition(() => {
      setFluidItems(prev => (prev.length > 1 ? [...prev.slice(1), prev[0]!] : prev))
    }, 'dkf-fluid-reorder')
  }

  const handleAddFluidItem = () => {
    const seq = addedSeq
    setAddedSeq(s => s + 1)
    runFluidTransition(() => {
      setFluidItems(prev => [
        {
          id: `fl-extra-${seq}`,
          title: `新增灵感草稿 #${seq} · 像素星空速写`,
          creator: 'Pixel Harbor',
          genre: seq % 2 === 0 ? 'illustration' : 'video',
          viewsText: '刚刚发布',
          duration: seq % 2 === 0 ? undefined : '02:45',
          pageCount: seq % 2 === 0 ? 12 : undefined,
          scene: seq % 2 === 0 ? 'cafe-sketch' : 'chiptune-night',
          badge: seq % 2 === 0 ? '插画集' : '视频',
        },
        ...prev,
      ])
    }, 'dkf-fluid-mutate')
  }

  const handleRemoveFirstFluidItem = () => {
    if (fluidItems.length <= 1) return
    runFluidTransition(() => {
      setFluidItems(prev => prev.slice(1))
    }, 'dkf-fluid-mutate')
  }

  return (
    <section id="section-choreography" data-testid="section-choreography" className="dkf-pg-section">
      <SectionHeader
        icon={<Zap size={18} />}
        title="空间与状态编排、频次分级物理、乐观回滚与局部封面氛围"
        watermark="CHOREOGRAPHY"
        badge="6 项新架构原语"
      />

      <div className="dkf-pg-card">
        <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
          <span className="dkf-pg-card__title">
            1. React 19.3 FluidCollection（排序 / 增删 / 网格·列表·磁贴无缝滑移）与四体裁复合卡片
          </span>
          <div className="dkf-pg-row">
            <Button size="sm" variant="secondary" shape="capsule" disabled={globalDisabled} testId="fluid-shuffle-btn" onClick={handleShuffle}>
              <RefreshCw size={13} />
              <span>轮换排序</span>
            </Button>
            <Button size="sm" variant="secondary" shape="capsule" disabled={globalDisabled} testId="fluid-add-btn" onClick={handleAddFluidItem}>
              <Plus size={13} />
              <span>插入作品</span>
            </Button>
            <Button
              size="sm"
              variant="tertiary"
              shape="capsule"
              disabled={globalDisabled || fluidItems.length <= 1}
              testId="fluid-remove-btn"
              onClick={handleRemoveFirstFluidItem}
            >
              <Trash2 size={13} />
              <span>移除首项</span>
            </Button>
            <Segmented<ThumbCardLayout>
              size="sm"
              ariaLabel="编排列表视图"
              value={fluidLayout}
              testId="fluid-layout-segmented"
              onValueChange={next => {
                runFluidTransition(() => setFluidLayout(next), 'dkf-fluid-layout')
              }}
              options={[
                { id: 'grid', label: '网格' },
                { id: 'list', label: '列表' },
                { id: 'tile', label: '磁贴' },
              ]}
            />
          </div>
        </div>

        <FluidCollection scopeId="playground-fluid">
          <div className="dkf-video-grid" data-view={fluidLayout} data-testid="playground-fluid-grid">
            {fluidItems.map((item, idx) => (
              <FluidItem key={item.id} itemKey={item.id} index={idx}>
                <ThumbCard
                  layout={fluidLayout}
                  genre={item.genre}
                  testId={`fluid-card-${item.id}`}
                  cover={<CoverSceneArt scene={item.scene} />}
                  title={item.title}
                  description="四体裁复合插槽示例：主标题铺满整卡热区（零嵌套按钮），随容器宽度通过 @container 自动调优密度。"
                  creator={item.creator}
                  viewsText={item.viewsText}
                  duration={item.duration}
                  pageCount={item.pageCount}
                  readTimeText={item.readTimeText}
                  audioSpecText={item.audioSpecText}
                  resumeProgress={item.resumeProgress}
                  badge={item.badge}
                  onClick={() => pushToast(`打开作品：${item.title}`, 'info')}
                />
              </FluidItem>
            ))}
          </div>
        </FluidCollection>
      </div>

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">2. MorphSwap 微模糊状态融合 & CollapsibleRegion 内禀高度折叠</div>
          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <PillSwitcher<'draft' | 'syncing' | 'published'>
              size="sm"
              tone="soft"
              ariaLabel="状态融合演示"
              value={morphMode}
              onValueChange={setMorphMode}
              testId="playground-morph-segmented"
              options={[
                { id: 'draft', label: '本地草稿' },
                { id: 'syncing', label: '同步校验' },
                { id: 'published', label: '已上线' },
              ]}
            />
            <Badge
              tone={morphMode === 'published' ? 'success' : morphMode === 'syncing' ? 'soft' : 'neutral'}
              testId="playground-morph-badge"
            >
              <MorphSwap stateKey={morphMode} testId="playground-morph-swap">
                {morphMode === 'draft'
                  ? '待发布草稿'
                  : morphMode === 'syncing'
                    ? '云端同步中⋯⋯'
                    : '全站已公开'}
              </MorphSwap>
            </Badge>
          </div>

          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              testId="playground-collapsible-toggle"
              onClick={() => setCollapseOpen(v => !v)}
            >
              {collapseOpen ? '平滑收起提示横幅' : '平滑展开提示横幅'}
            </Button>
          </div>

          <CollapsibleRegion open={collapseOpen} testId="playground-collapsible-region">
            <InlineAlert tone="accent" title="平滑 0fr ↔ 1fr 高度呼吸容器">
              收起期间自动冻结最后一帧文案并施加 inert 隔绝键盘焦点，彻底告别条件卸载带来的 0ms 页面突跳。
            </InlineAlert>
          </CollapsibleRegion>
        </div>

        <div className="dkf-pg-card">
          <div className="dkf-pg-card__title">3. 按住蓄力 HoldButton、异步防频闪窗口与 0ms 乐观回滚</div>
          <div className="dkf-pg-row">
            <HoldButton
              holdDurationMs={750}
              severity="danger"
              variant="secondary"
              disabled={globalDisabled}
              leadingIcon={<Trash2 size={14} />}
              holdingLabel="继续按住确认清空⋯⋯"
              completedLabel="已清空"
              testId="playground-hold-btn"
              onHoldComplete={() => {
                setHoldCount(c => c + 1)
                pushToast('满蓄力确认完成！早松手不会误触发', 'success')
              }}
            >
              按住 0.75 秒清空队列
            </HoldButton>
            <Badge tone="neutral" testId="playground-hold-counter">
              已触发 <RollingNumber value={holdCount} /> 次
            </Badge>
          </div>

          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              testId="playground-fast-spin-btn"
              onClick={() => {
                setFastBusy(true)
                setTimeout(() => setFastBusy(false), 50)
              }}
            >
              50ms 极快请求（{fastSpinnerVisible ? '显圈' : '零闪圈'}）
            </Button>
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              testId="playground-slow-spin-btn"
              onClick={() => {
                setSlowBusy(true)
                setTimeout(() => setSlowBusy(false), 380)
              }}
            >
              380ms 慢请求（{slowSpinnerVisible ? '驻留加载中' : '空闲'}）
            </Button>
          </div>

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <Button
              size="sm"
              variant={optimisticLike.active ? 'primary' : 'secondary'}
              shape="capsule"
              testId="playground-optimistic-like-btn"
              leadingIcon={<AnimatedStateIcon kind="heart" active={optimisticLike.active} size={15} />}
              onClick={optimisticLike.toggle}
            >
              <RollingNumber
                value={displayedLikes}
                suffix=" 赞"
                testId="playground-optimistic-like-count"
              />
            </Button>
            <span className="dkf-pg-inline-switch">
              <Switch
                size="sm"
                checked={simulateRollback}
                onCheckedChange={setSimulateRollback}
                ariaLabel="模拟网络失败回滚"
                testId="playground-simulate-rollback-switch"
              />
              <span>模拟请求失败回滚</span>
            </span>
          </div>
        </div>
      </div>

      <div className="dkf-pg-card">
        <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
          <span className="dkf-pg-card__title">
            4. 局部钳制封面氛围 CoverAtmosphereScope（仅作用于当前容器，绝不染脏全局纯白画布）
          </span>
          <PillSwitcher<(typeof COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES)[number]['id']>
            size="sm"
            tone="chip"
            ariaLabel="封面主色测试"
            value={atmosphereId}
            onValueChange={setAtmosphereId}
            testId="playground-cover-scope-segmented"
            options={COVER_ATMOSPHERE_DIAGNOSTIC_SAMPLES.map(p => ({ id: p.id, label: p.label }))}
          />
        </div>

        <CoverAtmosphereScope
          coverHex={activeAtmosphere.hex}
          dark={isDark}
          fallbackSeedHex={effectiveSeedHex}
          testId="playground-cover-atmosphere-scope"
          style={{ padding: '18px 20px' }}
        >
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <span className="dkf-cover-scope__badge">
                <Sparkles size={12} />
                <span>局部钳制输入 {activeAtmosphere.hex.toUpperCase()}</span>
              </span>
              <div style={{ fontSize: '15px', fontWeight: 750, color: 'var(--dkf-text-1)' }}>
                {activeAtmosphere.label} · {activeAtmosphere.desc}
              </div>
            </div>
            <Badge tone="neutral">全局画布始终保持纯净底色</Badge>
          </div>
        </CoverAtmosphereScope>
      </div>

      <div className="dkf-pg-card" data-testid="playground-rolling-number-demo">
        <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
          <span className="dkf-pg-card__title">
            5. 滚轮翻牌数字原语 RollingNumber（紧凑播放量 · 时间码按增减方向纵向翻牌）
          </span>
          <div className="dkf-pg-row">
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              disabled={globalDisabled}
              testId="playground-rolling-dec"
              onClick={() => {
                setOdometerCompact(n => Math.max(1000, n - 1000))
                setOdometerSeconds(s => Math.max(0, s - 1))
              }}
            >
              -1 步进
            </Button>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              disabled={globalDisabled}
              testId="playground-rolling-inc"
              onClick={() => {
                setOdometerCompact(n => n + 1000)
                setOdometerSeconds(s => s + 1)
              }}
            >
              +1 步进
            </Button>
          </div>
        </div>
        <div className="dkf-pg-row" style={{ gap: '20px' }}>
          <Badge tone="soft">
            播放量{' '}
            <RollingNumber
              value={odometerCompact}
              formatted={formatCompactZh(odometerCompact)}
              testId="playground-rolling-compact"
            />
          </Badge>
          <Badge tone="neutral">
            时间码{' '}
            <RollingNumber
              value={odometerSeconds}
              formatted={formatClock(odometerSeconds)}
              testId="playground-rolling-timecode"
            />
          </Badge>
        </div>
      </div>
    </section>
  )
}
