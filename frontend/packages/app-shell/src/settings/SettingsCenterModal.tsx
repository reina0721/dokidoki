import {
  Badge,
  Button,
  ColorPicker,
  CoverSceneArt,
  Dialog,
  EmptyState,
  Globe,
  ImageIcon,
  Kbd,
  Keyboard,
  PRESET_THEME_PALETTES,
  Palette,
  PaletteCard,
  Play,
  Popover,
  RadioGroup,
  RotateCcw,
  ScrollArea,
  Search,
  Segmented,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Switch,
  TabBar,
  TextField,
  ThemeSchemeCard,
  resolveTransitionOriginFromEvent,
  type RadioOptionItem,
  type TabBarItem,
  type VisualPreferencesSnapshot,
  type WallpaperPresetId,
} from '@dokidoki/design-system'
import {
  SUPPORTED_LOCALES,
  formatByteSize,
  formatCompactCount,
  formatLocalizedDateTime,
  translate,
  type SupportedLocale,
  type TranslationKey,
} from '@dokidoki/i18n'
import {
  useEffect,
  useMemo,
  useState,
  type KeyboardEvent,
  type MouseEvent,
} from 'react'
import type {
  AppShellContextValue,
  BrowsingQualityMode,
  SettingsTabId,
} from '../intents-and-slots/types.ts'

const LOCALE_NATIVE_OPTIONS: readonly {
  readonly code: SupportedLocale
  readonly title: string
  readonly desc: string
}[] = [
  { code: 'zh-Hans', title: '简体中文', desc: 'Simplified Chinese · zh-Hans' },
  { code: 'zh-Hant', title: '繁體中文', desc: 'Traditional Chinese · zh-Hant' },
  { code: 'en', title: 'English', desc: 'International English · en' },
  { code: 'ja', title: '日本語', desc: 'Japanese · ja' },
  { code: 'ko', title: '한국어', desc: 'Korean · ko' },
]

const SCHEME_ORDER: readonly VisualPreferencesSnapshot['themeType'][] = ['light', 'dark', 'system']

