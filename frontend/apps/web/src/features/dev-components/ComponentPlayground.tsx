import { CommunityAppShell, useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  AcrylicSurface,
  AnimatedStateIcon,
  Badge,
  Breadcrumb,
  Button,
  ColorPicker,
  Combobox,
  DEFAULT_SEED_HEX,
  Flyout,
  PRESET_THEME_PALETTES,
  Palette,
  Segmented,
  Select,
  Switch,
  TabBar,
  TextField,
  TimecodePicker,
  formatHexWithAlpha,
  type ThumbCardLayout,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES } from '@dokidoki/i18n'
import { useEffect, useMemo, useState, type MouseEvent } from 'react'
import { ActionsSection } from './sections/ActionsSection.tsx'
import { ChoreographySection } from './sections/ChoreographySection.tsx'
import { DisplaySection } from './sections/DisplaySection.tsx'
import { FeedbackSection } from './sections/FeedbackSection.tsx'
import { FormsSection } from './sections/FormsSection.tsx'
import { NavigationSection } from './sections/NavigationSection.tsx'
import { OverlaysSection } from './sections/OverlaysSection.tsx'
import { ResilienceAndLoadingSection } from './sections/ResilienceAndLoadingSection.tsx'
import { SelectionSection } from './sections/SelectionSection.tsx'
import {
  CREATOR_OPTIONS,
  LOCALE_LABELS,
  STRESS_CREATOR_OPTIONS,
  type FamilySectionId,
} from './sections/shared.ts'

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
    openSettingsCenter,
    pushToast,
  } = useAppShell()

  const [activeNav, setActiveNav] = useState<ShellNavDestinationId>('discover')
  const [searchQuery, setSearchQuery] = useState('')
  const [activeFamily, setActiveFamily] = useState<FamilySectionId>('actions')
  const [globalDisabled, setGlobalDisabled] = useState(false)
  const [stressMode, setStressMode] = useState(false)
  const [viewMode, setViewMode] = useState<ThumbCardLayout>('grid')
  const [alphaColor, setAlphaColor] = useState<string>(() => formatHexWithAlpha(DEFAULT_SEED_HEX, 0.82))
  const [hydrated, setHydrated] = useState(false)
  const [pointerInfo, setPointerInfo] = useState<{ type: string; touchPoints: number }>({
    type: 'mouse / fine',
    touchPoints: 0,
  })

  // 38px Co-linear baseline toolbar state
  const [barText, setBarText] = useState('星夜歌会 4K')
  const [barSelect, setBarSelect] = useState<'all' | 'video' | 'illust'>('all')
  const [barCreator, setBarCreator] = useState<string | null>('hoshino')
  const [barSeg, setBarSeg] = useState<'grid' | 'list'>('grid')
  const [barTimecode, setBarTimecode] = useState(135)

  useEffect(() => {
    if (typeof window === 'undefined') return
    setHydrated(true)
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
        { id: 'choreography', label: '空间与编排' },
        { id: 'temporal', label: '加载与韧性' },
        { id: 'forms', label: '表单与时间' },
        { id: 'selection', label: '选择与滑条' },
        { id: 'navigation', label: '导航与分页' },
        { id: 'overlays', label: '浮层与抽屉' },
        { id: 'feedback', label: '通知与状态' },
        { id: 'display', label: '图像与展示' },
      ] as const,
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
      <div
        className="dkf-pg"
        data-testid="dev-components-stage"
        data-hydrated={hydrated ? 'true' : undefined}
      >
        {/* Top Hero, Stress Mode Switch, Live Pointer Probe & 38px Co-Linear Toolbar */}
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
                按 7 大正交组件族拆分维护，统一由 O(1) 委托跟色水波纹、Flex 感知滚动容器、共享 InputShell / ModalShell、无障碍焦点环与 SPA 软路由桥驱动。
              </p>
            </div>
            <div className="dkf-pg-row">
              <Badge tone="neutral" testId="playground-pointer-probe">
                指针：{pointerInfo.type} · 触点 {pointerInfo.touchPoints}
              </Badge>
              <Button variant="tertiary" shape="capsule" href="/dev" testId="playground-goto-dev-hub">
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
              {PRESET_THEME_PALETTES.map(preset => {
                const selected = visualPrefs.paletteId === preset.id
                return (
                  <Button
                    key={preset.id}
                    size="sm"
                    shape="capsule"
                    variant={selected ? 'primary' : 'secondary'}
                    aria-pressed={selected}
                    testId={`playground-palette-${preset.id}`}
                    onClick={() => selectPalette(preset.id)}
                  >
                    {t(preset.labelKey)}
                  </Button>
                )
              })}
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

        {/* Sticky Family Jump Rail */}
        <div className="dkf-pg-sticky-nav-wrap">
          <AcrylicSurface tier="floating" radius="lg" className="dkf-pg-sticky-nav">
            <TabBar
              testId="playground-family-tabs"
              ariaLabel="组件族导航"
              items={familyTabs}
              value={activeFamily}
              onValueChange={handleJumpFamily}
            />
          </AcrylicSurface>
        </div>

        <ActionsSection globalDisabled={globalDisabled} stressMode={stressMode} />
        <ChoreographySection globalDisabled={globalDisabled} stressMode={stressMode} />
        <ResilienceAndLoadingSection
          globalDisabled={globalDisabled}
          stressMode={stressMode}
          viewMode={viewMode}
        />
        <FormsSection globalDisabled={globalDisabled} stressMode={stressMode} />
        <SelectionSection globalDisabled={globalDisabled} stressMode={stressMode} />
        <NavigationSection
          globalDisabled={globalDisabled}
          stressMode={stressMode}
          viewMode={viewMode}
          onViewModeChange={setViewMode}
        />
        <OverlaysSection globalDisabled={globalDisabled} stressMode={stressMode} />
        <FeedbackSection globalDisabled={globalDisabled} stressMode={stressMode} viewMode={viewMode} />
        <DisplaySection
          globalDisabled={globalDisabled}
          stressMode={stressMode}
          viewMode={viewMode}
          onViewModeChange={setViewMode}
        />
      </div>
    </CommunityAppShell>
  )
}
