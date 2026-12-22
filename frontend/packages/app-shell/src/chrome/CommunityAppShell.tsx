import {
  AcrylicSurface,
  Button,
  Compass,
  Flame,
  FolderHeart,
  Globe,
  Layers,
  LogIn,
  LogOut,
  Moon,
  Palette,
  Popover,
  Search,
  SoftIconButton,
  Sparkles,
  Sun,
  TextField,
  Upload,
  User,
  resolveTransitionOriginFromEvent,
} from '@dokidoki/design-system'
import { SUPPORTED_LOCALES, type SupportedLocale, type TranslationKey } from '@dokidoki/i18n'
import { useState, type MouseEvent, type ReactNode } from 'react'
import { useAppShell } from '../intents-and-slots/index.tsx'

export type ShellNavDestinationId = 'discover' | 'following' | 'partitions' | 'library' | 'studio'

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

export interface CommunityAppShellProps {
  readonly activeNav?: ShellNavDestinationId
  readonly onSelectNav?: (id: ShellNavDestinationId) => void
  readonly searchQuery?: string
  readonly onSearchQueryChange?: (next: string) => void
  readonly onSearchSubmit?: (query: string) => void
  readonly children: ReactNode
}

/**
 * Borderless Community Application Shell:
 * - Translucent floating capsule TopBar with borderless search box, language selector,
 *   KIRAKIRA Appearance panel trigger, Day/Night circular transition button, and Login capsule.
 * - Desktop left floating capsule Dock + Mobile safe-area bottom capsule Dock (with optional Colored Dock mode).
 */
export function CommunityAppShell({
  activeNav = 'discover',
  onSelectNav,
  searchQuery: controlledSearch,
  onSearchQueryChange,
  onSearchSubmit,
  children,
}: CommunityAppShellProps) {
  const {
    locale,
    setLocale,
    t,
    visualPrefs,
    isDark,
    toggleDarkMode,
    setAppearanceOpen,
    session,
    openLoginModal,
    signOut,
  } = useAppShell()

  const [localSearch, setLocalSearch] = useState('')
  const searchValue = controlledSearch ?? localSearch
  const updateSearch = (next: string) => {
    setLocalSearch(next)
    onSearchQueryChange?.(next)
  }

  const handleToggleDark = (event: MouseEvent<HTMLButtonElement>) => {
    void toggleDarkMode(resolveTransitionOriginFromEvent(event))
  }

  return (
    <div className="dkf-shell">
      <header className="dkf-shell-topbar">
        <AcrylicSurface tier="floating" radius="pill" className="dkf-shell-topbar__bar" data-testid="shell-topbar">
          <a
            href="/"
            className="dkf-shell-brand"
            onClick={e => {
              if (onSelectNav) {
                e.preventDefault()
                onSelectNav('discover')
              }
            }}
          >
            <span className="dkf-shell-brand__mark" aria-hidden="true">
              <Sparkles size={15} />
            </span>
            <span className="dkf-shell-brand__wordmark">DokiDoki</span>
          </a>

          <div className="dkf-shell-search">
            <TextField
              value={searchValue}
              onValueChange={updateSearch}
              onSubmitEnter={val => onSearchSubmit?.(val.trim())}
              placeholder={t('common.searchPlaceholder')}
              clearLabel={t('common.clearInput')}
              leadingIcon={<Search size={15} />}
              aria-label={t('common.searchPlaceholder')}
              data-testid="shell-search-input"
            />
          </div>

          <div className="dkf-shell-actions">
            <Popover
              trigger={
                <SoftIconButton label={t('common.language')} data-testid="locale-popover-trigger">
                  <Globe size={18} />
                </SoftIconButton>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '3px' }}>
                {SUPPORTED_LOCALES.map(code => (
                  <Button
                    key={code}
                    size="sm"
                    variant={locale === code ? 'tonal' : 'ghost'}
                    onClick={() => setLocale(code)}
                    style={{ justifyContent: 'flex-start' }}
                  >
                    {LOCALE_LABELS[code]}
                  </Button>
                ))}
              </div>
            </Popover>

            <SoftIconButton
              label={t('nav.appearance')}
              onClick={() => setAppearanceOpen(true)}
              data-testid="open-appearance-btn"
            >
              <Palette size={18} />
            </SoftIconButton>

            <SoftIconButton
              label={isDark ? t('appearance.light') : t('appearance.dark')}
              onClick={handleToggleDark}
              data-testid="theme-toggle-btn"
            >
              {isDark ? <Sun size={18} /> : <Moon size={18} />}
            </SoftIconButton>

            {session.authenticated ? (
              <Button
                size="sm"
                variant="tonal"
                shape="capsule"
                onClick={signOut}
                data-testid="shell-account-btn"
              >
                <User size={14} />
                <span>{session.displayName}</span>
                <LogOut size={13} />
              </Button>
            ) : (
              <Button
                size="sm"
                variant="filled"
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

      <nav aria-label="Primary Desktop Dock">
        <AcrylicSurface
          tier="floating"
          radius="pill"
          tinted={visualPrefs.coloredDock}
          className="dkf-shell-dock"
          data-testid="shell-desktop-dock"
        >
          {NAV_DESTINATIONS.map(item => (
            <SoftIconButton
              key={item.id}
              label={t(item.labelKey)}
              active={activeNav === item.id}
              onTinted={visualPrefs.coloredDock}
              dockIndicator="left"
              onClick={() => onSelectNav?.(item.id)}
              data-testid={`dock-item-${item.id}`}
            >
              {item.icon}
            </SoftIconButton>
          ))}
          <span className="dkf-shell-dock__divider" aria-hidden="true" />
          <SoftIconButton
            label={t('nav.appearance')}
            onTinted={visualPrefs.coloredDock}
            onClick={() => setAppearanceOpen(true)}
            data-testid="dock-appearance-btn"
          >
            <Palette size={18} />
          </SoftIconButton>
          <SoftIconButton
            label={isDark ? t('appearance.light') : t('appearance.dark')}
            onTinted={visualPrefs.coloredDock}
            onClick={handleToggleDark}
          >
            {isDark ? <Sun size={18} /> : <Moon size={18} />}
          </SoftIconButton>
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

      <main className="dkf-shell-main">{children}</main>
    </div>
  )
}