export function SettingsCenterModal({ shell }: { readonly shell: AppShellContextValue }) {
  const {
    locale,
    setLocale,
    t,
    visualPrefs,
    setThemeType,
    selectPalette,
    setCustomSeedHex,
    setWallpaperId,
    setAcrylicEnabled,
    setColoredDock,
    setReducedMotion,
    browsingPrefs,
    updateBrowsingPrefs,
    appearanceOpen,
    setAppearanceOpen,
    settingsTab,
    setSettingsTab,
  } = shell

  const [query, setQuery] = useState('')
  const [isNarrow, setIsNarrow] = useState(false)

  useEffect(() => {
    if (!appearanceOpen && typeof document !== 'undefined') {
      const active = document.activeElement as HTMLElement | null
      if (active?.dataset?.testid === 'settings-search-input') {
        active.blur()
      }
    }
  }, [appearanceOpen])

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia('(max-width: 759px)')
    const sync = () => setIsNarrow(mq.matches)
    sync()
    mq.addEventListener?.('change', sync)
    return () => mq.removeEventListener?.('change', sync)
  }, [])

  const tabItems = useMemo<readonly TabBarItem<SettingsTabId>[]>(
    () => [
      { id: 'appearance', label: t('settings.tab.appearance'), icon: <Palette size={15} /> },
      { id: 'preferences', label: t('settings.tab.preferences'), icon: <SlidersHorizontal size={15} /> },
      { id: 'language', label: t('settings.tab.language'), icon: <Globe size={15} /> },
      { id: 'shortcuts', label: t('settings.tab.shortcuts'), icon: <Keyboard size={15} /> },
    ],
    [t],
  )

  const trimmedQuery = query.trim().toLowerCase()
  const isSearching = trimmedQuery.length > 0

  const matchesKeys = (
    keys: readonly TranslationKey[],
    extraPhrases: readonly string[] = [],
  ): boolean => {
    if (!isSearching) return true
    for (const phrase of extraPhrases) {
      if (phrase.toLowerCase().includes(trimmedQuery)) return true
    }
    for (const key of keys) {
      if (t(key).toLowerCase().includes(trimmedQuery)) return true
      for (const loc of SUPPORTED_LOCALES) {
        if (translate(loc, key).toLowerCase().includes(trimmedQuery)) return true
      }
    }
    return false
  }

  const showScheme = matchesKeys([
    'appearance.schemeSection',
    'appearance.light',
    'appearance.dark',
    'appearance.system',
    'settings.preview.title',
  ])
  const showPalette = matchesKeys(
    [
      'appearance.paletteSection',
      'appearance.colorPickerTitle',
      ...PRESET_THEME_PALETTES.map(p => p.labelKey),
      'appearance.palette.custom',
    ],
    PRESET_THEME_PALETTES.map(p => p.subtitle),
  )
  const showWallpaper = matchesKeys([
    'settings.wallpaper.section',
    'settings.wallpaper.desc',
    'settings.wallpaper.none',
    'settings.wallpaper.sakura',
    'settings.wallpaper.starlight',
    'settings.wallpaper.sky',
  ])
  const showSurfaceMotion = matchesKeys([
    'appearance.experienceSection',
    'appearance.frostedGlass',
    'appearance.frostedGlassDesc',
    'appearance.coloredDock',
    'appearance.coloredDockDesc',
    'appearance.reducedMotion',
    'appearance.reducedMotionDesc',
  ])
  const showAppearanceGroup = showScheme || showPalette || showWallpaper || showSurfaceMotion

  const showPreferencesGroup = matchesKeys([
    'settings.tab.preferences',
    'settings.prefs.dataSaver',
    'settings.prefs.dataSaverDesc',
    'settings.prefs.qualitySaver',
    'settings.prefs.qualityStandard',
    'settings.prefs.qualityOriginal',
    'settings.prefs.focusSection',
    'settings.prefs.hideTrending',
    'settings.prefs.hideRecommendations',
    'settings.prefs.relativeDates',
    'settings.prefs.syncUrlSearch',
  ])

  const showLanguageGroup = matchesKeys(
    [
      'settings.tab.language',
      'settings.lang.section',
      'settings.lang.formatPreview',
    ],
    LOCALE_NATIVE_OPTIONS.map(o => `${o.title} ${o.desc}`),
  )

  const showShortcutsGroup = matchesKeys([
    'settings.tab.shortcuts',
    'settings.shortcuts.globalGroup',
    'settings.shortcuts.focusSearch',
    'settings.shortcuts.openHelp',
    'settings.shortcuts.navigationGroup',
    'settings.shortcuts.editorGroup',
    'settings.shortcuts.playerGroup',
  ])

  const hasAnySearchMatch =
    showAppearanceGroup || showPreferencesGroup || showLanguageGroup || showShortcutsGroup

  const handleSchemeClick =
    (mode: VisualPreferencesSnapshot['themeType']) => (e: MouseEvent<HTMLButtonElement>) => {
      void setThemeType(mode, resolveTransitionOriginFromEvent(e))
    }

  const handleSchemeKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const idx = Math.max(0, SCHEME_ORDER.indexOf(visualPrefs.themeType))
    let nextMode: VisualPreferencesSnapshot['themeType'] | undefined
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
      e.preventDefault()
      nextMode = SCHEME_ORDER[(idx + 1) % SCHEME_ORDER.length]
    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
      e.preventDefault()
      nextMode = SCHEME_ORDER[(idx - 1 + SCHEME_ORDER.length) % SCHEME_ORDER.length]
    }
    if (nextMode) {
      void setThemeType(nextMode)
      const target = e.currentTarget.querySelector<HTMLElement>(`[data-testid="scheme-card-${nextMode}"]`)
      target?.focus()
    }
  }

  const paletteIds = useMemo(
    () => [...PRESET_THEME_PALETTES.map(p => p.id), 'custom'],
    [],
  )

  const handlePaletteKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const idx = Math.max(0, paletteIds.indexOf(visualPrefs.paletteId))
    let nextId: string | undefined
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
      e.preventDefault()
      nextId = paletteIds[(idx + 1) % paletteIds.length]
    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
      e.preventDefault()
      nextId = paletteIds[(idx - 1 + paletteIds.length) % paletteIds.length]
    }
    if (nextId) {
      selectPalette(nextId)
      const target = e.currentTarget.querySelector<HTMLElement>(`[data-testid="palette-card-${nextId}"]`)
      target?.focus()
    }
  }

  const wallpaperOptions = useMemo<readonly RadioOptionItem<Exclude<WallpaperPresetId, 'custom'>>[]>(
    () => [
      {
        value: 'none',
        label: t('settings.wallpaper.none'),
        description: t('settings.wallpaper.noneDesc'),
      },
      {
        value: 'sakura-breeze',
        label: t('settings.wallpaper.sakura'),
        description: t('settings.wallpaper.sakuraDesc'),
      },
      {
        value: 'starlight-harbor',
        label: t('settings.wallpaper.starlight'),
        description: t('settings.wallpaper.starlightDesc'),
      },
      {
        value: 'atelier-sky',
        label: t('settings.wallpaper.sky'),
        description: t('settings.wallpaper.skyDesc'),
      },
    ],
    [t],
  )

  const localeOptions = useMemo<readonly RadioOptionItem<SupportedLocale>[]>(
    () =>
      SUPPORTED_LOCALES.map(code => {
        const found = LOCALE_NATIVE_OPTIONS.find(o => o.code === code)
        return {
          value: code,
          label: found?.title ?? code,
          description: found?.desc,
        }
      }),
    [],
  )

  const activeWallpaper: Exclude<WallpaperPresetId, 'custom'> =
    visualPrefs.wallpaperId === 'sakura-breeze' ||
    visualPrefs.wallpaperId === 'starlight-harbor' ||
    visualPrefs.wallpaperId === 'atelier-sky'
      ? visualPrefs.wallpaperId
      : 'none'

  const sampleDatePreview = useMemo(
    () => formatLocalizedDateTime(new Date(2026, 11, 22, 20, 30), locale),
    [locale],
  )

  const renderAppearanceContent = () => (
    <div className="dkf-appearance-body" data-testid="appearance-modal-body">
      {/* KIRAKIRA-inspired Live Mini-Stage Preview */}
      {(!isSearching || showScheme || showPalette || showWallpaper) ? (
        <section className="dkf-mini-stage" data-testid="settings-mini-stage-preview" data-wallpaper={activeWallpaper}>
          <div className="dkf-mini-stage__header">
            <span className="dkf-mini-stage__title">
              <Sparkles size={14} />
              <span>{t('settings.preview.title')}</span>
            </span>
            <Badge tone="soft">{t('settings.preview.liveTag')}</Badge>
          </div>
          <div className="dkf-mini-stage__canvas">
            <div
              className="dkf-mini-stage__dock"
              data-tinted={visualPrefs.coloredDock ? 'true' : 'false'}
            >
              <span className="dkf-mini-stage__dock-dot dkf-mini-stage__dock-dot--active" />
              <span className="dkf-mini-stage__dock-dot" />
              <span className="dkf-mini-stage__dock-dot" />
            </div>

            <div className="dkf-mini-stage__player">
              <div className="dkf-mini-stage__screen">
                <CoverSceneArt scene="starlight-live" />
                <span className="dkf-mini-stage__play-pill">
                  <Play size={12} />
                  <span className="dkf-tabular">02:15 / 04:32</span>
                </span>
              </div>
              <div className="dkf-mini-stage__meta">
                <div className="dkf-mini-stage__work-title">{t('settings.preview.sampleWork')}</div>
                <div className="dkf-mini-stage__work-sub">{t('settings.preview.sampleCreator')}</div>
              </div>
            </div>
          </div>
        </section>
      ) : null}

      {showScheme ? (
        <section className="dkf-appearance-section">
          <h3 className="dkf-appearance-heading">
            <Sun size={15} />
            <span>{t('appearance.schemeSection')}</span>
          </h3>
          <div
            className="dkf-scheme-grid"
            role="radiogroup"
            aria-label={t('appearance.schemeSection')}
            onKeyDown={handleSchemeKeyDown}
          >
            <ThemeSchemeCard
              mode="light"
              label={t('appearance.light')}
              selected={visualPrefs.themeType === 'light'}
              testId="scheme-card-light"
              onSelect={handleSchemeClick('light')}
            />
            <ThemeSchemeCard
              mode="dark"
              label={t('appearance.dark')}
              selected={visualPrefs.themeType === 'dark'}
              testId="scheme-card-dark"
              onSelect={handleSchemeClick('dark')}
            />
            <ThemeSchemeCard
              mode="system"
              label={t('appearance.system')}
              selected={visualPrefs.themeType === 'system'}
              testId="scheme-card-system"
              onSelect={handleSchemeClick('system')}
            />
          </div>
        </section>
      ) : null}

      {showPalette ? (
        <section className="dkf-appearance-section">
          <h3 className="dkf-appearance-heading">
            <Palette size={15} />
            <span>{t('appearance.paletteSection')}</span>
          </h3>
          <div
            className="dkf-palette-grid"
            role="radiogroup"
            aria-label={t('appearance.paletteSection')}
            onKeyDown={handlePaletteKeyDown}
          >
            {PRESET_THEME_PALETTES.map(preset => (
              <PaletteCard
                key={preset.id}
                title={t(preset.labelKey)}
                subtitle={preset.subtitle}
                accentHex={preset.hex}
                selected={visualPrefs.paletteId === preset.id}
                data-testid={`palette-card-${preset.id}`}
                onClick={() => selectPalette(preset.id)}
              />
            ))}

            <Popover
              side="auto"
              sideOffset={10}
              trigger={
                <PaletteCard
                  isCustom
                  title={t('appearance.palette.custom')}
                  subtitle={t('appearance.palette.customSubtitle')}
                  accentHex={visualPrefs.customSeedHex}
                  selected={visualPrefs.paletteId === 'custom'}
                  data-testid="palette-card-custom"
                  onClick={() => selectPalette('custom')}
                />
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                <div style={{ fontSize: '13px', fontWeight: 700, color: 'var(--dkf-text-1)' }}>
                  {t('appearance.colorPickerTitle')}
                </div>
                <ColorPicker
                  value={visualPrefs.customSeedHex}
                  onValueChange={hex => setCustomSeedHex(hex, { persist: false })}
                  onValueCommit={hex => setCustomSeedHex(hex, { persist: true })}
                  hexPlaceholder={t('appearance.hexPlaceholder')}
                />
              </div>
            </Popover>
          </div>
        </section>
      ) : null}

      {showWallpaper ? (
        <section className="dkf-appearance-section">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
            <h3 className="dkf-appearance-heading">
              <ImageIcon size={15} />
              <span>{t('settings.wallpaper.section')}</span>
            </h3>
            {activeWallpaper !== 'none' ? (
              <Button
                size="sm"
                variant="tertiary"
                leadingIcon={<RotateCcw size={13} />}
                testId="wallpaper-reset-btn"
                onClick={() => setWallpaperId('none')}
              >
                {t('settings.wallpaper.reset')}
              </Button>
            ) : null}
          </div>
          <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-3)', marginTop: '-4px' }}>
            {t('settings.wallpaper.desc')}
          </div>
          <RadioGroup
            variant="cards"
            ariaLabel={t('settings.wallpaper.section')}
            value={activeWallpaper}
            onValueChange={next => setWallpaperId(next)}
            options={wallpaperOptions}
            testId="settings-wallpaper-group"
          />
        </section>
      ) : null}

      {showSurfaceMotion ? (
        <section className="dkf-appearance-section">
          <h3 className="dkf-appearance-heading">{t('appearance.experienceSection')}</h3>
          <div className="dkf-switch-list">
            <Switch
              checked={visualPrefs.acrylicEnabled}
              onCheckedChange={setAcrylicEnabled}
              label={t('appearance.frostedGlass')}
              description={t('appearance.frostedGlassDesc')}
              testId="toggle-acrylic-switch"
            />
            <Switch
              checked={visualPrefs.coloredDock}
              onCheckedChange={setColoredDock}
              label={t('appearance.coloredDock')}
              description={t('appearance.coloredDockDesc')}
              testId="toggle-colored-dock-switch"
            />
            <Switch
              checked={visualPrefs.reducedMotion}
              onCheckedChange={setReducedMotion}
              label={t('appearance.reducedMotion')}
              description={t('appearance.reducedMotionDesc')}
              testId="toggle-reduced-motion-switch"
            />
          </div>
        </section>
      ) : null}
    </div>
  )

  const renderPreferencesContent = () => (
    <div className="dkf-appearance-body" data-testid="settings-preferences-panel">
      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">
          <SlidersHorizontal size={15} />
          <span>{t('settings.prefs.dataSaver')}</span>
        </h3>
        <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-3)', marginTop: '-4px' }}>
          {t('settings.prefs.dataSaverDesc')}
        </div>
        <div>
          <Segmented<BrowsingQualityMode>
            variant="surface"
            ariaLabel={t('settings.prefs.dataSaver')}
            value={browsingPrefs.qualityMode}
            onValueChange={qualityMode => updateBrowsingPrefs({ qualityMode })}
            testId="settings-quality-segmented"
            options={[
              { id: 'saver', label: t('settings.prefs.qualitySaver') },
              { id: 'standard', label: t('settings.prefs.qualityStandard') },
              { id: 'original', label: t('settings.prefs.qualityOriginal') },
            ]}
          />
        </div>
      </section>

      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">{t('settings.prefs.focusSection')}</h3>
        <div className="dkf-switch-list">
          <Switch
            checked={browsingPrefs.hideTrending}
            onCheckedChange={hideTrending => updateBrowsingPrefs({ hideTrending })}
            label={t('settings.prefs.hideTrending')}
            description={t('settings.prefs.hideTrendingDesc')}
            testId="toggle-hide-trending"
          />
          <Switch
            checked={browsingPrefs.hideRecommendations}
            onCheckedChange={hideRecommendations => updateBrowsingPrefs({ hideRecommendations })}
            label={t('settings.prefs.hideRecommendations')}
            description={t('settings.prefs.hideRecommendationsDesc')}
            testId="toggle-hide-recommendations"
          />
          <Switch
            checked={browsingPrefs.relativeDates}
            onCheckedChange={relativeDates => updateBrowsingPrefs({ relativeDates })}
            label={t('settings.prefs.relativeDates')}
            description={t('settings.prefs.relativeDatesDesc')}
            testId="toggle-relative-dates"
          />
          <Switch
            checked={browsingPrefs.syncUrlSearch}
            onCheckedChange={syncUrlSearch => updateBrowsingPrefs({ syncUrlSearch })}
            label={t('settings.prefs.syncUrlSearch')}
            description={t('settings.prefs.syncUrlSearchDesc')}
            testId="toggle-sync-url"
          />
        </div>
      </section>
    </div>
  )

  const renderLanguageContent = () => (
    <div className="dkf-appearance-body" data-testid="settings-language-panel">
      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">
          <Globe size={15} />
          <span>{t('settings.lang.section')}</span>
        </h3>
        <RadioGroup
          variant="cards"
          ariaLabel={t('common.language')}
          value={locale}
          onValueChange={next => setLocale(next)}
          options={localeOptions}
          testId="settings-locale-radiogroup"
        />
      </section>

      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">{t('settings.lang.formatPreview')}</h3>
        <div className="dkf-settings-format-grid">
          <div className="dkf-settings-format-card">
            <span className="dkf-settings-format-card__label">{t('settings.lang.localClock')}</span>
            <span className="dkf-settings-format-card__val dkf-tabular">{sampleDatePreview}</span>
          </div>
          <div className="dkf-settings-format-card">
            <span className="dkf-settings-format-card__label">{t('settings.lang.compactCount')}</span>
            <span className="dkf-settings-format-card__val dkf-tabular">
              {formatCompactCount(128400, locale)}
            </span>
          </div>
          <div className="dkf-settings-format-card">
            <span className="dkf-settings-format-card__label">{t('settings.lang.fileVolume')}</span>
            <span className="dkf-settings-format-card__val dkf-tabular">
              {formatByteSize(48_234_500, locale)}
            </span>
          </div>
        </div>
      </section>
    </div>
  )

  const renderShortcutsContent = () => (
    <div className="dkf-appearance-body" data-testid="settings-shortcuts-panel">
      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">
          <Keyboard size={15} />
          <span>{t('settings.shortcuts.globalGroup')}</span>
        </h3>
        <div className="dkf-shortcut-list">
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.focusSearch')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>/</Kbd>
              <Kbd>Ctrl K</Kbd>
            </span>
          </div>
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.openHelp')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>?</Kbd>
            </span>
          </div>
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.openAppearance')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>Esc</Kbd>
            </span>
          </div>
        </div>
      </section>

      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">{t('settings.shortcuts.navigationGroup')}</h3>
        <div className="dkf-shortcut-list">
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.pageFlip')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>←</Kbd>
              <Kbd>→</Kbd>
            </span>
          </div>
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.lightboxZoom')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>+</Kbd>
              <Kbd>-</Kbd>
              <Kbd>0</Kbd>
            </span>
          </div>
        </div>
      </section>

      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">{t('settings.shortcuts.editorGroup')}</h3>
        <div className="dkf-shortcut-list">
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.boldItalic')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>Ctrl B</Kbd>
              <Kbd>Ctrl I</Kbd>
            </span>
          </div>
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.submitComment')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>Ctrl Enter</Kbd>
            </span>
          </div>
        </div>
      </section>

      <section className="dkf-appearance-section">
        <h3 className="dkf-appearance-heading">{t('settings.shortcuts.playerGroup')}</h3>
        <div className="dkf-shortcut-list">
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.playPause')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>Space</Kbd>
            </span>
          </div>
          <div className="dkf-shortcut-row">
            <span>{t('settings.shortcuts.fullscreenMute')}</span>
            <span className="dkf-shortcut-row__keys">
              <Kbd>F</Kbd>
              <Kbd>M</Kbd>
              <Kbd>D</Kbd>
            </span>
          </div>
        </div>
      </section>
    </div>
  )

  return (
    <Dialog
      size="xl"
      scrollBody={false}
      open={appearanceOpen}
      onOpenChange={setAppearanceOpen}
      onOpenChangeComplete={nextOpen => {
        if (!nextOpen) setQuery('')
      }}
      title={t('settings.title')}
      description={t('settings.subtitle')}
      closeLabel={t('common.close')}
      testId="settings-center-dialog"
    >
      <div className="dkf-settings-workbench">
        <div className="dkf-settings-workbench__search">
          <TextField
            value={query}
            onValueChange={setQuery}
            leadingIcon={<Search size={15} />}
            placeholder={t('settings.searchPlaceholder')}
            aria-label={t('settings.searchPlaceholder')}
            clearLabel={t('common.clearInput')}
            testId="settings-search-input"
          />
        </div>

        {isSearching ? (
          <ScrollArea
            bleed="md"
            className="dkf-settings-workbench__results"
            testId="settings-search-results"
            viewportTestId="settings-search-scroll-viewport"
          >
            {!hasAnySearchMatch ? (
              <EmptyState
                title={t('settings.noResults')}
                action={
                  <Button size="sm" variant="secondary" shape="capsule" onClick={() => setQuery('')}>
                    {t('home.clearSearch')}
                  </Button>
                }
              />
            ) : (
              <div className="dkf-settings-workbench__results-content">
                {showAppearanceGroup ? renderAppearanceContent() : null}
                {showPreferencesGroup ? renderPreferencesContent() : null}
                {showLanguageGroup ? renderLanguageContent() : null}
                {showShortcutsGroup ? renderShortcutsContent() : null}
              </div>
            )}
          </ScrollArea>
        ) : (
          <div className="dkf-settings-workbench__split">
            <aside className="dkf-settings-workbench__nav">
              <TabBar<SettingsTabId>
                items={tabItems}
                value={settingsTab}
                onValueChange={next => setSettingsTab(next)}
                orientation={isNarrow ? 'horizontal' : 'vertical'}
                ariaLabel={t('settings.title')}
                testId="settings-tabbar"
              />
            </aside>
            <ScrollArea
              bleed="md"
              className="dkf-settings-workbench__content-scroll"
              viewportTestId="settings-content-scroll-viewport"
            >
              <div className="dkf-settings-workbench__content">
                {settingsTab === 'appearance'
                  ? renderAppearanceContent()
                  : settingsTab === 'preferences'
                    ? renderPreferencesContent()
                    : settingsTab === 'language'
                      ? renderLanguageContent()
                      : renderShortcutsContent()}
              </div>
            </ScrollArea>
          </div>
        )}
      </div>
    </Dialog>
  )
}

export default SettingsCenterModal
