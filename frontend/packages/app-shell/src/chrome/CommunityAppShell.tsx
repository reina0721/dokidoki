import {
  AcrylicSurface,
  AnimatedIcon,
  AnimatedStateIcon,
  Autocomplete,
  Avatar,
  Badge,
  BrandLogo,
  Button,
  CheckCircle2,
  CollapsibleRegion,
  DropdownMenu,
  ExternalLink,
  Film,
  Flame,
  FolderHeart,
  Globe,
  History,
  Keyboard,
  LogIn,
  LogOut,
  MessageCircle,
  Popover,
  ProgressBar,
  ProgressRing,
  RefreshCw,
  RollingNumber,
  Search,
  Segmented,
  Settings,
  SoftIconButton,
  StageBootVeil,
  Tooltip,
  Upload,
  Wifi,
  WifiOff,
  X,
  renderDesignSystemLink,
  resolveTransitionOriginFromEvent,
  useDesignSystemLinkRenderer,
  useIntentPreload,
  type AnimatedIconName,
  type AutocompleteSuggestionGroup,
  type MenuEntry,
  type StageBootVeilProps,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES, type SupportedLocale, type TranslationKey } from '@dokidoki/i18n'
import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type MouseEvent,
  type ReactNode,
} from 'react'
import {
  RECENT_SEARCH_STORAGE_KEY,
  parseDirectJumpToken,
  useAppShell,
  type DirectJumpTarget,
  type ShellStageMode,
} from '../intents-and-slots/index.tsx'

export type ShellNavDestinationId = 'discover' | 'following' | 'partitions' | 'library' | 'studio'
export type ShellLayoutMode = 'standard' | 'wide' | 'immersive' | 'viewport-locked'

interface NavDestination {
  readonly id: ShellNavDestinationId
  readonly labelKey: TranslationKey
  readonly iconName: AnimatedIconName
}

const NAV_DESTINATIONS: readonly NavDestination[] = [
  { id: 'discover', labelKey: 'nav.discover', iconName: 'compass' },
  { id: 'following', labelKey: 'nav.following', iconName: 'flame' },
  { id: 'partitions', labelKey: 'nav.partitions', iconName: 'layers' },
  { id: 'library', labelKey: 'nav.library', iconName: 'folder-heart' },
  { id: 'studio', labelKey: 'nav.studio', iconName: 'upload' },
]

const LOCALE_LABELS: Record<SupportedLocale, string> = {
  'zh-Hans': '简体中文',
  'zh-Hant': '繁體中文',
  en: 'English',
  ja: '日本語',
  ko: '한국어',
}

const TRENDING_TOPICS = ['4K 舞台', 'OtoMAD', '水彩插画', 'VOCALOID'] as const
const SHELL_INSET_STYLE_ATTR = 'data-dkf-shell-inset'

export interface CommunityAppShellProps {
  readonly activeNav?: ShellNavDestinationId
  readonly onSelectNav?: (id: ShellNavDestinationId) => void
  readonly stageMode?: ShellStageMode
  readonly onStageModeChange?: (next: ShellStageMode) => void
  readonly onDirectJump?: (target: DirectJumpTarget) => void
  readonly searchQuery?: string
  readonly onSearchQueryChange?: (next: string) => void
  readonly onSearchSubmit?: (query: string) => void
  readonly layout?: ShellLayoutMode
  readonly routeLoading?: boolean
  /** Optional opt-in Stage Boot Veil config for heavy CSR workbenches (omitted on standard SSR pages). */
  readonly bootVeil?: Pick<StageBootVeilProps, 'ready' | 'label' | 'progress' | 'minDwellMs'>
  readonly bottomSlot?: ReactNode
  readonly children: ReactNode
}

