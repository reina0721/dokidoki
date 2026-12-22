import { CommunityAppShell, useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  Accordion,
  AcrylicSurface,
  AlertDialog,
  AnimatedStateIcon,
  Autocomplete,
  Avatar,
  AvatarGroup,
  Badge,
  Bell,
  Bookmark,
  BrandLogo,
  Breadcrumb,
  Button,
  Calendar,
  CapsuleSlider,
  CheckCard,
  Checkbox,
  CheckboxGroup,
  ColorPicker,
  Combobox,
  ContextMenu,
  CopyButton,
  CountdownCodeButton,
  CoverSceneArt,
  Crop,
  DEFAULT_SEED_HEX,
  DatePicker,
  DateTimePicker,
  Dialog,
  Divider,
  Drawer,
  DropdownMenu,
  EmojiKaomojiPicker,
  EmptyState,
  ErrorState,
  Fab,
  Field,
  FileDropzone,
  Flyout,
  Gift,
  Grid,
  Heart,
  HoverCard,
  ImageCropper,
  ImageIcon,
  InlineAlert,
  Kbd,
  LayoutGrid,
  LayoutList,
  Lightbox,
  MessageCircle,
  MoreHorizontal,
  NumberField,
  OtpInput,
  PRESET_THEME_PALETTES,
  Pagination,
  Palette,
  PartyPopper,
  Play,
  Plus,
  ProgressBar,
  ProgressRing,
  RadioGroup,
  RefreshCw,
  RichCommentBox,
  ScrollArea,
  SectionHeader,
  Segmented,
  Select,
  Send,
  Share2,
  SkeletonAvatar,
  SkeletonText,
  SkeletonThumbCard,
  Slider,
  SlidersHorizontal,
  Smile,
  SoftIconButton,
  SortControl,
  Sparkles,
  Spoiler,
  StatusStage,
  Switch,
  TabBar,
  Tag,
  TagInput,
  TextField,
  Textarea,
  ThumbCard,
  ThumbsUp,
  TimecodePicker,
  ToggleButton,
  ToggleGroup,
  Tooltip,
  Trash2,
  UserPlus,
  Volume2,
  formatHexWithAlpha,
  formatTimecode,
  hexToHsl,
  hexToHsv,
  hexToRgbBytes,
  type CoverSceneId,
  type ImageCropResult,
  type LightboxItem,
  type MenuEntry,
  type SortDirection,
  type StatusStageCode,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES, type SupportedLocale } from '@dokidoki/i18n'
import { useEffect, useMemo, useState, type MouseEvent } from 'react'

type FamilySectionId =
  | 'actions'
  | 'forms'
  | 'selection'
  | 'navigation'
  | 'overlays'
  | 'feedback'
  | 'display'

const LOCALE_LABELS: Record<SupportedLocale, string> = {
  'zh-Hans': '简体中文',
  'zh-Hant': '繁體中文',
  en: 'English',
  ja: '日本語',
  ko: '한국어',
}

const CREATOR_OPTIONS = [
  { value: 'hoshino', label: '@星野绘梨香', subtitle: '手书动画 · 12.8万关注', keywords: ['anime', 'erika'] },
  { value: 'aoisynth', label: '@AoiSynth', subtitle: '合成器与独立电子乐 · 8.4万关注', keywords: ['music', 'synth'] },
  { value: 'shiraha', label: '@白羽插画铺', subtitle: '透明水彩与角色设定 · 6.1万关注', keywords: ['illust', 'art'] },
  { value: 'rhythm', label: '@律动观测站', subtitle: '音MAD与视觉剪辑 · 19.3万关注', keywords: ['otomad'] },
  { value: 'pixel', label: '@Pixel Harbor', subtitle: '独立像素音游制作组 · 7.2万关注', keywords: ['game', 'chiptune'] },
] as const

const STRESS_CREATOR_OPTIONS = [
  {
    value: 'hoshino',
    label: '@สวัสดีชาวโลก · น้ำใสไหลเย็นเห็นตัวปลา',
    subtitle: '泰语上下标组合字符零裁切行高检验',
    keywords: ['thai'],
  },
  {
    value: 'aoisynth',
    label: '@襫禰覕橾襪襱誽覽諄訓 · 鬱驫麤鸞',
    subtitle: '高笔画生僻汉字与多音节字形抗压',
    keywords: ['kanji'],
  },
  {
    value: 'shiraha',
    label: '@Donaudampfschifffahrtsgesellschaftskapitän',
    subtitle: '超长无空格德语复合词自适应换行检验',
    keywords: ['german'],
  },
] as const

const TAG_SUGGESTIONS = ['手书动画', '透明水彩', '原创编曲', '4K 60fps', '圣地巡礼', '独立音游'] as const
const ALL_SYNC_KEYS = ['timeline', 'danmakuGuard', 'remixLicense'] as const

const LIGHTBOX_GALLERY: readonly { id: string; title: string; subtitle: string; scene: CoverSceneId }[] = [
  {
    id: 'gal-sakura',
    title: '春风穿过海边高架线时的第十七封信 · 原画设定稿',
    subtitle: '星野绘梨香 · 3840 × 2160 · 透明水彩厚涂',
    scene: 'sakura-train',
  },
  {
    id: 'gal-clouds',
    title: '盛夏积雨云与草坡画架 · 光影色彩习作',
    subtitle: '白羽插画铺 · 3840 × 2160 · 清透光感研究',
    scene: 'atelier-clouds',
  },
  {
    id: 'gal-sea',
    title: '夏岛灯塔巡礼 · 午后海风与白帆分镜',
    subtitle: '凪砂映像 · 3840 × 2160 · 胶片色调',
    scene: 'summer-sea',
  },
]

