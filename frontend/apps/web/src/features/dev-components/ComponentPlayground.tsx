import { CommunityAppShell, useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  Accordion,
  AcrylicSurface,
  AlertDialog,
  Avatar,
  AvatarGroup,
  Badge,
  Bell,
  Bookmark,
  Breadcrumb,
  Button,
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
  DEFAULT_SEED_HEX,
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
  Heart,
  HoverCard,
  ImageIcon,
  InlineAlert,
  Kbd,
  LayoutGrid,
  LayoutList,
  Lightbox,
  MessageCircle,
  MoreHorizontal,
  Music,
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
  Switch,
  TabBar,
  Tag,
  TagInput,
  TextField,
  Textarea,
  ThumbsUp,
  ToggleButton,
  ToggleGroup,
  Tooltip,
  Trash2,
  UserPlus,
  Volume2,
  formatHexWithAlpha,
  type CoverSceneId,
  type LightboxItem,
  type MenuEntry,
  type SortDirection,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES, type SupportedLocale } from '@dokidoki/i18n'
import { useMemo, useState, type MouseEvent } from 'react'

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
    isDark,
    toggleDarkMode,
    selectPalette,
    setAcrylicEnabled,
    setReducedMotion,
    setAppearanceOpen,
    pushToast,
  } = useAppShell()

  const [activeNav, setActiveNav] = useState<ShellNavDestinationId>('discover')
  const [searchQuery, setSearchQuery] = useState('')
  const [activeFamily, setActiveFamily] = useState<FamilySectionId>('actions')
  const [globalDisabled, setGlobalDisabled] = useState(false)

  // Family 1 state
  const [reactions, setReactions] = useState<readonly string[]>(['up', 'sakura'])
  const [alphaColor, setAlphaColor] = useState<string>(() => formatHexWithAlpha(DEFAULT_SEED_HEX, 0.82))

  // Family 2 state
  const [handleText, setHandleText] = useState('hoshino_erika')
  const [passwordText, setPasswordText] = useState('DokiSakura2026!')
  const [invalidSlug, setInvalidSlug] = useState('admin')
  const [otpCode, setOtpCode] = useState('28')
  const [commentDraft, setCommentDraft] = useState('这段海边列车驶过花瓣雨的分镜节奏太灵动了！ ')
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
  const [volume, setVolume] = useState(68)
  const [durationRange, setDurationRange] = useState<readonly [number, number]>([10, 75])
  const [danmakuOpacity, setDanmakuOpacity] = useState(62)

  // Family 4 state
  const [hTab, setHTab] = useState<'all' | 'video' | 'illust' | 'article' | 'locked'>('all')
  const [vTab, setVTab] = useState<'profile' | 'notifications' | 'privacy' | 'playback'>('notifications')
  const [viewMode, setViewMode] = useState<'grid' | 'list'>('grid')
  const [page3, setPage3] = useState(2)
  const [page6, setPage6] = useState(3)
  const [page99, setPage99] = useState(5)
  const [sortBy, setSortBy] = useState<'hot' | 'newest' | 'favorites'>('hot')
  const [sortOrder, setSortOrder] = useState<SortDirection>('desc')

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

  // Family 7 state
  const [checkedTags, setCheckedTags] = useState<readonly string[]>(['sakura', 'synth'])
  const [lightboxOpen, setLightboxOpen] = useState(false)
  const [lightboxIdx, setLightboxIdx] = useState(0)

  const familyTabs = useMemo(
    () =>
      [
        { id: 'actions', label: '动作与庆典' },
        { id: 'forms', label: '表单与验证' },
        { id: 'selection', label: '选择与滑条' },
        { id: 'navigation', label: '导航与分页' },
        { id: 'overlays', label: '浮层与抽屉' },
        { id: 'feedback', label: '进度与反馈' },
        { id: 'display', label: '社区与媒体' },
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
        {/* Top Hero & Live Environment Controls */}
        <section className="dkf-pg-hero">
          <div className="dkf-pg-hero__top">
            <div>
              <Breadcrumb
                items={[
                  { id: 'home', label: t('nav.discover'), href: '/' },
                  { id: 'playground', label: t('nav.devComponents') },
                ]}
              />
              <h1 className="dkf-pg-hero__title">DokiDoki 基础组件与全状态交互演练场</h1>
              <p className="dkf-pg-hero__subtitle">
                收纳 7 大组件族共 50 项无框通透原语，实时检验浅色净白与深色曜黑秩序、角色个性色、微沉波纹与无障碍焦点细节。
              </p>
            </div>
            <div className="dkf-pg-row">
              <Button variant="tertiary" shape="capsule" href="/">
                返回社区首页
              </Button>
              <Button
                variant="secondary"
                shape="capsule"
                leadingIcon={<Palette size={15} />}
                onClick={() => setAppearanceOpen(true)}
              >
                {t('nav.appearance')}
              </Button>
              <Button
                variant="primary"
                shape="capsule"
                leadingIcon={<SunMoonIcon isDark={isDark} />}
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
                side="bottom"
                align="start"
                trigger={
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    leadingIcon={<Palette size={14} />}
                    data-testid="playground-alpha-picker-trigger"
                  >
                    透明拾色器
                  </Button>
                }
              >
                <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                  <div style={{ fontSize: '12.5px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                    2D 光谱与不透明度滑轨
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
                  testId="playground-global-disabled-switch"
                  ariaLabel="全局禁用预览"
                  checked={globalDisabled}
                  onCheckedChange={setGlobalDisabled}
                />
                <span>全局禁用态</span>
              </span>
            </div>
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
            FAMILY 1: Actions & Micro-Celebration
            ================================================================ */}
        <section id="section-actions" data-testid="section-actions" className="dkf-pg-section">
          <SectionHeader
            icon={<Sparkles size={18} />}
            title="动作触发与微庆典反馈"
            badge="6 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">三级视觉权重 × 四级语义状态 × 保宽加载</div>
              <div className="dkf-pg-row">
                <Button variant="primary" disabled={globalDisabled}>
                  主要强调
                </Button>
                <Button variant="primary" severity="success" disabled={globalDisabled}>
                  发布成功
                </Button>
                <Button variant="primary" severity="warning" disabled={globalDisabled}>
                  限流提醒
                </Button>
                <Button variant="primary" severity="danger" disabled={globalDisabled}>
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
                  紧凑小号
                </Button>
                <Button variant="tertiary" size="md" leadingIcon={<Send size={14} />} disabled={globalDisabled}>
                  从要带图标
                </Button>
                <Button variant="primary" size="lg" shape="capsule" disabled={globalDisabled}>
                  胶囊大号按钮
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
                <Button variant="primary" disabled>
                  固定禁用
                </Button>
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">五彩纸屑礼花、软图标角标、表态组、复制与悬浮按钮</div>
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
                  label="复制短链"
                  copiedLabel="已复制短链"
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
            FAMILY 2: Form Fields, OTP, Multi-Tag & File Dropzone
            ================================================================ */}
        <section id="section-forms" data-testid="section-forms" className="dkf-pg-section">
          <SectionHeader
            icon={<MessageCircle size={18} />}
            title="文本、密码、验证码与多标签输入"
            badge="7 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <Field label="创作者主页标识" required description="支持字母、数字与下划线" counter={`${handleText.length}/24`}>
                <TextField
                  value={handleText}
                  onValueChange={setHandleText}
                  prefix="dokidoki.moe/@"
                  maxLength={24}
                  disabled={globalDisabled}
                  clearLabel={t('common.clearInput')}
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

                <Field label="保留短链校验（错误红底条）" required error="该系统保留标识不可注册">
                  <TextField
                    size="md"
                    invalid
                    value={invalidSlug}
                    onValueChange={setInvalidSlug}
                    suffix=".moe"
                    disabled={globalDisabled}
                    testId="playground-invalid-field"
                  />
                </Field>
              </div>

              <Field label="六位安全验证码（支持整串粘贴与倒计时重发）" description="可尝试复制 648291 后直接在首格粘贴">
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
              <Field label="评论与动态多行输入（自动长高 + 颜文字浮窗直插）">
                <Textarea
                  value={commentDraft}
                  onValueChange={setCommentDraft}
                  minRows={3}
                  maxRows={6}
                  maxLength={200}
                  disabled={globalDisabled}
                  testId="playground-textarea"
                  onSubmitShortcut={() => pushToast('已通过快捷键发送评论', 'success')}
                  toolbar={
                    <EmojiKaomojiPicker
                      onSelect={token => setCommentDraft(prev => `${prev}${token}`)}
                      trigger={
                        <Button size="sm" variant="tertiary" shape="capsule" leadingIcon={<Smile size={14} />}>
                          颜文字 / 表情
                        </Button>
                      }
                    />
                  }
                />
              </Field>

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <Field label="投币 / 充电电池数">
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
                  <Field label="稿件多标签编辑（回车添加 / 退格移除）">
                    <TagInput
                      tags={tags}
                      onTagsChange={setTags}
                      disabled={globalDisabled}
                      testId="playground-tag-input"
                    />
                  </Field>
                </div>
              </div>

              <Field label="投稿封面或举证截图拖拽区">
                <FileDropzone
                  fileName={pickedFile?.name ?? null}
                  onFilesSelected={files => setPickedFile(files[0] ?? null)}
                  onClear={() => setPickedFile(null)}
                  hintText={t('common.dropFileHint')}
                  subHintText="支持 PNG / WebP / AVIF 高清封面，零外框柔和内衬"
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
            FAMILY 3: Selection & Elastic Sliders
            ================================================================ */}
        <section id="section-selection" data-testid="section-selection" className="dkf-pg-section">
          <SectionHeader
            icon={<SlidersHorizontal size={18} />}
            title="全选/半选复选框、单选卡、联想检索与双层弹性滑条"
            badge="7 项原语"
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
              <div className="dkf-pg-card__title">内联开关、赞助档位单选卡、下拉框与创作者联想检索</div>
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
                    { value: '4k', label: '4K 臻彩高码率' },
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

              <Field label="联合投稿创作者检索（Combobox 实时过滤）">
                <Combobox
                  items={CREATOR_OPTIONS}
                  value={coCreator}
                  onValueChange={setCoCreator}
                  emptyText={t('common.noMatches')}
                  disabled={globalDisabled}
                  testId="playground-combobox"
                />
              </Field>
            </div>
          </div>

          <div className="dkf-pg-card">
            <div className="dkf-pg-card__title">跟手弹性滑条（缓冲段 + 光标悬浮气泡 + 区间双滑块）与双层反白胶囊滑条</div>
            <div className="dkf-pg-grid-3">
              <Field label={`主音量（悬停预览 · 中键复位 68%）：${volume}%`}>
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
            FAMILY 4: Navigation, Pagination, Accordion & ScrollArea
            ================================================================ */}
        <section id="section-navigation" data-testid="section-navigation" className="dkf-pg-section">
          <SectionHeader
            icon={<LayoutGrid size={18} />}
            title="水平/垂直页签、滑动色块分页器、翻转排序与无框手风琴"
            badge="7 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">带角标水平 / 垂直 TabBar、分段器与翻转排序条</div>
              <TabBar
                ariaLabel="投稿体裁分栏"
                value={hTab}
                onValueChange={id => setHTab(id)}
                items={[
                  { id: 'all', label: '全部动态', badge: 42 },
                  { id: 'video', label: '视频稿件', badge: 18 },
                  { id: 'illust', label: '插画图集', icon: <ImageIcon size={14} /> },
                  { id: 'article', label: '专栏长文' },
                  { id: 'locked', label: '内测专区', disabled: true },
                ]}
              />

              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <Segmented
                  ariaLabel="视图排版模式"
                  value={viewMode}
                  onValueChange={setViewMode}
                  disabled={globalDisabled}
                  options={[
                    { id: 'grid', label: '画廊网格', icon: <LayoutGrid size={14} /> },
                    { id: 'list', label: '紧凑列表', icon: <LayoutList size={14} /> },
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
              <div className="dkf-pg-card__title">多页数边界滑动分页器（点击当前高亮页可直接输入跳页）与无框手风琴</div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                <div className="dkf-pg-row">
                  <Pagination
                    page={1}
                    totalPages={1}
                    onPageChange={() => {}}
                    prevLabel={t('common.prevPage')}
                    nextLabel={t('common.nextPage')}
                    disabled={globalDisabled}
                    testId="playground-pagination-1"
                  />
                  <Pagination
                    page={page3}
                    totalPages={3}
                    onPageChange={setPage3}
                    prevLabel={t('common.prevPage')}
                    nextLabel={t('common.nextPage')}
                    disabled={globalDisabled}
                    testId="playground-pagination-3"
                  />
                </div>
                <Pagination
                  page={page6}
                  totalPages={6}
                  onPageChange={setPage6}
                  prevLabel={t('common.prevPage')}
                  nextLabel={t('common.nextPage')}
                  disabled={globalDisabled}
                  testId="playground-pagination-6"
                />
                <Pagination
                  page={page99}
                  totalPages={99}
                  onPageChange={setPage99}
                  prevLabel={t('common.prevPage')}
                  nextLabel={t('common.nextPage')}
                  disabled={globalDisabled}
                  testId="playground-pagination-99"
                />
              </div>

              <Accordion
                defaultValue={['ep-notes']}
                disabled={globalDisabled}
                testId="playground-accordion"
                items={[
                  {
                    id: 'ep-notes',
                    title: '制作手记与分集时间轴说明（默认展开零分割线）',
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
            FAMILY 5: Acrylic Overlays, AlertDialog, Drawer, Menus & Tooltips
            ================================================================ */}
        <section id="section-overlays" data-testid="section-overlays" className="dkf-pg-section">
          <SectionHeader
            icon={<Palette size={18} />}
            title="亚克力模态窗、安全确认框、阻尼抽屉、颜文字浮窗与瞬发右键菜单"
            badge="9 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">模态弹窗、默认聚焦取消钮的警告确认框、侧边与底部跟手抽屉</div>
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
              <div className="dkf-pg-card__title">相邻 0ms 热交接气泡提示排（Warm Handoff）与创作者悬浮名片 HoverCard</div>
              <div className="dkf-pg-row">
                <Tooltip content="上方气泡：加入稍后再看 (W)" side="top" testId="tooltip-popup-top">
                  <Button variant="tertiary" size="sm" testId="tooltip-trigger-top">
                    上方提示
                  </Button>
                </Tooltip>
                <Tooltip content="下方气泡：连续滑过相邻按钮 0ms 热交接" side="bottom" testId="tooltip-popup-bottom">
                  <Button variant="tertiary" size="sm" testId="tooltip-trigger-bottom">
                    下方热交接
                  </Button>
                </Tooltip>
                <Tooltip content="左侧气泡：全屏沉浸观影 (F)" side="left">
                  <Button variant="tertiary" size="sm">
                    左侧提示
                  </Button>
                </Tooltip>
                <Tooltip content="右侧气泡：开启高能弹幕护盾" side="right">
                  <Button variant="tertiary" size="sm">
                    右侧提示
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
                    <div style={{ display: 'flex', gap: '14px', fontSize: '12px', color: 'var(--dkf-text-2)' }}>
                      <span><strong className="dkf-tabular">48</strong> 投稿</span>
                      <span><strong className="dkf-tabular">12.8万</strong> 粉丝</span>
                      <span><strong className="dkf-tabular">96.4万</strong> 获赞</span>
                    </div>
                  </div>
                </HoverCard>
              </div>
            </div>
          </div>
        </section>

        {/* ================================================================
            FAMILY 6: ToastStack, InlineAlert, Progress, Skeleton & States
            ================================================================ */}
        <section id="section-feedback" data-testid="section-feedback" className="dkf-pg-section">
          <SectionHeader
            icon={<Bell size={18} />}
            title="四级叠卡通知、可调定值/不定态进度环、净灰骨架屏与空/错状态"
            badge="7 项原语"
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">四级语义 Toast 叠卡发射台（含行内撤销）与无框 InlineAlert 横幅</div>
              <div className="dkf-pg-row">
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => pushToast('已为你同步上次观看到 02:18 的进度', 'info')}
                >
                  普通提示
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="success"
                  onClick={() => pushToast('高清封面与分片校验已通过', 'success')}
                >
                  成功回执
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  severity="warning"
                  onClick={() => pushToast('当前网络波动，已自动平滑切至 720P', 'warning')}
                >
                  警告提示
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
                    setTimeout(() => pushToast('第二条：音频响度标准化完成', 'success'), 60)
                    setTimeout(() => pushToast('第三条：悬停右下角可扇形展开全部通知', 'warning'), 120)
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
              <InlineAlert tone="warning" title="创作版权温馨提示">
                引用外部配乐请先在音乐库关联授权曲目编号。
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
              <ProgressBar value={null} height={5} tone="success" ariaLabel="双波浪不定进度条" />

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
              <div className="dkf-pg-card__title">净灰零染脏 Skeleton 骨架占位</div>
              <SkeletonThumbCard testId="playground-skeleton-card" />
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
        </section>

        {/* ================================================================
            FAMILY 7: Community & Media Display Primitives
            ================================================================ */}
        <section id="section-display" data-testid="section-display" className="dkf-pg-section">
          <SectionHeader
            icon={<Music size={18} />}
            title="数字装扮头像环、计数标题、可选中标签、萌娘黑幕与无极缩放灯箱"
            badge={233}
          />

          <div className="dkf-pg-grid-2">
            <div className="dkf-pg-card">
              <div className="dkf-pg-card__title">五尺寸无框头像、在线绿点、官方认证 V 标、头像框光环与多人叠放组</div>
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

              <Divider label="上次看到这里 · 点击下方胶囊标签切换筛选" />

              <div className="dkf-pg-row">
                {[
                  { id: 'sakura', label: '手书动画', original: true },
                  { id: 'synth', label: '合成器流行', original: false },
                  { id: 'watercolor', label: '透明水彩', original: false },
                  { id: 'lighthouse', label: '圣地巡礼', original: false },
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
                <Badge tone="success">4K 臻彩</Badge>
                <Badge tone="warning">限时连载</Badge>
              </div>

              <div style={{ fontSize: '13.5px', lineHeight: 1.85, color: 'var(--dkf-text-1)' }}>
                剧透防雷测试：第十二话片尾曲响起时，列车最终停靠在{' '}
                <Spoiler testId="playground-spoiler-dark">
                  <ruby>
                    星野海岬<rt>ほしのみさき</rt>
                  </ruby>
                  第三站台
                </Spoiler>{' '}
                ，而信封里夹着的那张车票背面写着{' '}
                <Spoiler tone="accent" testId="playground-spoiler-accent">
                  明年樱花盛开时再见
                </Spoiler>{' '}
                （悬停或点击黑幕/彩幕均可揭晓）。快捷键操作：<Kbd>Space</Kbd> 播放暂停 · <Kbd>⌘ K</Kbd> 全局检索 · <Kbd>Esc</Kbd> 退出灯箱。
              </div>
            </div>

            <div className="dkf-pg-card">
              <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
                <div className="dkf-pg-card__title" style={{ margin: 0 }}>
                  多图无极缩放看图灯箱（支持滚轮/双击缩放、拖拽平移与键盘翻页）
                </div>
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
          </div>
        </section>

        {/* Live Overlay Instances */}
        <Dialog
          open={dialogOpen}
          onOpenChange={setDialogOpen}
          title="编辑精选播单信息"
          description="修改收藏夹标题与公开可见范围，所有块面保持零外框线与二级毛玻璃通透感。"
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
          description="共 3 部待看作品 · 支持跨路由迷你窗不断流播放"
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
          description="向下跟手拖拽顶部抓手条即可阻尼回弹或平滑收起关闭"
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

function SunMoonIcon({ isDark }: { readonly isDark: boolean }) {
  return <Sparkles size={14} style={{ opacity: isDark ? 1 : 0.9 }} />
}