/**
 * Borderless Community Application Shell:
 * - Top 2px route progress bar (`TopRouteProgressBar`).
 * - Translucent floating capsule TopBar with `BrandLogo`, `Autocomplete` instant search
 *   (recent history + trending topics + `/` shortcut hint), single-choice Locale `DropdownMenu`,
 *   Settings Workbench trigger, Day/Night circular transition button, and Account `DropdownMenu`
 *   (preventing accidental single-click sign-out).
 * - Desktop left floating capsule Dock with `Tooltip` labels + Mobile safe-area bottom capsule Dock.
 * - Multi-mode layout slots (`standard | wide | immersive | viewport-locked`) and `bottomSlot`
 *   automatic inset coordination with `ToastStack` without polluting `document.documentElement.style`.
 */
export function CommunityAppShell({
  activeNav = 'discover',
  onSelectNav,
  stageMode: controlledStageMode,
  onStageModeChange,
  onDirectJump,
  searchQuery: controlledSearch,
  onSearchQueryChange,
  onSearchSubmit,
  layout = 'standard',
  routeLoading = false,
  bootVeil,
  bottomSlot,
  children,
}: CommunityAppShellProps) {
  const {
    ports,
    locale,
    setLocale,
    t,
    visualPrefs,
    browsingPrefs,
    stageMode: contextStageMode,
    setStageMode: setContextStageMode,
    isDark,
    toggleDarkMode,
    appearanceOpen,
    openSettingsCenter,
    preloadSettingsCenter,
    setLocalRouteLoading,
    networkStatus,
    versionSkewExhausted,
    clearVersionSkewNotice,
    backgroundTasks,
    removeBackgroundTask,
    clearCompletedBackgroundTasks,
    registerSearchInput,
    searchShortcutPulse,
    session,
    openLoginModal,
    signOut,
    confirm,
  } = useAppShell()

  const shellSourceId = useId()
  const settingsPreload = useIntentPreload(preloadSettingsCenter)

  useEffect(() => {
    setLocalRouteLoading(shellSourceId, routeLoading)
    return () => {
      setLocalRouteLoading(shellSourceId, false)
    }
  }, [routeLoading, setLocalRouteLoading, shellSourceId])

  const linkRenderer = useDesignSystemLinkRenderer()
  const bottomSlotRef = useRef<HTMLElement | null>(null)
  const [localSearch, setLocalSearch] = useState('')
  const [recentSearches, setRecentSearches] = useState<readonly string[]>([])
  const [searchShake, setSearchShake] = useState(0)
  const [chromeMetrics, setChromeMetrics] = useState(() => ports.viewport.getWindowChromeMetrics())

  const searchValue = controlledSearch ?? localSearch
  const effectiveStageMode = controlledStageMode ?? contextStageMode
  const handleStageSwitch = useCallback(
    (next: ShellStageMode) => {
      setContextStageMode(next)
      onStageModeChange?.(next)
    },
    [onStageModeChange, setContextStageMode],
  )
  const hasBottomSlot = Boolean(bottomSlot)

  useEffect(() => {
    let cancelled = false
    void ports.storage.getJSON<readonly string[]>(RECENT_SEARCH_STORAGE_KEY).then(saved => {
      if (cancelled || !Array.isArray(saved)) return
      setRecentSearches(saved.filter(x => typeof x === 'string' && x.trim().length > 0).slice(0, 6))
    })
    return () => {
      cancelled = true
    }
  }, [ports])

  useEffect(() => {
    if (typeof window === 'undefined') return
    const syncChrome = () => setChromeMetrics(ports.viewport.getWindowChromeMetrics())
    syncChrome()
    window.addEventListener('resize', syncChrome, { passive: true })
    return () => window.removeEventListener('resize', syncChrome)
  }, [ports])

  // Dynamically measure bottomSlot height via ResizeObserver so mini-players or bulk bars never collide with ToastStack
  useEffect(() => {
    if (typeof document === 'undefined') return
    let styleEl = document.head.querySelector<HTMLStyleElement>(`style[${SHELL_INSET_STYLE_ATTR}="true"]`)
    if (!hasBottomSlot) {
      styleEl?.remove()
      return
    }
    if (!styleEl) {
      styleEl = document.createElement('style')
      styleEl.setAttribute(SHELL_INSET_STYLE_ATTR, 'true')
      document.head.appendChild(styleEl)
    }

    const syncHeight = () => {
      const measured = bottomSlotRef.current?.getBoundingClientRect().height ?? 0
      const insetPx = measured > 0 ? Math.ceil(measured + 16) : 68
      if (styleEl) {
        styleEl.textContent = `:root { --dkf-shell-bottom-inset: ${insetPx}px; }`
      }
    }

    syncHeight()
    const ro =
      typeof ResizeObserver !== 'undefined' && bottomSlotRef.current
        ? new ResizeObserver(syncHeight)
        : null
    if (ro && bottomSlotRef.current) {
      ro.observe(bottomSlotRef.current)
    }

    return () => {
      ro?.disconnect()
      styleEl?.remove()
    }
  }, [hasBottomSlot])

  const persistRecentSearches = useCallback(
    (next: readonly string[]) => {
      setRecentSearches(next)
      void ports.storage.setJSON(RECENT_SEARCH_STORAGE_KEY, next)
    },
    [ports.storage],
  )

  const updateSearch = (next: string) => {
    setLocalSearch(next)
    onSearchQueryChange?.(next)
  }

  const handleCommitSearch = (rawQuery: string) => {
    const trimmed = rawQuery.trim()
    if (trimmed.length === 0) {
      setSearchShake(c => c + 1)
      return
    }
    const deduped = [trimmed, ...recentSearches.filter(q => q !== trimmed)].slice(0, 6)
    persistRecentSearches(deduped)
    const directTarget = parseDirectJumpToken(trimmed)
    if (directTarget && onDirectJump) {
      onDirectJump(directTarget)
      return
    }
    onSearchSubmit?.(trimmed)
  }

  const handleClearSearchHistory = useCallback(() => {
    void confirm({
      severity: 'warning',
      title: t('alert.clearHistoryTitle'),
      description: t('alert.clearHistoryDesc'),
      confirmLabel: t('alert.clearHistoryConfirm'),
      cancelLabel: t('common.cancel'),
    }).then(accepted => {
      if (accepted) persistRecentSearches([])
    })
  }, [confirm, persistRecentSearches, t])

  const searchGroups = useMemo<readonly AutocompleteSuggestionGroup[]>(() => {
    const groups: AutocompleteSuggestionGroup[] = []
    const liveDirect = parseDirectJumpToken(searchValue)
    if (liveDirect) {
      groups.push({
        id: 'direct-jump',
        label: t('search.directJumpGroup'),
        items: [
          {
            id: `direct-${liveDirect.ref}`,
            value: liveDirect.ref,
            leading: <ExternalLink size={14} style={{ color: 'var(--dkf-accent-text)' }} />,
          },
        ],
      })
    }
    if (recentSearches.length > 0) {
      groups.push({
        id: 'recent',
        label: t('search.recent'),
        action: (
          <Button
            size="sm"
            variant="tertiary"
            testId="shell-search-clear-history"
            className="dkf-shell-clear-history-btn"
            onMouseDown={e => e.preventDefault()}
            onClick={handleClearSearchHistory}
          >
            {t('search.clearHistory')}
          </Button>
        ),
        items: recentSearches.map(term => ({
          id: `recent-${term}`,
          value: term,
          leading: <History size={14} />,
          removeLabel: `${t('common.clearInput')} ${term}`,
          onRemove: () => persistRecentSearches(recentSearches.filter(x => x !== term)),
        })),
      })
    }

    if (!browsingPrefs.hideTrending) {
      groups.push({
        id: 'trending',
        label: t('search.trending'),
        items: TRENDING_TOPICS.map((topic, idx) => ({
          id: `trend-${idx}`,
          value: topic,
          leading: <Flame size={14} style={{ color: 'var(--dkf-accent-text)' }} />,
        })),
      })
    }
    return groups
  }, [browsingPrefs.hideTrending, handleClearSearchHistory, persistRecentSearches, recentSearches, searchValue, t])

  const localeMenuItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        type: 'radio-group',
        id: 'locale-radios',
        label: t('common.language'),
        value: locale,
        onValueChange: next => setLocale(next as SupportedLocale),
        options: SUPPORTED_LOCALES.map(code => ({
          value: code,
          label: LOCALE_LABELS[code],
        })),
      },
    ],
    [locale, setLocale, t],
  )

  const accountMenuItems = useMemo<readonly MenuEntry[]>(
    () => [
      {
        id: 'watch-later',
        label: t('account.watchLater'),
        icon: <FolderHeart size={15} />,
        onSelect: () => onSelectNav?.('library'),
      },
      {
        id: 'studio',
        label: t('account.studio'),
        icon: <Upload size={15} />,
        onSelect: () => onSelectNav?.('studio'),
      },
      {
        id: 'settings',
        label: t('account.settings'),
        icon: <Settings size={15} />,
        onSelect: () => openSettingsCenter('appearance'),
      },
      {
        id: 'shortcuts',
        label: t('account.shortcuts'),
        icon: <Keyboard size={15} />,
        shortcut: '?',
        onSelect: () => openSettingsCenter('shortcuts'),
      },
      { type: 'separator', id: 'account-sep' },
      {
        id: 'logout',
        label: t('nav.logout'),
        icon: <LogOut size={15} />,
        danger: true,
        onSelect: signOut,
      },
    ],
    [onSelectNav, openSettingsCenter, signOut, t],
  )

  const handleToggleDark = (event: MouseEvent<HTMLButtonElement>) => {
    void toggleDarkMode(resolveTransitionOriginFromEvent(event))
  }

  const shellHostStyle = useMemo(
    () =>
      ({
        ['--dkf-window-titlebar-inset' as string]: `${chromeMetrics.titleBarHeight}px`,
        ['--dkf-window-controls-inline-start' as string]: `${chromeMetrics.leadingControlsInset}px`,
        ['--dkf-window-controls-inline-end' as string]: `${chromeMetrics.trailingControlsInset}px`,
      }) as CSSProperties,
    [chromeMetrics],
  )

  const runningTasksCount = useMemo(
    () => backgroundTasks.filter(task => task.status === 'running').length,
    [backgroundTasks],
  )
  const completedTasksCount = useMemo(
    () => backgroundTasks.filter(task => task.status === 'completed').length,
    [backgroundTasks],
  )
  const aggregateTaskProgress = useMemo<number | null>(() => {
    const running = backgroundTasks.filter(task => task.status === 'running')
    if (running.length === 0) return backgroundTasks.length > 0 ? 100 : null
    const determinate = running.filter(
      (task): task is typeof task & { readonly progress: number } => typeof task.progress === 'number',
    )
    if (determinate.length === 0) return null
    const avg = determinate.reduce((acc, item) => acc + item.progress, 0) / determinate.length
    return Math.round(Math.max(0, Math.min(100, avg)))
  }, [backgroundTasks])

  const showConnectivityBanner = networkStatus !== 'online' || versionSkewExhausted

  return (
    <div
      className="dkf-shell"
      style={shellHostStyle}
      data-layout={layout}
      data-network-status={networkStatus}
      data-has-bottom-slot={hasBottomSlot ? 'true' : undefined}
    >
      {bootVeil ? (
        <StageBootVeil
          scope="viewport"
          ready={bootVeil.ready}
          label={bootVeil.label}
          progress={bootVeil.progress}
          minDwellMs={bootVeil.minDwellMs}
          testId="shell-stage-boot-veil"
        />
      ) : null}

      <header className="dkf-shell-topbar">
        <AcrylicSurface
          tier="floating"
          radius="pill"
          className="dkf-shell-topbar__bar"
          data-testid="shell-topbar"
        >
          {renderDesignSystemLink(linkRenderer, {
            href: '/',
            className: 'dkf-shell-brand',
            'data-testid': 'shell-brand-link',
            onClick: e => {
              onSelectNav?.('discover')
              if (onSelectNav && typeof window !== 'undefined' && window.location.pathname === '/') {
                e.preventDefault()
              }
            },
            children: <BrandLogo />,
          })}

          <div className="dkf-shell-stage-switch">
            <Segmented<ShellStageMode>
              size="sm"
              variant="soft"
              ariaLabel={t('stage.switcherLabel')}
              value={effectiveStageMode}
              onValueChange={handleStageSwitch}
              testId="shell-stage-segmented"
              options={[
                { id: 'media', label: t('stage.modeMedia'), icon: <Film size={14} /> },
                { id: 'community', label: t('stage.modeCommunity'), icon: <MessageCircle size={14} /> },
              ]}
            />
          </div>

          <div
            className="dkf-shell-search"
            data-testid="shell-search-wrap"
            data-shortcut-pulse={
              searchShortcutPulse > 0
                ? searchShortcutPulse % 2 === 1
                  ? 'odd'
                  : 'even'
                : undefined
            }
          >
            <Autocomplete
              inputRef={registerSearchInput}
              value={searchValue}
              onValueChange={updateSearch}
              onSubmit={handleCommitSearch}
              groups={searchGroups}
              shortcutHint="/"
              shakeTrigger={searchShake}
              placeholder={t('common.searchPlaceholder')}
              clearLabel={t('common.clearInput')}
              leadingIcon={<Search size={15} />}
              ariaLabel={t('common.searchPlaceholder')}
              testId="shell-search-input"
            />
          </div>

          <div className="dkf-shell-actions">
            {backgroundTasks.length > 0 ? (
              <Popover
                align="end"
                testId="shell-bg-tasks-popover"
                trigger={
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    aria-label={t('tasks.trayLabel')}
                    testId="shell-bg-tasks-trigger"
                    className="dkf-shell-tasks-pill"
                  >
                    <ProgressRing
                      value={runningTasksCount > 0 ? aggregateTaskProgress : 100}
                      size={16}
                      thickness={2.4}
                      tone={
                        backgroundTasks.some(item => item.status === 'error')
                          ? 'danger'
                          : runningTasksCount === 0
                            ? 'success'
                            : 'accent'
                      }
                      ariaLabel={t('tasks.trayLabel')}
                    />
                    <span className="dkf-tabular">
                      <RollingNumber value={runningTasksCount > 0 ? runningTasksCount : backgroundTasks.length} />
                    </span>
                  </Button>
                }
              >
                <div className="dkf-shell-tasks-tray" data-testid="shell-bg-tasks-tray">
                  <div className="dkf-shell-tasks-tray__head">
                    <span className="dkf-shell-tasks-tray__title">{t('tasks.trayLabel')}</span>
                    <div className="dkf-shell-tasks-tray__head-actions">
                      {runningTasksCount > 0 ? (
                        <Badge tone="soft">{t('tasks.runningCount', { count: runningTasksCount })}</Badge>
                      ) : null}
                      {completedTasksCount > 0 ? (
                        <Button
                          size="sm"
                          variant="tertiary"
                          testId="shell-bg-tasks-clear"
                          onClick={clearCompletedBackgroundTasks}
                        >
                          {t('tasks.clearCompleted')}
                        </Button>
                      ) : null}
                    </div>
                  </div>
                  <div className="dkf-shell-tasks-tray__list">
                    {backgroundTasks.map(task => (
                      <div
                        key={task.id}
                        data-testid={`shell-bg-task-${task.id}`}
                        className="dkf-shell-task-row"
                      >
                        <div className="dkf-shell-task-row__top">
                          <span className="dkf-shell-task-row__title">{task.title}</span>
                          <div className="dkf-shell-task-row__actions">
                            {task.status === 'error' && task.onRetry ? (
                              <SoftIconButton
                                size="xs"
                                label={t('common.retry')}
                                onClick={task.onRetry}
                                data-testid={`shell-bg-task-retry-${task.id}`}
                              >
                                <RefreshCw size={13} />
                              </SoftIconButton>
                            ) : null}
                            <SoftIconButton
                              size="xs"
                              label={t('common.close')}
                              onClick={() => {
                                task.onCancel?.()
                                removeBackgroundTask(task.id)
                              }}
                              data-testid={`shell-bg-task-remove-${task.id}`}
                            >
                              <X size={13} />
                            </SoftIconButton>
                          </div>
                        </div>
                        {task.detail ? (
                          <span className="dkf-shell-task-row__detail">{task.detail}</span>
                        ) : null}
                        <ProgressBar
                          value={task.status === 'completed' ? 100 : task.progress}
                          height={4}
                          tone={
                            task.status === 'completed'
                              ? 'success'
                              : task.status === 'error'
                                ? 'danger'
                                : 'accent'
                          }
                          ariaLabel={task.title}
                        />
                        <span className="dkf-shell-task-row__status dkf-tabular">
                          {task.status === 'completed'
                            ? t('tasks.completed')
                            : task.status === 'error'
                              ? t('tasks.failed')
                              : typeof task.progress === 'number'
                                ? `${Math.round(task.progress)}%`
                                : t('common.loading')}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              </Popover>
            ) : null}

            <DropdownMenu
              align="end"
              testId="locale-menu"
              items={localeMenuItems}
              trigger={
                <SoftIconButton label={t('common.language')} data-testid="locale-popover-trigger">
                  <Globe size={18} />
                </SoftIconButton>
              }
            />

            <SoftIconButton
              label={t('nav.appearance')}
              active={appearanceOpen}
              className="dkf-settings-gear-trigger"
              onClick={() => openSettingsCenter('appearance')}
              {...settingsPreload.handlers}
              data-testid="open-appearance-btn"
            >
              <Settings size={18} />
            </SoftIconButton>

            <SoftIconButton
              label={isDark ? t('appearance.light') : t('appearance.dark')}
              onClick={handleToggleDark}
              data-testid="theme-toggle-btn"
            >
              <AnimatedStateIcon kind="sun-moon" active={isDark} size={18} />
            </SoftIconButton>

            {session.authenticated ? (
              <DropdownMenu
                align="end"
                testId="shell-account-menu"
                items={accountMenuItems}
                header={
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <Avatar size="xs" fallback={session.displayName} />
                    <span style={{ fontSize: '13px', fontWeight: 750, color: 'var(--dkf-text-1)' }}>
                      {session.displayName}
                    </span>
                  </div>
                }
                trigger={
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    aria-label={t('account.menuLabel')}
                    data-testid="shell-account-btn"
                  >
                    <Avatar size="xs" fallback={session.displayName} />
                    <span>{session.displayName}</span>
                  </Button>
                }
              />
            ) : (
              <Button
                size="sm"
                variant="primary"
                shape="capsule"
                onClick={openLoginModal}
                data-testid="shell-login-btn"
              >
                <LogIn size={14} />
                <span>{t('nav.login')}</span>
              </Button>
            )}
          </div>
        </AcrylicSurface>

        <div className="dkf-shell-status-strip-wrap">
          <CollapsibleRegion open={showConnectivityBanner} testId="shell-connectivity-region">
            <div
              role="status"
              aria-live="polite"
              data-testid="shell-connectivity-banner"
              data-banner-kind={
                networkStatus === 'offline'
                  ? 'offline'
                  : versionSkewExhausted
                    ? 'version-skew'
                    : 'reconnected'
              }
              className={[
                'dkf-shell-status-strip',
                networkStatus === 'offline'
                  ? 'dkf-shell-status-strip--offline'
                  : versionSkewExhausted
                    ? 'dkf-shell-status-strip--skew'
                    : 'dkf-shell-status-strip--reconnected',
              ].join(' ')}
            >
              <span className="dkf-shell-status-strip__msg">
                {networkStatus === 'offline' ? (
                  <>
                    <WifiOff size={14} aria-hidden="true" />
                    <span>{t('network.offlineBanner')}</span>
                  </>
                ) : versionSkewExhausted ? (
                  <>
                    <RefreshCw size={14} aria-hidden="true" />
                    <span>{t('error.versionSkewDesc')}</span>
                  </>
                ) : (
                  <>
                    <Wifi size={14} aria-hidden="true" />
                    <span>{t('network.reconnectedBanner')}</span>
                  </>
                )}
              </span>
              {versionSkewExhausted && networkStatus !== 'offline' ? (
                <div className="dkf-shell-status-strip__actions">
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    testId="shell-version-skew-reload-btn"
                    onClick={() => {
                      ports.navigation.clearVersionSkewReloadGuard()
                      clearVersionSkewNotice()
                      ports.navigation.attemptVersionSkewReload(
                        typeof window !== 'undefined' ? window.location.href : undefined,
                      )
                    }}
                  >
                    {t('error.reloadApp')}
                  </Button>
                </div>
              ) : networkStatus === 'reconnected' ? (
                <CheckCircle2 size={15} aria-hidden="true" className="dkf-shell-status-strip__check" />
              ) : null}
            </div>
          </CollapsibleRegion>
        </div>
      </header>

      {layout !== 'immersive' ? (
        <>
          <nav aria-label="Primary Desktop Dock">
            <AcrylicSurface
              tier="floating"
              radius="pill"
              tinted={visualPrefs.coloredDock}
              className="dkf-shell-dock"
              data-testid="shell-desktop-dock"
            >
              {NAV_DESTINATIONS.map(item => (
                <Tooltip key={item.id} side="right" content={t(item.labelKey)}>
                  <SoftIconButton
                    label={t(item.labelKey)}
                    active={activeNav === item.id}
                    onTinted={visualPrefs.coloredDock}
                    dockIndicator="left"
                    onClick={() => onSelectNav?.(item.id)}
                    data-testid={`dock-item-${item.id}`}
                  >
                    <AnimatedIcon
                      name={item.iconName}
                      size={20}
                      active={activeNav === item.id}
                      trigger="hover"
                    />
                  </SoftIconButton>
                </Tooltip>
              ))}
              <span className="dkf-shell-dock__divider" aria-hidden="true" />
              <Tooltip side="right" content={t('nav.appearance')}>
                <SoftIconButton
                  label={t('nav.appearance')}
                  active={appearanceOpen}
                  onTinted={visualPrefs.coloredDock}
                  className="dkf-settings-gear-trigger"
                  onClick={() => openSettingsCenter('appearance')}
                  {...settingsPreload.handlers}
                  data-testid="dock-appearance-btn"
                >
                  <Settings size={18} />
                </SoftIconButton>
              </Tooltip>
              <Tooltip side="right" content={isDark ? t('appearance.light') : t('appearance.dark')}>
                <SoftIconButton
                  label={isDark ? t('appearance.light') : t('appearance.dark')}
                  onTinted={visualPrefs.coloredDock}
                  onClick={handleToggleDark}
                  data-testid="dock-theme-toggle-btn"
                >
                  <AnimatedStateIcon kind="sun-moon" active={isDark} size={18} />
                </SoftIconButton>
              </Tooltip>
            </AcrylicSurface>
          </nav>

          <nav aria-label="Primary Mobile Dock">
            <AcrylicSurface
              tier="floating"
              radius="pill"
              tinted={visualPrefs.coloredDock}
              className="dkf-shell-mobile-dock"
              data-testid="shell-mobile-dock"
            >
              {NAV_DESTINATIONS.map(item => (
                <SoftIconButton
                  key={item.id}
                  label={t(item.labelKey)}
                  active={activeNav === item.id}
                  onTinted={visualPrefs.coloredDock}
                  dockIndicator="bottom"
                  onClick={() => onSelectNav?.(item.id)}
                >
                  <AnimatedIcon
                    name={item.iconName}
                    size={20}
                    active={activeNav === item.id}
                    trigger="hover"
                  />
                </SoftIconButton>
              ))}
            </AcrylicSurface>
          </nav>
        </>
      ) : null}

      <main className="dkf-shell-main">{children}</main>

      {bottomSlot ? (
        <aside ref={bottomSlotRef} className="dkf-shell-bottom-slot" data-testid="shell-bottom-slot">
          <AcrylicSurface tier="floating" radius="lg" className="dkf-shell-bottom-slot__bar">
            {bottomSlot}
          </AcrylicSurface>
        </aside>
      ) : null}
    </div>
  )
}
