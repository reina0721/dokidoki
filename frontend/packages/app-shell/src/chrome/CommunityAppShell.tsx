import {
  AcrylicSurface,
  AnimatedStateIcon,
  Autocomplete,
  Avatar,
  BrandLogo,
  Button,
  Compass,
  DropdownMenu,
  Flame,
  FolderHeart,
  Globe,
  History,
  Keyboard,
  Layers,
  LogIn,
  LogOut,
  Search,
  Settings,
  SoftIconButton,
  Tooltip,
  Upload,
  renderDesignSystemLink,
  resolveTransitionOriginFromEvent,
  useDesignSystemLinkRenderer,
  type AutocompleteSuggestionGroup,
  type MenuEntry,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES, type SupportedLocale, type TranslationKey } from '@dokidoki/i18n'
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type MouseEvent,
  type ReactNode,
} from 'react'
import { RECENT_SEARCH_STORAGE_KEY, useAppShell } from '../intents-and-slots/index.tsx'
import { TopRouteProgressBar } from './TopRouteProgressBar.tsx'

export type ShellNavDestinationId = 'discover' | 'following' | 'partitions' | 'library' | 'studio'
export type ShellLayoutMode = 'standard' | 'wide' | 'immersive' | 'viewport-locked'

interface NavDestination {
  readonly id: ShellNavDestinationId
  readonly labelKey: TranslationKey
  readonly icon: ReactNode
}

const NAV_DESTINATIONS: readonly NavDestination[] = [
  { id: 'discover', labelKey: 'nav.discover', icon: <Compass size={19} /> },
  { id: 'following', labelKey: 'nav.following', icon: <Flame size={19} /> },
  { id: 'partitions', labelKey: 'nav.partitions', icon: <Layers size={19} /> },
  { id: 'library', labelKey: 'nav.library', icon: <FolderHeart size={19} /> },
  { id: 'studio', labelKey: 'nav.studio', icon: <Upload size={19} /> },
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
  readonly searchQuery?: string
  readonly onSearchQueryChange?: (next: string) => void
  readonly onSearchSubmit?: (query: string) => void
  readonly layout?: ShellLayoutMode
  readonly routeLoading?: boolean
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
  searchQuery: controlledSearch,
  onSearchQueryChange,
  onSearchSubmit,
  layout = 'standard',
  routeLoading = false,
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
    isDark,
    toggleDarkMode,
    appearanceOpen,
    openSettingsCenter,
    registerSearchInput,
    searchShortcutPulse,
    session,
    openLoginModal,
    signOut,
    confirm,
  } = useAppShell()

  const linkRenderer = useDesignSystemLinkRenderer()
  const bottomSlotRef = useRef<HTMLElement | null>(null)
  const [localSearch, setLocalSearch] = useState('')
  const [recentSearches, setRecentSearches] = useState<readonly string[]>([])
  const [searchShake, setSearchShake] = useState(0)
  const [chromeMetrics, setChromeMetrics] = useState(() => ports.viewport.getWindowChromeMetrics())

  const searchValue = controlledSearch ?? localSearch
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
  }, [browsingPrefs.hideTrending, handleClearSearchHistory, persistRecentSearches, recentSearches, t])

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

  return (
    <div
      className="dkf-shell"
      style={shellHostStyle}
      data-layout={layout}
      data-has-bottom-slot={hasBottomSlot ? 'true' : undefined}
    >
      <TopRouteProgressBar active={routeLoading} />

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
                    {item.icon}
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
                  {item.icon}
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