export default function ComponentPlayground() {
  const {
    t,
    locale,
    setLocale,
    visualPrefs,
    effectiveSeedHex,
    isDark,
    toggleDarkMode,
    selectPalette,
    setAcrylicEnabled,
    setReducedMotion,
    openSettingsCenter,
    pushToast,
    promiseToast,
    toastPlacement,
    setToastPlacement,
    showAlert,
    confirm,
  } = useAppShell()

  const [activeNav, setActiveNav] = useState<ShellNavDestinationId>('discover')
  const [searchQuery, setSearchQuery] = useState('')
  const [activeFamily, setActiveFamily] = useState<FamilySectionId>('actions')
  const [globalDisabled, setGlobalDisabled] = useState(false)
  const [stressMode, setStressMode] = useState(false)
  const [pointerInfo, setPointerInfo] = useState<{ type: string; touchPoints: number }>({
    type: 'mouse / fine',
    touchPoints: 0,
  })

  // Toolbar co-linear baseline state
  const [barText, setBarText] = useState('星夜歌会 4K')
  const [barSelect, setBarSelect] = useState<'all' | 'video' | 'illust'>('all')
  const [barCreator, setBarCreator] = useState<string | null>('hoshino')
  const [barSeg, setBarSeg] = useState<'grid' | 'list'>('grid')
  const [barTimecode, setBarTimecode] = useState(135)

  // Family 1 state
  const [reactions, setReactions] = useState<readonly string[]>(['up', 'sakura'])
  const [alphaColor, setAlphaColor] = useState<string>(() => formatHexWithAlpha(DEFAULT_SEED_HEX, 0.82))
  const [logoCollapsed, setLogoCollapsed] = useState(false)
  const [animPlaying, setAnimPlaying] = useState(true)
  const [animHeart, setAnimHeart] = useState(true)
  const [animSaved, setAnimSaved] = useState(false)
  const [animVolume, setAnimVolume] = useState(true)

  // Family 2 state
  const [handleText, setHandleText] = useState('hoshino_erika')
  const [passwordText, setPasswordText] = useState('DokiSakura2026!')
  const [invalidSlug, setInvalidSlug] = useState('admin')
  const [otpCode, setOtpCode] = useState('28')
  const [commentDraft, setCommentDraft] = useState('这段海边列车驶过花瓣雨的分镜节奏太灵动了！ ')
  const [richComment, setRichComment] = useState(
    '高能空降 02:15 ！列车冲出隧道时的 **水彩体积光** 与 ||片尾第十七封回信彩蛋|| 太戳人了 @星野绘梨香 (≧∇≦)ﾉ',
  )
  const [chapterSeconds, setChapterSeconds] = useState(83)
  const [scheduleDate, setScheduleDate] = useState('2026-12-24')
  const [scheduleDateTime, setScheduleDateTime] = useState('2026-12-31T20:00')
  const [coinCount, setCoinCount] = useState(2)
  const [tags, setTags] = useState<string[]>(['手书动画', '原创编曲', '夏日海风'])
  const [pickedFile, setPickedFile] = useState<File | null>(null)

  // Family 3 state
  const [checkedSync, setCheckedSync] = useState<string[]>(['timeline', 'danmakuGuard'])
  const [selectedCards, setSelectedCards] = useState<readonly string[]>(['sakura-train', 'atelier-clouds'])
  const [autoplayOn, setAutoplayOn] = useState(true)
  const [hiResAudio, setHiResAudio] = useState(false)
  const [sponsorTier, setSponsorTier] = useState<'monthly' | 'season' | 'annual'>('season')
  const [quality, setQuality] = useState<'4k' | '1080p60' | '720p'>('1080p60')
  const [coCreator, setCoCreator] = useState<string | null>('hoshino')
  const [multiCreators, setMultiCreators] = useState<string[]>(['hoshino', 'aoisynth'])
  const [autoQuery, setAutoQuery] = useState('')
  const [volume, setVolume] = useState(68)
  const [pitchShift, setPitchShift] = useState(4)
  const [durationRange, setDurationRange] = useState<readonly [number, number]>([10, 75])
  const [danmakuOpacity, setDanmakuOpacity] = useState(62)

  // Family 4 state
  const [hTab, setHTab] = useState<'all' | 'video' | 'illust' | 'article' | 'locked'>('all')
  const [vTab, setVTab] = useState<'profile' | 'notifications' | 'privacy' | 'playback'>('notifications')
  const [viewMode, setViewMode] = useState<ThumbCardLayout>('grid')
  const [page3, setPage3] = useState(2)
  const [page6, setPage6] = useState(3)
  const [page99, setPage99] = useState(5)
  const [page1024, setPage1024] = useState(1020)
  const [sortBy, setSortBy] = useState<'hot' | 'newest' | 'favorites'>('hot')
  const [sortOrder, setSortOrder] = useState<SortDirection>('desc')
  const [accordionVariant, setAccordionVariant] = useState<'unified' | 'separated'>('unified')

  // Family 5 state
  const [dialogOpen, setDialogOpen] = useState(false)
  const [alertOpen, setAlertOpen] = useState(false)
  const [rightDrawerOpen, setRightDrawerOpen] = useState(false)
  const [bottomDrawerOpen, setBottomDrawerOpen] = useState(false)
  const [lastEmote, setLastEmote] = useState('(≧∇≦)ﾉ')
  const [rememberSpeed, setRememberSpeed] = useState(true)
  const [loopPlayback, setLoopPlayback] = useState(true)

  // Family 6 state
  const [progressIndeterminate, setProgressIndeterminate] = useState(false)
  const [progressValue, setProgressValue] = useState(68)
  const [ringSize, setRingSize] = useState(52)
  const [ringThickness, setRingThickness] = useState(5)
  const [bannerVisible, setBannerVisible] = useState(true)
  const [statusPreviewCode, setStatusPreviewCode] = useState<StatusStageCode>(404)

  // Family 7 state
  const [checkedTags, setCheckedTags] = useState<readonly string[]>(['sakura', 'synth'])
  const [editableTagLabel, setEditableTagLabel] = useState('点击原位改名标签')
  const [cropResult, setCropResult] = useState<ImageCropResult | null>(null)
  const [diagColor, setDiagColor] = useState(effectiveSeedHex)
  const [lightboxOpen, setLightboxOpen] = useState(false)
  const [lightboxIdx, setLightboxIdx] = useState(0)

  useEffect(() => {
    setDiagColor(effectiveSeedHex)
  }, [effectiveSeedHex])

  useEffect(() => {
    if (typeof window === 'undefined') return
    const coarse = window.matchMedia?.('(pointer: coarse)').matches ?? false
    setPointerInfo({
      type: coarse ? 'touch / coarse' : 'mouse / fine',
      touchPoints: typeof navigator !== 'undefined' ? (navigator.maxTouchPoints ?? 0) : 0,
    })
    const onPointerDown = (e: globalThis.PointerEvent) => {
      setPointerInfo({
        type: `${e.pointerType} (${e.pointerType === 'touch' ? 'coarse' : 'fine'})`,
        touchPoints: typeof navigator !== 'undefined' ? (navigator.maxTouchPoints ?? 0) : 0,
      })
    }
    window.addEventListener('pointerdown', onPointerDown, { passive: true })
    return () => window.removeEventListener('pointerdown', onPointerDown)
  }, [])

  const activeCreatorOptions = stressMode ? STRESS_CREATOR_OPTIONS : CREATOR_OPTIONS

  const familyTabs = useMemo(
    () =>
      [
        { id: 'actions', label: '动作与品牌' },
        { id: 'forms', label: '表单与时间' },
        { id: 'selection', label: '选择与滑条' },
        { id: 'navigation', label: '导航与分页' },
        { id: 'overlays', label: '浮层与抽屉' },
        { id: 'feedback', label: '通知与状态' },
        { id: 'display', label: '裁剪与色彩' },
      ] as const,
    [],
  )

  const dropdownItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        id: 'watch-later',
        label: '加入稍后再看',
        icon: <Bookmark size={15} />,
        shortcut: 'W',
        onSelect: () => pushToast('已收纳至稍后再看队列', 'success'),
      },
      {
        id: 'remember-speed',
        type: 'checkbox',
        label: '记忆倍速与音量偏好',
        checked: rememberSpeed,
        onCheckedChange: setRememberSpeed,
      },
      {
        id: 'color-submenu',
        type: 'submenu',
        label: '画面渲染与字幕轨',
        icon: <SlidersHorizontal size={15} />,
        items: [
          {
            id: 'sub-bilingual',
            label: '双语时间轴字幕',
            onSelect: () => pushToast('已切换为双语字幕轨', 'info'),
          },
          {
            id: 'sub-hdr',
            label: '高动态色彩增强',
            onSelect: () => pushToast('已开启色彩增强预览', 'success'),
          },
        ],
      },
      { id: 'sep-1', type: 'separator' },
      {
        id: 'not-interested',
        label: '减少此类推荐',
        icon: <Trash2 size={15} />,
        danger: true,
        onSelect: () => pushToast('将减少类似题材推荐', 'warning'),
      },
    ],
    [pushToast, rememberSpeed],
  )

  const playerContextItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        id: 'ctx-pip',
        label: '开启小窗悬浮连播',
        icon: <Play size={14} />,
        shortcut: 'P',
        onSelect: () => pushToast('已切换至画中画迷你悬浮窗', 'info'),
      },
      {
        id: 'ctx-loop',
        type: 'checkbox',
        label: '单集洗脑循环',
        icon: <RefreshCw size={14} />,
        checked: loopPlayback,
        onCheckedChange: setLoopPlayback,
      },
      {
        id: 'ctx-copy-time',
        label: '复制当前时间点空降链接',
        icon: <Share2 size={14} />,
        shortcut: '⌘ C',
        onSelect: () => pushToast('已复制 01:42 空降短链', 'success'),
      },
      { id: 'ctx-sep', type: 'separator' },
      {
        id: 'ctx-report',
        label: '反馈音画不同步',
        danger: true,
        onSelect: () => pushToast('已记录播放时间轴诊断反馈', 'warning'),
      },
    ],
    [loopPlayback, pushToast],
  )

  const lightboxItems = useMemo<readonly LightboxItem[]>(
    () =>
      LIGHTBOX_GALLERY.map(item => ({
        id: item.id,
        title: item.title,
        subtitle: item.subtitle,
        renderMedia: () => (
          <div style={{ width: '100%', aspectRatio: '16 / 9' }}>
            <CoverSceneArt scene={item.scene} />
          </div>
        ),
      })),
    [],
  )

  const diagRgb = useMemo(() => hexToRgbBytes(diagColor), [diagColor])
  const diagHsl = useMemo(() => hexToHsl(diagColor), [diagColor])
  const diagHsv = useMemo(() => hexToHsv(diagColor), [diagColor])

  const handleJumpFamily = (id: FamilySectionId) => {
    setActiveFamily(id)
    if (typeof document !== 'undefined') {
      document.getElementById(`section-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  }

  const handleThemeToggleClick = (e: MouseEvent<HTMLElement>) => {
    void toggleDarkMode({ x: e.clientX, y: e.clientY })
  }

  return (
    <CommunityAppShell
      activeNav={activeNav}
      onSelectNav={setActiveNav}
      searchQuery={searchQuery}
      onSearchQueryChange={setSearchQuery}
      onSearchSubmit={q => pushToast(`检索演示：${q}`, 'info')}
    >
      <div className="dkf-pg" data-testid="dev-components-stage">
        {/* Top Hero, Stress Mode Switch, Live Pointer Probe & Co-Linear Toolbar Audit */}
        <section className="dkf-pg-hero">
          <div className="dkf-pg-hero__top">
            <div>
              <Breadcrumb
                items={[
                  { id: 'home', label: t('nav.discover'), href: '/' },
                  { id: 'dev', label: '开发测试', href: '/dev' },
                  { id: 'playground', label: t('nav.devComponents') },
                ]}
              />
              <h1 className="dkf-pg-hero__title">DokiDoki 全生态组件与交互诊断实验室</h1>
              <p className="dkf-pg-hero__subtitle">
                收纳 7 大组件族共 60 项无框通透原语与交互实验室，覆盖点击空白钟摆摇晃弹窗、浮动斜标语义按钮、全组件跟色水波纹、双层裁切分段器、时间码滚轮、图像裁剪器与极端字形抗压核验。
              </p>
            </div>
            <div className="dkf-pg-row">
              <Badge tone="neutral" testId="playground-pointer-probe">
                指针：{pointerInfo.type} · 触点 {pointerInfo.touchPoints}
              </Badge>
              <Button variant="tertiary" shape="capsule" href="/dev">
                开发总控 /dev
              </Button>
              <Button
                variant="secondary"
                shape="capsule"
                leadingIcon={<Palette size={15} />}
                onClick={() => openSettingsCenter('appearance')}
              >
                {t('nav.appearance')}
              </Button>
              <Button
                variant="primary"
                shape="capsule"
                leadingIcon={<AnimatedStateIcon kind="sun-moon" active={isDark} size={15} />}
                data-testid="playground-theme-toggle"
                onClick={handleThemeToggleClick}
              >
                {isDark ? t('appearance.light') : t('appearance.dark')}
              </Button>
            </div>
          </div>

          <div className="dkf-pg-env-bar">
            <div className="dkf-pg-row">
              {PRESET_THEME_PALETTES.map(preset => (
                <Tag
                  key={preset.id}
                  checked={visualPrefs.paletteId === preset.id}
                  testId={`playground-palette-${preset.id}`}
                  onCheckedChange={() => selectPalette(preset.id)}
                >
                  {t(preset.labelKey)}
                </Tag>
              ))}
              <Flyout
                side="auto"
                align="start"
                trigger={
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    leadingIcon={<Palette size={14} />}
                    data-testid="playground-alpha-picker-trigger"
                  >
                    多空间透明拾色器
                  </Button>
                }
              >
                <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                  <div style={{ fontSize: '12.5px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                    2D 光谱 · HSB / HSL / RGB 三模式与不透明度
                  </div>
                  <ColorPicker
                    enableAlpha
                    showPresets
                    value={alphaColor}
                    onValueChange={setAlphaColor}
                  />
                </div>
              </Flyout>
            </div>

            <div className="dkf-pg-row">
              <Select
                size="sm"
                ariaLabel={t('common.language')}
                value={locale}
                onValueChange={next => setLocale(next)}
                options={SUPPORTED_LOCALES.map(code => ({
                  value: code,
                  label: LOCALE_LABELS[code],
                }))}
              />
              <span className="dkf-pg-inline-switch">
                <Switch
                  size="sm"
                  ariaLabel={t('appearance.frostedGlass')}
                  checked={visualPrefs.acrylicEnabled}
                  onCheckedChange={setAcrylicEnabled}
                />
                <span>{t('appearance.frostedGlass')}</span>
              </span>
              <span className="dkf-pg-inline-switch">
                <Switch
                  size="sm"
                  ariaLabel={t('appearance.reducedMotion')}
                  checked={visualPrefs.reducedMotion}
                  onCheckedChange={setReducedMotion}
                />
                <span>{t('appearance.reducedMotion')}</span>
              </span>
              <span className="dkf-pg-inline-switch">
                <Switch
                  size="sm"
                  testId="playground-stress-switch"
                  ariaLabel="极端字形抗压模式"
                  checked={stressMode}
                  onCheckedChange={setStressMode}
                />
                <span>极端字形抗压</span>
              </span>
              <span className="dkf-pg-inline-switch">
                <Switch
                  size="sm"
                  testId="playground-global-disabled-switch"
                  ariaLabel="全局禁用预览"
                  checked={globalDisabled}
                  onCheckedChange={setGlobalDisabled}
                />
                <span>全局禁用态</span>
              </span>
            </div>
          </div>

          {/* 38px Co-Linear Toolbar Baseline Strip */}
          <div className="dkf-pg-colinear-bar" data-testid="playground-colinear-toolbar">
            <Button size="md" variant="primary" disabled={globalDisabled} testId="colinear-btn">
              38px 按钮
            </Button>
            <div style={{ width: '176px' }}>
              <TextField
                size="md"
                value={barText}
                onValueChange={setBarText}
                disabled={globalDisabled}
                testId="colinear-textfield"
              />
            </div>
            <Select
              size="md"
              value={barSelect}
              onValueChange={setBarSelect}
              disabled={globalDisabled}
              ariaLabel="共线分区下拉"
              testId="colinear-select"
              options={[
                { value: 'all', label: '全部体裁' },
                { value: 'video', label: '视频稿件' },
                { value: 'illust', label: '插画图集' },
              ]}
            />
            <div style={{ width: '204px' }}>
              <Combobox
                size="md"
                items={activeCreatorOptions}
                value={barCreator}
                onValueChange={setBarCreator}
                disabled={globalDisabled}
                ariaLabel="共线联想选择"
                testId="colinear-combobox"
              />
            </div>
            <Segmented
              size="md"
              ariaLabel="共线分段器"
              value={barSeg}
              onValueChange={setBarSeg}
              disabled={globalDisabled}
              testId="colinear-segmented"
              options={[
                { id: 'grid', label: '网格' },
                { id: 'list', label: '列表' },
              ]}
            />
            <TimecodePicker
              size="md"
              valueSeconds={barTimecode}
              onValueSecondsChange={setBarTimecode}
              disabled={globalDisabled}
              testId="colinear-timecode"
            />
          </div>
        </section>

        {/* Sticky 7-Family Jump Rail */}
        <AcrylicSurface tier="floating" radius="lg" className="dkf-pg-sticky-nav">
          <TabBar
            testId="playground-family-tabs"
            ariaLabel="组件族导航"
            items={familyTabs}
            value={activeFamily}
            onValueChange={handleJumpFamily}
          />
        </AcrylicSurface>

        {/* ================================================================
            FAMILY 1: Actions, BrandLogo & AnimatedStateIcon
            ================================================================ */}
        <section id="section-actions" data-testid="section-actions" className="dkf-pg-section">
          <SectionHeader
            icon={<Sparkles size={18} />}
            title="动作触发、动态品牌字标与状态过渡图标"
            watermark="ACTIONS"
            badge="8 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">单一三级词表（primary / secondary / tertiary）× 四级语义 × 保宽异步</div>
              <div className="dkf-pg-row">
                <Button variant="primary" disabled={globalDisabled}>
                  {stressMode ? 'สวัสดี · 主要强调' : '主要强调'}
                </Button>
                <Button variant="primary" severity="success" disabled={globalDisabled}>
                  发布成功
                </Button>
                <Button
                  variant="primary"
                  severity="warning"
                  disabled={globalDisabled}
                  testId="playground-warning-emblem-btn"
                >
                  限流提醒
                </Button>
                <Button
                  variant="primary"
                  severity="danger"
                  disabled={globalDisabled}
                  testId="playground-danger-emblem-btn"
                >
                  高危移除
                </Button>
              </div>

              <div className="dkf-pg-row">
                <Button variant="secondary" disabled={globalDisabled}>
                  次要轻底
                </Button>
                <Button variant="secondary" severity="success" disabled={globalDisabled}>
                  已通过
                </Button>
                <Button variant="secondary" severity="warning" disabled={globalDisabled}>
                  待复核
                </Button>
                <Button variant="secondary" severity="danger" disabled={globalDisabled}>
                  撤回稿件
                </Button>
              </div>

              <div className="dkf-pg-row">
                <Button variant="tertiary" size="sm" disabled={globalDisabled}>
                  紧凑 32px
                </Button>
                <Button variant="tertiary" size="md" leadingIcon={<Send size={14} />} disabled={globalDisabled}>
                  标准 38px
                </Button>
                <Button variant="primary" size="lg" shape="capsule" disabled={globalDisabled}>
                  胶囊 44px
                </Button>
                <Button variant="secondary" loading>
                  静态加载态
                </Button>
                <Button
                  variant="primary"
                  disabled={globalDisabled}
                  testId="playground-async-btn"
                  onAsyncClick={async () => {
                    await new Promise<void>(r => setTimeout(r, 420))
                    pushToast('异步提交完成，按钮宽度全程零跳动', 'success')
                  }}
                >
                  点击实测保宽异步
                </Button>
              </div>

              <Divider label="流星品牌字标折叠展开 & 矢量状态动效图标" />

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <div className="dkf-pg-row">
                  <BrandLogo collapsed={logoCollapsed} showStripes testId="playground-brand-logo" />
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    testId="playground-brand-collapse-btn"
                    onClick={() => setLogoCollapsed(v => !v)}
                  >
                    {logoCollapsed ? '展开字标' : '折叠字标'}
                  </Button>
                </div>

                <div className="dkf-pg-row">
                  <SoftIconButton
                    size="sm"
                    active={animPlaying}
                    label="播放或暂停状态图标"
                    onClick={() => setAnimPlaying(v => !v)}
                  >
                    <AnimatedStateIcon kind="play-pause" active={animPlaying} />
                  </SoftIconButton>
                  <SoftIconButton
                    size="sm"
                    active={animHeart}
                    label="喜爱状态图标"
                    onClick={() => setAnimHeart(v => !v)}
                  >
                    <AnimatedStateIcon kind="heart" active={animHeart} />
                  </SoftIconButton>
                  <SoftIconButton
                    size="sm"
                    active={animSaved}
                    label="收藏状态图标"
                    onClick={() => setAnimSaved(v => !v)}
                  >
                    <AnimatedStateIcon kind="bookmark" active={animSaved} />
                  </SoftIconButton>
                  <SoftIconButton
                    size="sm"
                    active={animVolume}
                    label="音量状态图标"
                    onClick={() => setAnimVolume(v => !v)}
                  >
                    <AnimatedStateIcon kind="volume" active={animVolume} />
                  </SoftIconButton>
                </div>
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">五彩纸屑礼花、双层锁宽 CopyButton、软图标角标、表态组与悬浮按钮</div>
              <div className="dkf-pg-row">
                <Button
                  variant="primary"
                  shape="capsule"
                  confetti
                  disabled={globalDisabled}
                  leadingIcon={<PartyPopper size={16} />}
                  testId="playground-confetti-btn"
                  onClick={() => pushToast('恭喜达成创作者百粉里程碑！', 'success')}
                >
                  放礼花庆祝
                </Button>

                <CopyButton
                  text="https://dokidoki.moe/v/DK1x9A2k"
                  label="复制"
                  copiedLabel="已复制完整分享短链"
                  disabled={globalDisabled}
                  testId="playground-copy-btn"
                />

                <Fab
                  extended
                  icon={<Plus size={20} />}
                  label="发布动态"
                  disabled={globalDisabled}
                  onClick={() => pushToast('打开发布动态创作面板', 'info')}
                />
                <Fab
                  icon={<Sparkles size={20} />}
                  label="快捷灵感"
                  disabled={globalDisabled}
                  onClick={() => pushToast('已记录一条创作灵感', 'success')}
                />
              </div>

              <div className="dkf-pg-row">
                <SoftIconButton size="sm" label="喜欢" disabled={globalDisabled}>
                  <Heart size={16} />
                </SoftIconButton>
                <SoftIconButton size="md" active label="已收藏" disabled={globalDisabled}>
                  <Bookmark size={18} />
                </SoftIconButton>
                <SoftIconButton size="md" badgeDot label="新动态红点" disabled={globalDisabled}>
                  <Sparkles size={18} />
                </SoftIconButton>
                <SoftIconButton size="lg" badgeCount={12} label="消息通知" disabled={globalDisabled}>
                  <Bell size={20} />
                </SoftIconButton>
                <SoftIconButton size="md" badgeCount={128} label="爆满通知" disabled={globalDisabled}>
                  <MessageCircle size={18} />
                </SoftIconButton>
                <SoftIconButton size="md" severity="danger" label="移除" disabled={globalDisabled}>
                  <Trash2 size={18} />
                </SoftIconButton>
              </div>

              <ToggleGroup
                multiple
                value={reactions}
                onValueChange={setReactions}
                disabled={globalDisabled}
                ariaLabel="社区互动表态"
                testId="playground-reaction-group"
              >
                <ToggleButton value="up">
                  <ThumbsUp size={13} />
                  <span>赞同 128</span>
                </ToggleButton>
                <ToggleButton value="sakura">🌸 花瓣 64</ToggleButton>
                <ToggleButton value="star">✨ 惊艳 32</ToggleButton>
                <ToggleButton value="gift">
                  <Gift size={13} />
                  <span>充电 19</span>
                </ToggleButton>
              </ToggleGroup>
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 2: Form Fields, DateTime/Timecode, OTP, TagInput & RichCommentBox
            ================================================================ */}
        <section id="section-forms" data-testid="section-forms" className="dkf-pg-section">
          <SectionHeader
            icon={<Calendar size={18} />}
            title="全链路 Field 绑定、时间码/日期滚轮、多标签联想与富文本微排版"
            watermark="FORMS & TIME"
            badge="10 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <Field
                label="创作者主页标识（点击标题自动聚焦输入框）"
                required
                description="支持字母、数字与下划线"
                counter={`${handleText.length}/24`}
              >
                <TextField
                  value={handleText}
                  onValueChange={setHandleText}
                  prefix="dokidoki.moe/@"
                  maxLength={24}
                  disabled={globalDisabled}
                  clearLabel={t('common.clearInput')}
                  trailingAction={
                    <EmojiKaomojiPicker
                      onSelect={token => setHandleText(prev => `${prev}${token}`.slice(0, 24))}
                      trigger={
                        <SoftIconButton size="sm" label="插入表情" style={{ width: '26px', height: '26px' }}>
                          <Smile size={14} />
                        </SoftIconButton>
                      }
                    />
                  }
                />
              </Field>

              <div className="dkf-pg-grid-2">
                <Field label="账号安全密码">
                  <TextField
                    type="password"
                    value={passwordText}
                    onValueChange={setPasswordText}
                    disabled={globalDisabled}
                    showPasswordLabel={t('common.showPassword')}
                    hidePasswordLabel={t('common.hidePassword')}
                    testId="playground-password-field"
                  />
                </Field>

                <Field label="保留短链校验（自动传导红底条 + 内联气泡）" required error="该系统保留标识不可注册">
                  <TextField
                    size="md"
                    showInlineErrorIcon
                    value={invalidSlug}
                    onValueChange={setInvalidSlug}
                    suffix=".moe"
                    disabled={globalDisabled}
                    testId="playground-invalid-field"
                  />
                </Field>
              </div>

              <div className="dkf-pg-grid-3">
                <Field label={`章节时间码（${formatTimecode(chapterSeconds)}）`}>
                  <TimecodePicker
                    valueSeconds={chapterSeconds}
                    onValueSecondsChange={setChapterSeconds}
                    disabled={globalDisabled}
                    testId="playground-timecode-picker"
                  />
                </Field>

                <Field label="纪念日选择（日历/滚轮）">
                  <DatePicker
                    locale={locale}
                    value={scheduleDate}
                    onValueChange={setScheduleDate}
                    disabled={globalDisabled}
                    testId="playground-date-picker"
                  />
                </Field>

                <Field label="定时投稿排期">
                  <DateTimePicker
                    locale={locale}
                    value={scheduleDateTime}
                    onValueChange={setScheduleDateTime}
                    disabled={globalDisabled}
                    testId="playground-datetime-picker"
                  />
                </Field>
              </div>

              <Field label="六位安全验证码（支持整串粘贴与倒计时重发）">
                <div className="dkf-otp-row">
                  <OtpInput
                    value={otpCode}
                    onValueChange={setOtpCode}
                    disabled={globalDisabled}
                    testId="playground-otp"
                    onValueComplete={code => pushToast(`验证码输入完成：${code}`, 'success')}
                  />
                  <CountdownCodeButton
                    cooldownSeconds={60}
                    sendLabel={t('common.sendCode')}
                    resendLabel={t('common.resendCode')}
                    disabled={globalDisabled}
                    testId="playground-send-code-btn"
                    onSendCode={async () => {
                      await new Promise<void>(r => setTimeout(r, 260))
                      pushToast('验证码已发送至绑定邮箱', 'info')
                    }}
                  />
                </div>
              </Field>
            </div>

            <div className="dkf-pg-card">
              <Field label="社区评论富文本微排版框（粗斜体 / 黑幕 / @提及 / 时间码空降 / 实时预览）">
                <RichCommentBox
                  value={richComment}
                  onValueChange={setRichComment}
                  mentionOptions={activeCreatorOptions}
                  disabled={globalDisabled}
                  testId="playground-rich-comment"
                  onTimecodeClick={secs =>
                    pushToast(`已空降跳转至 ${formatTimecode(secs, false)}`, 'info')
                  }
                  onSubmit={text => {
                    pushToast(`已发布评论（${text.length} 字）`, 'success')
                  }}
                />
              </Field>

              <Field label="基础多行输入（自动长高 + 颜文字浮窗直插）">
                <Textarea
                  value={commentDraft}
                  onValueChange={setCommentDraft}
                  minRows={2}
                  maxRows={5}
                  maxLength={200}
                  disabled={globalDisabled}
                  testId="playground-textarea"
                  onSubmitShortcut={() => pushToast('已通过快捷键发送评论', 'success')}
                />
              </Field>

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <Field label="投币 / 电池数">
                  <NumberField
                    value={coinCount}
                    onValueChange={next => setCoinCount(next ?? 1)}
                    min={1}
                    max={99}
                    disabled={globalDisabled}
                    testId="playground-number-field"
                  />
                </Field>
                <div style={{ flex: 1, minWidth: '220px' }}>
                  <Field label="多标签编辑（候选联想 + 批量逗号粘贴 + 原位改名）">
                    <TagInput
                      tags={tags}
                      onTagsChange={setTags}
                      suggestions={TAG_SUGGESTIONS}
                      editableTags
                      disabled={globalDisabled}
                      testId="playground-tag-input"
                    />
                  </Field>
                </div>
              </div>

              <Field label="投稿封面或举证多图拖拽区">
                <FileDropzone
                  multiple
                  fileName={pickedFile?.name ?? null}
                  onFilesSelected={files => setPickedFile(files[0] ?? null)}
                  onClear={() => setPickedFile(null)}
                  hintText={t('common.dropFileHint')}
                  subHintText="支持 PNG / WebP / AVIF 高清多图网格预览，零外框柔和内衬"
                  rechooseLabel={t('common.rechooseFile')}
                  removeLabel={t('common.removeFile')}
                  disabled={globalDisabled}
                  testId="playground-dropzone"
                />
              </Field>
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 3: Selection, Combobox, Autocomplete & Bipolar Sliders
            ================================================================ */}
        <section id="section-selection" data-testid="section-selection" className="dkf-pg-section">
          <SectionHeader
            icon={<SlidersHorizontal size={18} />}
            title="全选/半选复选框、单选/多选联想检索与双极性零点滑条"
            watermark="SELECTION"
            badge="8 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">全选 / 半选（Indeterminate）双向联动与批量封面勾选卡</div>
              <CheckboxGroup
                value={checkedSync}
                allValues={ALL_SYNC_KEYS}
                onValueChange={setCheckedSync}
                disabled={globalDisabled}
                testId="playground-checkbox-group"
              >
                <Checkbox
                  parent
                  label="全选投稿发布联动项"
                  description="当前已勾选 2/3 子项时自动呈现柔和半选横杠态"
                  testId="playground-checkbox-parent"
                />
                <div style={{ paddingLeft: '22px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
                  <Checkbox value="timeline" label="同步推送至关注者动态时间线" testId="playground-checkbox-timeline" />
                  <Checkbox value="danmakuGuard" label="开启高能弹幕防剧透智能保护" testId="playground-checkbox-guard" />
                  <Checkbox value="remixLicense" label="允许社区同人二创与混音演绎" testId="playground-checkbox-remix" />
                </div>
              </CheckboxGroup>

              <div className="dkf-pg-grid-3">
                {(['sakura-train', 'atelier-clouds', 'starlight-live'] as const).map((scene, i) => {
                  const checked = selectedCards.includes(scene)
                  return (
                    <CheckCard
                      key={scene}
                      checked={checked}
                      disabled={globalDisabled}
                      testId={`playground-checkcard-${scene}`}
                      cover={<CoverSceneArt scene={scene} />}
                      title={`精选分镜 #0${i + 1}`}
                      onCheckedChange={next =>
                        setSelectedCards(prev =>
                          next ? [...prev, scene] : prev.filter(id => id !== scene),
                        )
                      }
                    />
                  )
                })}
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">无头 Combobox（单选 / 多选标签）与自由输入 Autocomplete</div>
              <div className="dkf-pg-row">
                <span className="dkf-pg-inline-switch">
                  <Switch checked={autoplayOn} onCheckedChange={setAutoplayOn} ariaLabel="自动连播" disabled={globalDisabled} />
                  <span>播单自动连播</span>
                </span>
                <span className="dkf-pg-inline-switch">
                  <Switch checked={hiResAudio} onCheckedChange={setHiResAudio} ariaLabel="无损音质" disabled={globalDisabled} />
                  <span>无损母带音轨</span>
                </span>
                <Select
                  value={quality}
                  onValueChange={setQuality}
                  disabled={globalDisabled}
                  ariaLabel="清晰度选择"
                  testId="playground-select-quality"
                  options={[
                    { value: '4k', label: stressMode ? '4K · สวัสดีชาวโลก' : '4K 臻彩高码率' },
                    { value: '1080p60', label: '1080P 60帧高帧率' },
                    { value: '720p', label: '720P 省流流畅' },
                  ]}
                />
              </div>

              <RadioGroup
                variant="cards"
                value={sponsorTier}
                onValueChange={setSponsorTier}
                disabled={globalDisabled}
                ariaLabel="创作者应援方案"
                testId="playground-radio-cards"
                options={[
                  {
                    value: 'monthly',
                    label: '月度星光应援',
                    description: '解锁专属粉丝徽章与高清壁纸原档',
                    badge: <Badge tone="soft">¥12</Badge>,
                  },
                  {
                    value: 'season',
                    label: '季度连载通行证',
                    description: '含先行分镜草稿集与限定动态头像框',
                    badge: <Badge>推荐</Badge>,
                  },
                  {
                    value: 'annual',
                    label: '年度制片伙伴',
                    description: '片尾鸣谢署名与周年纪念设定册',
                    badge: <Badge tone="warning">限定</Badge>,
                  },
                ]}
              />

              <div className="dkf-pg-grid-2">
                <Field label="主创单选检索（Combobox）">
                  <Combobox
                    items={activeCreatorOptions}
                    value={coCreator}
                    onValueChange={setCoCreator}
                    emptyText={t('common.noMatches')}
                    disabled={globalDisabled}
                    testId="playground-combobox"
                  />
                </Field>

                <Field label="自由搜索建议（Autocomplete）">
                  <Autocomplete
                    value={autoQuery}
                    onValueChange={setAutoQuery}
                    onSubmit={q => pushToast(`自由提交：${q}`, 'info')}
                    disabled={globalDisabled}
                    testId="playground-autocomplete"
                    suggestions={[
                      { id: 's1', value: '手书动画分镜集', subtitle: '热门创作话题' },
                      { id: 's2', value: '透明水彩云层笔刷', subtitle: '插画技法教程' },
                      { id: 's3', value: '夜色合成器干声分轨', subtitle: '音频工程' },
                    ]}
                  />
                </Field>
              </div>

              <Field label="联合制作组多选 Chips（Combobox multiple）">
                <Combobox
                  multiple
                  items={activeCreatorOptions}
                  value={multiCreators}
                  onValueChange={setMultiCreators}
                  disabled={globalDisabled}
                  testId="playground-multi-combobox"
                />
              </Field>
            </div>
          </div>

          <div className="dkf-pg-card">
            <div className="dkf-pg-card__title">弹性滑条（缓冲段 / 双极性中心零点 -24..+24 / 双滑块区间 / 触屏长按与中键复位）与胶囊滑条</div>
            <div className="dkf-pg-grid-2">
              <Field label={`主音量（悬停预览 · 中键或长按复位 68%）：${volume}%`}>
                <Slider
                  value={volume}
                  onValueChange={setVolume}
                  resetValue={68}
                  buffered={[[0, 0.86]]}
                  tooltip="cursor"
                  formatValue={v => `${v}%`}
                  disabled={globalDisabled}
                  ariaLabel="主音量"
                  testId="playground-slider-buffered"
                />
              </Field>

              <Field label={`双极性音频变调（中心 0 半音双向展开 · 双击复位）：${pitchShift > 0 ? `+${pitchShift}` : pitchShift} st`}>
                <Slider
                  value={pitchShift}
                  onValueChange={setPitchShift}
                  min={-24}
                  max={24}
                  origin={0}
                  resetValue={0}
                  formatValue={v => `${v > 0 ? `+${v}` : v} st`}
                  disabled={globalDisabled}
                  ariaLabel="音频变调"
                  testId="playground-slider-bipolar"
                />
              </Field>

              <Field label={`片长筛选区间：${durationRange[0]} – ${durationRange[1]} 分钟`}>
                <Slider
                  value={durationRange}
                  onValueChange={next => setDurationRange(next)}
                  min={0}
                  max={120}
                  step={5}
                  formatValue={v => `${v}m`}
                  disabled={globalDisabled}
                  ariaLabel="时长区间"
                  testId="playground-slider-range"
                />
              </Field>

              <Field label="弹幕不透明度（双层裁切跨交界线实时反白）">
                <CapsuleSlider
                  label="弹幕不透明度"
                  value={danmakuOpacity}
                  onValueChange={setDanmakuOpacity}
                  resetValue={80}
                  disabled={globalDisabled}
                  testId="playground-capsule-slider"
                />
              </Field>
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 4: Navigation, Real-Measured Pagination & Unified Accordion
            ================================================================ */}
        <section id="section-navigation" data-testid="section-navigation" className="dkf-pg-section">
          <SectionHeader
            icon={<LayoutGrid size={18} />}
            title="自适应页签、实测滑块四位数分页器、翻转排序与一体式无框手风琴"
            watermark="NAVIGATION"
            badge="7 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">带角标水平 / 垂直 TabBar、三态视图分段器与翻转排序条</div>
              <TabBar
                ariaLabel="投稿体裁分栏"
                value={hTab}
                onValueChange={id => setHTab(id)}
                items={[
                  { id: 'all', label: stressMode ? 'สวัสดี · 全部动态' : '全部动态', badge: 42 },
                  { id: 'video', label: '视频稿件', badge: 18 },
                  { id: 'illust', label: '插画图集', icon: <ImageIcon size={14} /> },
                  { id: 'article', label: '专栏长文' },
                  { id: 'locked', label: '内测专区', disabled: true },
                ]}
              />

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <Segmented<ThumbCardLayout>
                  ariaLabel="视图排版模式"
                  value={viewMode}
                  onValueChange={setViewMode}
                  disabled={globalDisabled}
                  testId="playground-view-segmented"
                  options={[
                    { id: 'list', label: '列表', icon: <LayoutList size={14} /> },
                    { id: 'grid', label: '网格', icon: <LayoutGrid size={14} /> },
                    { id: 'tile', label: '磁贴', icon: <Grid size={14} /> },
                  ]}
                />

                <SortControl
                  sortBy={sortBy}
                  sortOrder={sortOrder}
                  disabled={globalDisabled}
                  testId="playground-sort"
                  onSortChange={(id, order) => {
                    setSortBy(id)
                    setSortOrder(order)
                  }}
                  options={[
                    { id: 'hot', label: '综合热度' },
                    { id: 'newest', label: '发布时间' },
                    { id: 'favorites', label: '最多收藏' },
                  ]}
                />
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '168px 1fr', gap: '14px', alignItems: 'start' }}>
                <TabBar
                  orientation="vertical"
                  ariaLabel="设置中心垂直页签"
                  value={vTab}
                  onValueChange={id => setVTab(id)}
                  items={[
                    { id: 'profile', label: '个人资料' },
                    { id: 'notifications', label: '消息聚合', badge: 5 },
                    { id: 'privacy', label: '隐私与拉黑' },
                    { id: 'playback', label: '播放与弹幕' },
                  ]}
                />
                <ScrollArea maxHeight={148} className="dkf-pg-scroll-box">
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', fontSize: '13px' }}>
                    {[
                      '00:18 · 第一幕海风与远景鸥鸟环境音渐入',
                      '00:54 · 副歌合成器琶音切入，高密度应援弹幕预警',
                      '01:36 · 海边高架列车擦肩而过慢镜头帧率解析',
                      '02:15 · 透明水彩云层叠色笔刷参数附注',
                      '03:04 · 尾奏木吉他独奏与制作人员鸣谢名单',
                      '03:48 · 彩蛋分镜草稿与下期连载预告',
                    ].map(line => (
                      <div key={line} style={{ padding: '6px 10px', borderRadius: '8px', backgroundColor: 'var(--dkf-inset-bg)' }}>
                        {line}
                      </div>
                    ))}
                  </div>
                </ScrollArea>
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">实测滑块多边界分页器（含 1024 四位页码、省略号快跳与直输跳页）与一体式无框手风琴</div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                <div className="dkf-pg-row">
                  <Pagination
                    page={1}
                    totalPages={1}
                    onPageChange={() => {}}
                    disabled={globalDisabled}
                    testId="playground-pagination-1"
                  />
                  <Pagination
                    page={page3}
                    totalPages={3}
                    onPageChange={setPage3}
                    disabled={globalDisabled}
                    testId="playground-pagination-3"
                  />
                </div>
                <Pagination
                  page={page6}
                  totalPages={6}
                  onPageChange={setPage6}
                  disabled={globalDisabled}
                  testId="playground-pagination-6"
                />
                <Pagination
                  page={page99}
                  totalPages={99}
                  onPageChange={setPage99}
                  disabled={globalDisabled}
                  testId="playground-pagination-99"
                />
                <Pagination
                  page={page1024}
                  totalPages={1024}
                  onPageChange={setPage1024}
                  disabled={globalDisabled}
                  testId="playground-pagination-1024"
                />
              </div>

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <span style={{ fontSize: '12.5px', fontWeight: 650, color: 'var(--dkf-text-2)' }}>
                  无框手风琴容器样式
                </span>
                <Segmented<'unified' | 'separated'>
                  size="sm"
                  ariaLabel="手风琴容器形态"
                  value={accordionVariant}
                  onValueChange={setAccordionVariant}
                  options={[
                    { id: 'unified', label: '一体式浮层' },
                    { id: 'separated', label: '独立分卡' },
                  ]}
                />
              </div>

              <Accordion
                variant={accordionVariant}
                defaultValue={['ep-notes']}
                disabled={globalDisabled}
                testId="playground-accordion"
                items={[
                  {
                    id: 'ep-notes',
                    title: '制作手记与分集时间轴说明（展开项通栏柔光高亮）',
                    content: '全片共绘制 142 张原画卡，背景采用纯手工水彩扫描后叠加柔和体积光，零生硬黑线勾边。',
                  },
                  {
                    id: 'bgm-credits',
                    title: '配乐授权与同人二创共享协议',
                    content: '遵循署名-非商业性使用共享规范，欢迎社区创作者下载干声分轨进行改编重混。',
                  },
                ]}
              />
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 5: Acrylic Overlays, 8-Way Placement Matrix, Drawer & Menus
            ================================================================ */}
        <section id="section-overlays" data-testid="section-overlays" className="dkf-pg-section">
          <SectionHeader
            icon={<Palette size={18} />}
            title="模态窗、阻尼抽屉、瞬发右键菜单与 8 方位碰撞翻转矩阵"
            watermark="OVERLAYS"
            badge="9 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">模态弹窗、安全确认框、Base UI 全方向阻尼抽屉与瞬发右键菜单</div>
              <div className="dkf-pg-row">
                <Button
                  variant="secondary"
                  disabled={globalDisabled}
                  testId="open-demo-dialog-btn"
                  onClick={() => setDialogOpen(true)}
                >
                  打开收藏夹编辑窗
                </Button>
                <Button
                  variant="primary"
                  severity="danger"
                  disabled={globalDisabled}
                  testId="open-alert-dialog-btn"
                  onClick={() => setAlertOpen(true)}
                >
                  高危删稿确认框
                </Button>
                <Button
                  variant="secondary"
                  disabled={globalDisabled}
                  testId="open-right-drawer-btn"
                  onClick={() => setRightDrawerOpen(true)}
                >
                  右侧连播抽屉
                </Button>
                <Button
                  variant="tertiary"
                  disabled={globalDisabled}
                  testId="open-bottom-drawer-btn"
                  onClick={() => setBottomDrawerOpen(true)}
                >
                  底部阻尼拖拽抽屉
                </Button>
              </div>

              <div className="dkf-pg-row">
                <EmojiKaomojiPicker
                  testId="playground-kaomoji-picker"
                  onSelect={token => {
                    setLastEmote(token)
                    pushToast(`已选择表情：${token}`, 'info')
                  }}
                  trigger={
                    <Button
                      variant="secondary"
                      shape="capsule"
                      leadingIcon={<Smile size={15} />}
                      testId="open-kaomoji-flyout-btn"
                    >
                      颜文字浮窗 {lastEmote}
                    </Button>
                  }
                />

                <DropdownMenu
                  items={dropdownItems}
                  testId="playground-dropdown-menu"
                  trigger={
                    <Button
                      variant="tertiary"
                      shape="capsule"
                      trailingIcon={<MoreHorizontal size={15} />}
                      testId="open-dropdown-menu-btn"
                    >
                      作品更多菜单
                    </Button>
                  }
                />
              </div>

              <ContextMenu items={playerContextItems} testId="playground-context-menu">
                <div data-testid="playground-context-stage" className="dkf-pg-context-zone">
                  <Volume2 size={18} style={{ color: 'var(--dkf-accent)' }} />
                  <div>
                    <div style={{ fontSize: '13.5px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                      在此卡片区域点击鼠标右键（0ms 瞬时直出菜单）
                    </div>
                    <div style={{ fontSize: '12px', color: 'var(--dkf-text-2)' }}>
                      体验无延迟播放器右键快捷菜单、勾选竖条与键盘快捷键提示
                    </div>
                  </div>
                </div>
              </ContextMenu>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">8 方位自适应碰撞翻转气泡矩阵（0ms 热交接）与创作者悬浮名片</div>
              <div className="dkf-pg-placement-grid">
                <Tooltip content="左上对齐气泡（视口边缘自动翻转）" side="top" align="start" testId="tooltip-popup-top">
                  <Button variant="tertiary" size="sm" testId="tooltip-trigger-top">
                    上左 Top-Start
                  </Button>
                </Tooltip>
                <Tooltip content="正上方居中气泡" side="top" align="center">
                  <Button variant="tertiary" size="sm">
                    正上 Top
                  </Button>
                </Tooltip>
                <Tooltip content="右上对齐气泡" side="top" align="end">
                  <Button variant="tertiary" size="sm">
                    上右 Top-End
                  </Button>
                </Tooltip>
                <Tooltip content="左侧居中气泡：全屏沉浸观影 (F)" side="left">
                  <Button variant="tertiary" size="sm">
                    正左 Left
                  </Button>
                </Tooltip>
                <Flyout
                  side="auto"
                  trigger={
                    <Button variant="secondary" size="sm">
                      中心自适应浮窗
                    </Button>
                  }
                >
                  <div style={{ fontSize: '12.5px', maxWidth: '220px', color: 'var(--dkf-text-2)' }}>
                    自动测算上下左右剩余视口空间，空间不足时即时翻转朝向。
                  </div>
                </Flyout>
                <Tooltip content="右侧居中气泡：开启高能弹幕护盾" side="right">
                  <Button variant="tertiary" size="sm">
                    正右 Right
                  </Button>
                </Tooltip>
                <Tooltip content="左下对齐气泡：连续滑过 0ms 热交接" side="bottom" align="start" testId="tooltip-popup-bottom">
                  <Button variant="tertiary" size="sm" testId="tooltip-trigger-bottom">
                    下左 Bottom-Start
                  </Button>
                </Tooltip>
                <Tooltip content="正下方居中气泡" side="bottom" align="center">
                  <Button variant="tertiary" size="sm">
                    正下 Bottom
                  </Button>
                </Tooltip>
                <Tooltip content="右下对齐气泡" side="bottom" align="end">
                  <Button variant="tertiary" size="sm">
                    下右 Bottom-End
                  </Button>
                </Tooltip>
              </div>

              <div className="dkf-pg-context-zone" style={{ justifyContent: 'space-between' }}>
                <HoverCard
                  testId="playground-hover-card"
                  trigger={
                    <span
                      tabIndex={0}
                      data-testid="hover-card-trigger"
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '10px',
                        cursor: 'pointer',
                        padding: '4px 8px',
                        borderRadius: '99px',
                      }}
                    >
                      <Avatar fallback="星" illustrationSeed="pink" verified hasFrame />
                      <span>
                        <strong style={{ display: 'block', fontSize: '13.5px', color: 'var(--dkf-accent-text)' }}>
                          @星野绘梨香
                        </strong>
                        <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                          将鼠标悬停于头像昵称查看创作者资料卡
                        </span>
                      </span>
                    </span>
                  }
                >
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '10px' }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                        <Avatar size="lg" fallback="星" illustrationSeed="pink" verified hasFrame />
                        <div>
                          <div style={{ fontSize: '15px', fontWeight: 750 }}>星野绘梨香</div>
                          <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>独立手书动画师 · 认证创作者</div>
                        </div>
                      </div>
                      <Button
                        size="sm"
                        variant="primary"
                        shape="capsule"
                        leadingIcon={<UserPlus size={13} />}
                        onClick={() => pushToast('已关注 @星野绘梨香', 'success')}
                      >
                        关注
                      </Button>
                    </div>
                    <div style={{ fontSize: '12.5px', lineHeight: 1.5, color: 'var(--dkf-text-2)' }}>
                      专注于海滨列车、四季风物与透明水彩质感的短篇动画创作，每周六晚更新制作手记。
                    </div>
                  </div>
                </HoverCard>
              </div>
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 6: ToastStack, Progress, Skeleton & HTTP StatusStage
            ================================================================ */}
        <section id="section-feedback" data-testid="section-feedback" className="dkf-pg-section">
          <SectionHeader
            icon={<Bell size={18} />}
            title="悬停暂停叠卡通知、定值/不定态进度环、三态骨架屏与 HTTP 状态舞台"
            watermark="FEEDBACK"
            badge="8 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <span className="dkf-pg-card__title">四层反馈：钟摆摇晃 AlertModal、Confirm 与语义光晕叠卡 Toast</span>
                <Segmented<'bottom-right' | 'top-center'>
                  size="sm"
                  ariaLabel="Toast 显示方位"
                  value={toastPlacement}
                  onValueChange={setToastPlacement}
                  options={[
                    { id: 'bottom-right', label: '右下叠卡' },
                    { id: 'top-center', label: '顶部居中' },
                  ]}
                />
              </div>
              <div className="dkf-pg-row">
                <Button
                  size="sm"
                  variant="primary"
                  testId="open-swing-alert-btn"
                  onClick={() =>
                    void showAlert({
                      severity: 'info',
                      title: t('alert.defaultTitle'),
                      description: <em>没有内容。尝试点击弹窗外空白区域观察顶部轴心钟摆摇晃效果。</em>,
                      acknowledgeLabel: t('alert.acknowledge'),
                    })
                  }
                >
                  显示警告提示框（点空白摇晃）
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="warning"
                  testId="open-confirm-queue-btn"
                  onClick={() =>
                    void confirm({
                      severity: 'warning',
                      title: '确认覆盖当前草稿时间轴？',
                      description: '覆盖后将采用新导入的分镜节点；点击弹窗外空白处会触发摇晃提醒。',
                      confirmLabel: '确认覆盖',
                      cancelLabel: t('common.cancel'),
                    }).then(ok => pushToast(ok ? '已覆盖草稿时间轴' : '已保留原时间轴', ok ? 'success' : 'info'))
                  }
                >
                  Confirm 确认窗
                </Button>
                <Button
                  size="sm"
                  variant="tertiary"
                  onClick={() =>
                    void promiseToast(
                      new Promise<void>(resolve => setTimeout(resolve, 800)),
                      {
                        loading: '正在转码并校验音频峰值…',
                        success: '音频峰值校验通过~',
                        error: '转码校验异常',
                      },
                    )
                  }
                >
                  异步状态流转
                </Button>
              </div>
              <div className="dkf-pg-row">
                <Button
                  size="sm"
                  variant="secondary"
                  testId="toast-info-trigger"
                  onClick={() => pushToast('已为你同步上次观看到 02:18 的进度', 'info')}
                >
                  普通提示
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="success"
                  testId="toast-success-trigger"
                  onClick={() => pushToast('高清封面与分片校验已通过', 'success')}
                >
                  成功回执
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="warning"
                  testId="toast-warning-trigger"
                  onClick={() =>
                    pushToast(
                      '多行自适应高度检验：检测到当前移动网络出现短时抖动，已平滑切换至 720P 缓冲轨并在恢复后无缝切回 4K 原画',
                      'warning',
                    )
                  }
                >
                  多行警告提示
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="danger"
                  testId="toast-undo-trigger"
                  onClick={() =>
                    pushToast('已将《海边高架线》移出收藏夹', 'danger', {
                      action: {
                        label: t('common.undo'),
                        onClick: () => pushToast('已恢复收藏该作品', 'success'),
                      },
                    })
                  }
                >
                  带撤销动作
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  shape="capsule"
                  testId="burst-toasts-btn"
                  onClick={() => {
                    pushToast('第一条：草稿已自动保存至本地', 'info')
                    setTimeout(
                      () =>
                        pushToast(
                          '第二条（多行高度测算）：音频响度标准化与双声道峰值保护已完成校验，零重叠展开',
                          'success',
                        ),
                      60,
                    )
                    setTimeout(() => pushToast('第三条：悬停右下角自动冻结倒计时并展开全部通知', 'warning'), 120)
                  }}
                >
                  连发 3 层叠卡
                </Button>
              </div>

              {bannerVisible ? (
                <InlineAlert
                  tone="accent"
                  title="上次观看到 03:12"
                  onDismiss={() => setBannerVisible(false)}
                  action={
                    <Button size="sm" variant="primary" shape="capsule" onClick={() => pushToast('已跳转至 03:12 续播', 'info')}>
                      立即续播
                    </Button>
                  }
                >
                  检测到你在另一台设备有未看完的分镜解读，可一键无缝衔接播放。
                </InlineAlert>
              ) : null}

              <InlineAlert tone="success" title="分片极速秒传就绪">
                4K 60帧视频母带哈希校验完成，随时可定时排期发布。
              </InlineAlert>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">实时参数联动 ProgressRing & ProgressBar（定值 ↔ 双波浪不定态）</div>
              <div className="dkf-pg-row" style={{ gap: '20px' }}>
                <ProgressRing
                  value={progressIndeterminate ? null : progressValue}
                  size={ringSize}
                  thickness={ringThickness}
                  testId="playground-progress-ring-main"
                >
                  {progressIndeterminate ? null : `${progressValue}%`}
                </ProgressRing>
                <ProgressRing value={null} size={42} thickness={4} tone="success" ariaLabel="不定态加载环" />
                <ProgressRing value={84} size={42} thickness={4} tone="warning" />
                <ProgressRing value={36} size={42} thickness={4} tone="danger" />
                <span className="dkf-pg-inline-switch" style={{ marginLeft: 'auto' }}>
                  <Switch
                    checked={progressIndeterminate}
                    onCheckedChange={setProgressIndeterminate}
                    ariaLabel="切换不定状态"
                    testId="progress-indeterminate-switch"
                  />
                  <span>不定状态</span>
                </span>
              </div>

              <ProgressBar
                value={progressIndeterminate ? null : progressValue}
                height={7}
                showValueLabel
                testId="playground-progress-bar-main"
              />

              <div className="dkf-pg-grid-3">
                <Field label={`进度值：${progressValue}%`}>
                  <Slider value={progressValue} onValueChange={setProgressValue} disabled={progressIndeterminate} />
                </Field>
                <Field label={`环尺寸：${ringSize}px`}>
                  <Slider value={ringSize} min={28} max={76} onValueChange={setRingSize} />
                </Field>
                <Field label={`环粗细：${ringThickness}px`}>
                  <Slider value={ringThickness} min={2} max={10} step={0.5} onValueChange={setRingThickness} />
                </Field>
              </div>
            </div>
          </div>

          <div className="dkf-pg-grid-3">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">净灰零染脏 Skeleton 骨架占位（同步跟随三态视图）</div>
              <SkeletonThumbCard layout={viewMode} testId="playground-skeleton-card" />
              <div className="dkf-pg-row">
                <SkeletonAvatar size={38} />
                <div style={{ flex: 1 }}>
                  <SkeletonText lines={2} />
                </div>
              </div>
            </div>

            <EmptyState
              variant="search"
              title="没有找到符合筛选条件的作品"
              description="试试放宽时长区间或清除当前标签筛选条件，发现更多宝藏创作。"
              action={
                <Button variant="secondary" shape="capsule" onClick={() => pushToast('已重置全部筛选条件', 'info')}>
                  一键清除筛选
                </Button>
              }
            />

            <ErrorState
              title="实时评论流暂时连接超时"
              description="已为你保留刚才撰写的全部草稿内容，无需刷新整页即可原位重试。"
              retryLabel={t('common.retry')}
              testId="playground-error-state"
              onRetry={async () => {
                await new Promise<void>(r => setTimeout(r, 380))
                pushToast('评论流重连成功', 'success')
              }}
            />
          </div>

          <div className="dkf-pg-card">
            <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
              <span className="dkf-pg-card__title">全站异常与受挫恢复舞台 StatusStage（403 / 404 / 500 / 离线）</span>
              <Segmented<'403' | '404' | '500' | 'offline'>
                size="sm"
                ariaLabel="HTTP 状态码切换"
                value={String(statusPreviewCode) as '403' | '404' | '500' | 'offline'}
                onValueChange={val =>
                  setStatusPreviewCode(val === 'offline' ? 'offline' : (Number(val) as 403 | 404 | 500))
                }
                options={[
                  { id: '403', label: '403' },
                  { id: '404', label: '404' },
                  { id: '500', label: '500' },
                  { id: 'offline', label: 'Offline' },
                ]}
              />
            </div>
            <StatusStage
              code={statusPreviewCode}
              testId="playground-status-stage"
              title={
                statusPreviewCode === 403
                  ? t('status.403.title')
                  : statusPreviewCode === 500
                    ? t('status.500.title')
                    : statusPreviewCode === 'offline'
                      ? t('status.offline.title')
                      : t('status.404.title')
              }
              description={
                statusPreviewCode === 403
                  ? t('status.403.desc')
                  : statusPreviewCode === 500
                    ? t('status.500.desc')
                    : statusPreviewCode === 'offline'
                      ? t('status.offline.desc')
                      : t('status.404.desc')
              }
              action={
                <Button variant="primary" shape="capsule" onClick={() => pushToast('已触发状态舞台主恢复动作', 'info')}>
                  {t('status.backHome')}
                </Button>
              }
            />
          </div>
        </section>

        {/* ================================================================
            FAMILY 7: ImageCropper, Multi-Mode ThumbCard, Editable Tag & Color Lab
            ================================================================ */}
        <section id="section-display" data-testid="section-display" className="dkf-pg-section">
          <SectionHeader
            icon={<Crop size={18} />}
            title="交互式图像裁剪器、三态作品卡、原位可编辑标签、焦点缩放灯箱与色彩字阶诊断台"
            watermark="MEDIA & LABS"
            badge={233}
          />

          {/* Interactive ImageCropper Lab */}
          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">
                交互式图像裁剪器 ImageCropper（纯 CSS 棋盘格 · 8 点樱花控制柄 · 三分构图线 · 比例切换）
              </div>
              <ImageCropper
                defaultAspectPreset="16:9"
                testId="playground-image-cropper"
                onCropConfirm={res => {
                  setCropResult(res)
                  pushToast(`已完成 ${res.aspectPreset} 裁剪导出`, 'success')
                }}
              >
                <CoverSceneArt scene="sakura-train" />
              </ImageCropper>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <span className="dkf-pg-card__title">三态作品卡片（列表 / 网格 / 磁贴）与裁剪产物实时预览</span>
                <Segmented<ThumbCardLayout>
                  size="sm"
                  ariaLabel="卡片三态切换"
                  value={viewMode}
                  onValueChange={setViewMode}
                  testId="playground-card-layout-switch"
                  options={[
                    { id: 'list', label: '列表', icon: <LayoutList size={14} /> },
                    { id: 'grid', label: '网格', icon: <LayoutGrid size={14} /> },
                    { id: 'tile', label: '磁贴', icon: <Grid size={14} /> },
                  ]}
                />
              </div>

              <div
                className="dkf-video-grid"
                data-view={viewMode}
                data-testid="playground-card-showcase"
                style={viewMode === 'grid' ? { gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))' } : undefined}
              >
                <ThumbCard
                  layout={viewMode}
                  testId="playground-thumb-card-1"
                  cover={<CoverSceneArt scene="sakura-train" />}
                  title={stressMode ? 'สวัสดีชาวโลก · 春风穿过海边高架线时的第十七封信' : '【手书动画】春风穿过海边高架线时的第十七封信'}
                  description="142 张水彩原画扫描合成，记录海湾樱花雨午后光影。"
                  tags={['手书动画', '4K']}
                  creator="星野绘梨香"
                  viewsText="12.8万"
                  duration="04:18"
                  badge="动画"
                  onClick={() => pushToast('点击了三态演示卡片 #1', 'info')}
                />
                <ThumbCard
                  layout={viewMode}
                  testId="playground-thumb-card-2"
                  cover={<CoverSceneArt scene="starlight-live" />}
                  title="【原创曲】夜色星轨与不眠合成器 · Starlight Reverie"
                  description="双合成器琶音与清透人声叠录，附干声分轨下载。"
                  tags={['Synthpop', '原创曲']}
                  creator="AoiSynth"
                  viewsText="8.4万"
                  duration="03:52"
                  badge="音乐"
                  onClick={() => pushToast('点击了三态演示卡片 #2', 'info')}
                />
              </div>

              {cropResult?.previewDataUrl ? (
                <div className="dkf-pg-crop-output" data-testid="playground-crop-preview">
                  <img
                    src={cropResult.previewDataUrl}
                    alt="Cropped output preview"
                    className="dkf-pg-crop-output__img"
                  />
                  <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                    <strong>最近一次裁剪产物</strong>
                    <div className="dkf-tabular">
                      比例 {cropResult.aspectPreset} · 缩放 {Math.round(cropResult.zoom * 100)}% · 旋转 {cropResult.rotationDeg}°
                    </div>
                  </div>
                </div>
              ) : null}
            </div>
          </div>

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">五尺寸头像、原位可编辑动态 Tag、萌娘黑幕与 60fps 焦点缩放胶片条灯箱</div>
              <div className="dkf-pg-row">
                <Avatar size="xs" fallback="心" illustrationSeed="pink" />
                <Avatar size="sm" fallback="智" illustrationSeed="blue" online />
                <Avatar size="md" fallback="理" illustrationSeed="purple" verified />
                <Avatar size="lg" fallback="千" illustrationSeed="green" hasFrame verified interactive />
                <Avatar size="xl" fallback="纱" illustrationSeed="amber" hasFrame interactive />

                <div style={{ marginLeft: 'auto', display: 'flex', flexDirection: 'column', gap: '4px' }}>
                  <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>放映厅同场观众</span>
                  <AvatarGroup max={4} size="sm" testId="playground-avatar-group">
                    <Avatar size="sm" fallback="心" illustrationSeed="pink" />
                    <Avatar size="sm" fallback="智" illustrationSeed="blue" />
                    <Avatar size="sm" fallback="理" illustrationSeed="purple" />
                    <Avatar size="sm" fallback="千" illustrationSeed="green" />
                    <Avatar size="sm" fallback="纱" illustrationSeed="amber" />
                    <Avatar size="sm" fallback="麻" illustrationSeed="blue" />
                  </AvatarGroup>
                </div>
              </div>

              <Divider label="点击第一个胶囊可原位编辑文字 · 其余标签支持选中切换" />

              <div className="dkf-pg-row">
                <Tag
                  editable
                  disabled={globalDisabled}
                  testId="playground-editable-tag"
                  onEditCommit={next => {
                    setEditableTagLabel(next)
                    pushToast(`标签已原位更新为：${next}`, 'success')
                  }}
                >
                  {editableTagLabel}
                </Tag>

                {[
                  { id: 'sakura', label: '手书动画', original: true },
                  { id: 'synth', label: '合成器流行', original: false },
                  { id: 'watercolor', label: '透明水彩', original: false },
                ].map(item => (
                  <Tag
                    key={item.id}
                    checked={checkedTags.includes(item.id)}
                    original={item.original}
                    disabled={globalDisabled}
                    testId={`playground-tag-${item.id}`}
                    onCheckedChange={next =>
                      setCheckedTags(prev =>
                        next ? [...prev, item.id] : prev.filter(id => id !== item.id),
                      )
                    }
                  >
                    {item.label}
                  </Tag>
                ))}
                <Badge count={8} />
                <Badge count={256} max={99} tone="soft" />
              </div>

              <div style={{ fontSize: '13.5px', lineHeight: 1.85, color: 'var(--dkf-text-1)' }}>
                剧透防雷测试：列车最终停靠在{' '}
                <Spoiler testId="playground-spoiler-dark">
                  <ruby>
                    星野海岬<rt>ほしのみさき</rt>
                  </ruby>
                  第三站台
                </Spoiler>{' '}
                ，车票背面写着{' '}
                <Spoiler tone="accent" testId="playground-spoiler-accent">
                  明年樱花盛开时再见
                </Spoiler>
                。快捷键：<Kbd>/</Kbd> 搜索 · <Kbd>?</Kbd> 速查表 · <Kbd>Esc</Kbd> 退出灯箱。
              </div>

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between', paddingTop: '4px' }}>
                <span style={{ fontSize: '12.5px', fontWeight: 650, color: 'var(--dkf-text-2)' }}>
                  60fps 焦点缩放 + 边界钳制 + 底部胶片缩略图条灯箱
                </span>
                <Button
                  size="sm"
                  variant="primary"
                  shape="capsule"
                  testId="open-lightbox-btn"
                  onClick={() => {
                    setLightboxIdx(0)
                    setLightboxOpen(true)
                  }}
                >
                  打开看图灯箱
                </Button>
              </div>

              <div className="dkf-pg-grid-3">
                {LIGHTBOX_GALLERY.map((art, idx) => (
                  <div
                    key={art.id}
                    className="dkf-pg-gallery-thumb"
                    onClick={() => {
                      setLightboxIdx(idx)
                      setLightboxOpen(true)
                    }}
                  >
                    <div className="dkf-pg-gallery-thumb__art">
                      <CoverSceneArt scene={art.scene} />
                    </div>
                    <span className="dkf-pg-gallery-thumb__caption">{art.title}</span>
                  </div>
                ))}
              </div>
            </div>

            {/* Color Space & Tabular Typography Diagnostic Panel */}
            <div className="dkf-pg-card" data-testid="playground-color-font-lab">
              <div className="dkf-pg-card__title">
                多色彩空间（HSB / HSL / RGB）实时互转与等宽数字字阶诊断台
              </div>
              <div className="dkf-pg-diag-split">
                <ColorPicker
                  showPresets
                  showChannels
                  value={diagColor}
                  onValueChange={setDiagColor}
                  testId="playground-lab-color-picker"
                />

                <div className="dkf-pg-diag-metrics">
                  <div className="dkf-pg-diag-chip">
                    <span>HEX</span>
                    <strong className="dkf-tabular">{diagColor.toUpperCase()}</strong>
                  </div>
                  <div className="dkf-pg-diag-chip">
                    <span>RGB</span>
                    <strong className="dkf-tabular">
                      {diagRgb.r}, {diagRgb.g}, {diagRgb.b}
                    </strong>
                  </div>
                  <div className="dkf-pg-diag-chip">
                    <span>HSL</span>
                    <strong className="dkf-tabular">
                      {Math.round(diagHsl.h)}°, {Math.round(diagHsl.s * 100)}%, {Math.round(diagHsl.l * 100)}%
                    </strong>
                  </div>
                  <div className="dkf-pg-diag-chip">
                    <span>HSB</span>
                    <strong className="dkf-tabular">
                      {Math.round(diagHsv.h)}°, {Math.round(diagHsv.s * 100)}%, {Math.round(diagHsv.v * 100)}%
                    </strong>
                  </div>

                  <div className="dkf-pg-type-scale">
                    <div style={{ fontSize: '20px', fontWeight: 800 }}>
                      20px 舞台主标题 · <span className="dkf-tabular">128,490</span>
                    </div>
                    <div style={{ fontSize: '16.5px', fontWeight: 750 }}>
                      16.5px 章节标题 · <span className="dkf-tabular">00:02:15</span>
                    </div>
                    <div style={{ fontSize: '14px', fontWeight: 500, color: 'var(--dkf-text-2)' }}>
                      14px 社区正文与多语种混排 · 桜色の風 · <span className="dkf-tabular">99.98%</span>
                    </div>
                    <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                      12px 辅助时间码与计数元数据 · <span className="dkf-tabular">2026-12-22 20:30:00</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Live Overlay Instances */}
        <Dialog
          open={dialogOpen}
          onOpenChange={setDialogOpen}
          title="编辑精选播单信息"
          description="修改收藏夹标题与公开可见范围，所有块面保持零外框线与高透毛玻璃质感。"
          closeLabel={t('common.close')}
          testId="playground-demo-dialog"
          footer={
            <>
              <Button variant="tertiary" onClick={() => setDialogOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="primary"
                onClick={() => {
                  setDialogOpen(false)
                  pushToast('已保存播单设置', 'success')
                }}
              >
                {t('common.confirm')}
              </Button>
            </>
          }
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
            <Field label="播单名称" required>
              <TextField value="夏日海风与独立动画精选集" onValueChange={() => {}} />
            </Field>
            <Switch
              checked={true}
              onCheckedChange={() => {}}
              label="公开展示于个人空间主页"
              description="允许关注者订阅并在更新时收到聚合提醒"
            />
          </div>
        </Dialog>

        <AlertDialog
          open={alertOpen}
          onOpenChange={setAlertOpen}
          severity="danger"
          title="确认彻底删除该未发布草稿？"
          description="删除后本地分片断点缓存与分镜时间轴批注将一并释放，初始键盘焦点已安全锁定在「取消」按钮上。"
          cancelLabel={t('common.cancel')}
          confirmLabel="确认删除"
          testId="playground-alert-dialog"
          onConfirm={async () => {
            await new Promise<void>(r => setTimeout(r, 260))
            pushToast('草稿已安全移除', 'warning')
          }}
        />

        <Drawer
          open={rightDrawerOpen}
          onOpenChange={setRightDrawerOpen}
          side="right"
          title="稍后再看连播队列"
          description="共 3 部待看作品 · 支持手势右滑收起与跨路由迷你窗不断流播放"
          closeLabel={t('common.close')}
          testId="playground-right-drawer"
          footer={
            <Button variant="primary" shape="capsule" onClick={() => setRightDrawerOpen(false)}>
              完成编排
            </Button>
          }
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
            {LIGHTBOX_GALLERY.map((item, idx) => (
              <div
                key={item.id}
                style={{
                  display: 'flex',
                  gap: '10px',
                  alignItems: 'center',
                  padding: '8px',
                  borderRadius: '12px',
                  backgroundColor: 'var(--dkf-inset-bg)',
                }}
              >
                <div style={{ width: '88px', aspectRatio: '16 / 9', borderRadius: '8px', overflow: 'clip', flexShrink: 0 }}>
                  <CoverSceneArt scene={item.scene} />
                </div>
                <div style={{ minWidth: 0 }}>
                  <div style={{ fontSize: '13px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                    0{idx + 1}. {item.title}
                  </div>
                  <div style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)', marginTop: '2px' }}>
                    {item.subtitle}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </Drawer>

        <Drawer
          open={bottomDrawerOpen}
          onOpenChange={setBottomDrawerOpen}
          side="bottom"
          title="全站分区与清晰度筛选抽屉"
          description="支持全表面向下手势拖拽阻尼回弹或平滑收起关闭"
          closeLabel={t('common.close')}
          testId="playground-bottom-drawer"
          footer={
            <Button variant="primary" shape="capsule" onClick={() => setBottomDrawerOpen(false)}>
              应用筛选
            </Button>
          }
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
            <Field label={`最高片长限制：${durationRange[1]} 分钟`}>
              <Slider
                value={durationRange}
                min={0}
                max={120}
                step={5}
                onValueChange={next => setDurationRange(next)}
              />
            </Field>
            <div className="dkf-pg-row">
              <Tag checked onCheckedChange={() => {}}>4K 原画</Tag>
              <Tag checked onCheckedChange={() => {}}>60fps 高帧</Tag>
              <Tag onCheckedChange={() => {}}>双语字幕</Tag>
              <Tag onCheckedChange={() => {}}>附工程文件</Tag>
            </div>
          </div>
        </Drawer>

        <Lightbox
          open={lightboxOpen}
          onOpenChange={setLightboxOpen}
          items={lightboxItems}
          activeIndex={lightboxIdx}
          onActiveIndexChange={setLightboxIdx}
          closeLabel={t('common.close')}
          testId="playground-lightbox"
        />
      </div>
    </CommunityAppShell>
  )
}
