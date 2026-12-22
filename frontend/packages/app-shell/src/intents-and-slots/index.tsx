import {
  Button,
  ColorPicker,
  DEFAULT_PALETTE_ID,
  DEFAULT_SEED_HEX,
  DEFAULT_VISUAL_PREFERENCES,
  Dialog,
  PRESET_THEME_PALETTES,
  Palette,
  PaletteCard,
  Popover,
  Sun,
  Switch,
  THEME_PREF_STORAGE_KEY,
  TextField,
  ThemeSchemeCard,
  ToastStack,
  TooltipProvider,
  applyDerivedThemeToElement,
  normalizeHexColor,
  resolveEffectiveSeedHex,
  resolveTransitionOriginFromEvent,
  runThemeCircleViewTransition,
  useToastQueue,
  type ThemeTransitionOrigin,
  type ToastPushOptions,
  type ToastTone,
  type VisualPreferencesSnapshot,
} from '@dokidoki/design-system'
import type { HostPorts } from '@dokidoki/host-ports'
import {
  DEFAULT_LOCALE,
  normalizeLocale,
  translate,
  type SupportedLocale,
  type TranslationKey,
  type TranslationParams,
} from '@dokidoki/i18n'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
} from 'react'
import { flushSync } from 'react-dom'

export interface AppShellSession {
  readonly authenticated: boolean
  readonly displayName?: string
}

interface PendingAuthIntent {
  readonly label: string
  readonly action: () => void | Promise<void>
}

export interface AppShellContextValue {
  readonly ports: HostPorts
  readonly locale: SupportedLocale
  readonly setLocale: (next: SupportedLocale) => void
  readonly t: (key: TranslationKey, params?: TranslationParams) => string
  readonly visualPrefs: VisualPreferencesSnapshot
  readonly effectiveSeedHex: string
  readonly isDark: boolean
  readonly setThemeType: (mode: VisualPreferencesSnapshot['themeType'], origin?: ThemeTransitionOrigin) => Promise<void>
  readonly toggleDarkMode: (origin?: ThemeTransitionOrigin) => Promise<void>
  readonly selectPalette: (paletteId: string) => void
  readonly setCustomSeedHex: (hex: string) => void
  readonly setAcrylicEnabled: (enabled: boolean) => void
  readonly setColoredDock: (enabled: boolean) => void
  readonly setReducedMotion: (enabled: boolean) => void
  readonly appearanceOpen: boolean
  readonly setAppearanceOpen: (open: boolean) => void
  readonly session: AppShellSession
  readonly openLoginModal: () => void
  readonly signInWithDisplayName: (displayName: string) => Promise<void>
  readonly signOut: () => void
  readonly requireAuthThen: (intentLabel: string, action: () => void | Promise<void>) => void
  readonly pushToast: (
    message: string,
    tone?: ToastTone,
    durationOrOptions?: number | ToastPushOptions,
  ) => string
}

const AppShellContext = createContext<AppShellContextValue | null>(null)

function resolveIsDark(themeType: VisualPreferencesSnapshot['themeType']): boolean {
  if (themeType === 'dark') return true
  if (themeType === 'light') return false
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  return false
}

function syncDocumentVisualState(prefs: VisualPreferencesSnapshot, isDark: boolean): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const seedHex = resolveEffectiveSeedHex(prefs)
  applyDerivedThemeToElement(root, seedHex, isDark)
  root.dataset.acrylic = prefs.acrylicEnabled ? 'on' : 'off'
  root.dataset.coloredDock = prefs.coloredDock ? 'true' : 'false'
  root.dataset.reducedMotion = prefs.reducedMotion ? 'true' : 'false'
}

export interface AppShellProviderProps {
  readonly ports: HostPorts
  readonly initialLocale?: SupportedLocale
  readonly initialSession?: AppShellSession
  readonly children: ReactNode
}

export function AppShellProvider({
  ports,
  initialLocale = DEFAULT_LOCALE,
  initialSession = { authenticated: false },
  children,
}: AppShellProviderProps) {
  const [locale, setLocaleState] = useState<SupportedLocale>(() => normalizeLocale(initialLocale))
  const [visualPrefs, setVisualPrefs] = useState<VisualPreferencesSnapshot>(DEFAULT_VISUAL_PREFERENCES)
  const [isDark, setIsDark] = useState<boolean>(() => resolveIsDark(DEFAULT_VISUAL_PREFERENCES.themeType))
  const prefsRef = useRef<VisualPreferencesSnapshot>(DEFAULT_VISUAL_PREFERENCES)
  const isDarkRef = useRef<boolean>(resolveIsDark(DEFAULT_VISUAL_PREFERENCES.themeType))
  const hasUserMutatedPrefsRef = useRef(false)
  const [appearanceOpen, setAppearanceOpen] = useState(false)
  const [session, setSession] = useState<AppShellSession>(initialSession)
  const [loginOpen, setLoginOpen] = useState(false)
  const [loginHandle, setLoginHandle] = useState('KiraCreator')
  const [pendingIntent, setPendingIntent] = useState<PendingAuthIntent | null>(null)
  const { items: toasts, pushToast, dismissToast } = useToastQueue()

  const t = useCallback(
    (key: TranslationKey, params?: TranslationParams) => translate(locale, key, params),
    [locale],
  )

  useEffect(() => {
    return ports.navigation.installHistoryPopObserver()
  }, [ports])

  useEffect(() => {
    let cancelled = false
    void ports.storage.getJSON<Partial<VisualPreferencesSnapshot>>(THEME_PREF_STORAGE_KEY).then(saved => {
      if (cancelled || hasUserMutatedPrefsRef.current) return
      if (!saved) {
        const defaultDark = resolveIsDark(DEFAULT_VISUAL_PREFERENCES.themeType)
        prefsRef.current = DEFAULT_VISUAL_PREFERENCES
        isDarkRef.current = defaultDark
        syncDocumentVisualState(DEFAULT_VISUAL_PREFERENCES, defaultDark)
        return
      }
      const hydrated: VisualPreferencesSnapshot = {
        themeType:
          saved.themeType === 'light' || saved.themeType === 'dark' || saved.themeType === 'system'
            ? saved.themeType
            : DEFAULT_VISUAL_PREFERENCES.themeType,
        paletteId: typeof saved.paletteId === 'string' ? saved.paletteId : DEFAULT_PALETTE_ID,
        customSeedHex: normalizeHexColor(saved.customSeedHex, DEFAULT_SEED_HEX),
        acrylicEnabled: saved.acrylicEnabled ?? DEFAULT_VISUAL_PREFERENCES.acrylicEnabled,
        coloredDock: saved.coloredDock ?? DEFAULT_VISUAL_PREFERENCES.coloredDock,
        reducedMotion: saved.reducedMotion ?? DEFAULT_VISUAL_PREFERENCES.reducedMotion,
      }
      const nextDark = resolveIsDark(hydrated.themeType)
      prefsRef.current = hydrated
      isDarkRef.current = nextDark
      setVisualPrefs(hydrated)
      setIsDark(nextDark)
      syncDocumentVisualState(hydrated, nextDark)
    })
    return () => {
      cancelled = true
    }
  }, [ports])

  const applyVisualPrefs = useCallback(
    (
      next: VisualPreferencesSnapshot,
      nextDark: boolean,
      options?: { readonly syncReact?: boolean; readonly deferPersist?: boolean },
    ) => {
      hasUserMutatedPrefsRef.current = true
      prefsRef.current = next
      isDarkRef.current = nextDark
      syncDocumentVisualState(next, nextDark)

      const commitState = () => {
        setVisualPrefs(next)
        setIsDark(nextDark)
      }

      if (options?.syncReact && typeof document !== 'undefined') {
        flushSync(commitState)
      } else {
        commitState()
      }

      if (!options?.deferPersist) {
        void ports.storage.setJSON(THEME_PREF_STORAGE_KEY, next)
      }
    },
    [ports],
  )

  const commitPrefs = useCallback(
    (updater: (prev: VisualPreferencesSnapshot) => VisualPreferencesSnapshot, explicitDark?: boolean) => {
      const next = updater(prefsRef.current)
      const nextDark = explicitDark ?? resolveIsDark(next.themeType)
      applyVisualPrefs(next, nextDark)
    },
    [applyVisualPrefs],
  )

  const setThemeType = useCallback(
    async (mode: VisualPreferencesSnapshot['themeType'], origin?: ThemeTransitionOrigin) => {
      const targetDark = resolveIsDark(mode)
      const nextPrefs: VisualPreferencesSnapshot = {
        ...prefsRef.current,
        themeType: mode,
      }
      const needsTransition = targetDark !== isDarkRef.current
      hasUserMutatedPrefsRef.current = true
      prefsRef.current = nextPrefs
      isDarkRef.current = targetDark

      if (needsTransition) {
        await runThemeCircleViewTransition(
          targetDark,
          () => {
            applyVisualPrefs(nextPrefs, targetDark, { syncReact: true, deferPersist: true })
          },
          origin,
        )
        void ports.storage.setJSON(THEME_PREF_STORAGE_KEY, prefsRef.current)
      } else {
        applyVisualPrefs(nextPrefs, targetDark)
      }
    },
    [applyVisualPrefs, ports],
  )

  const toggleDarkMode = useCallback(
    async (origin?: ThemeTransitionOrigin) => {
      const nextDark = !isDarkRef.current
      const nextPrefs: VisualPreferencesSnapshot = {
        ...prefsRef.current,
        themeType: nextDark ? 'dark' : 'light',
      }
      hasUserMutatedPrefsRef.current = true
      prefsRef.current = nextPrefs
      isDarkRef.current = nextDark

      await runThemeCircleViewTransition(
        nextDark,
        () => {
          applyVisualPrefs(nextPrefs, nextDark, { syncReact: true, deferPersist: true })
        },
        origin,
      )
      void ports.storage.setJSON(THEME_PREF_STORAGE_KEY, prefsRef.current)
    },
    [applyVisualPrefs, ports],
  )

  const selectPalette = useCallback(
    (paletteId: string) => {
      commitPrefs(prev => ({ ...prev, paletteId }))
    },
    [commitPrefs],
  )

  const setCustomSeedHex = useCallback(
    (hex: string) => {
      const normalized = normalizeHexColor(hex, DEFAULT_SEED_HEX)
      commitPrefs(prev => ({ ...prev, paletteId: 'custom', customSeedHex: normalized }))
    },
    [commitPrefs],
  )

  const setAcrylicEnabled = useCallback(
    (enabled: boolean) => {
      commitPrefs(prev => ({ ...prev, acrylicEnabled: enabled }))
    },
    [commitPrefs],
  )

  const setColoredDock = useCallback(
    (enabled: boolean) => {
      commitPrefs(prev => ({ ...prev, coloredDock: enabled }))
    },
    [commitPrefs],
  )

  const setReducedMotion = useCallback(
    (enabled: boolean) => {
      commitPrefs(prev => ({ ...prev, reducedMotion: enabled }))
    },
    [commitPrefs],
  )

  const setLocale = useCallback((next: SupportedLocale) => {
    const normalized = normalizeLocale(next)
    setLocaleState(normalized)
    if (typeof document !== 'undefined') {
      document.documentElement.lang = normalized
    }
  }, [])

  const openLoginModal = useCallback(() => {
    setLoginOpen(true)
  }, [])

  const requireAuthThen = useCallback(
    (intentLabel: string, action: () => void | Promise<void>) => {
      if (session.authenticated) {
        void action()
        return
      }
      setPendingIntent({ label: intentLabel, action })
      setLoginOpen(true)
    },
    [session.authenticated],
  )

  const signInWithDisplayName = useCallback(
    async (displayName: string) => {
      const trimmed = displayName.trim() || 'KiraCreator'
      setSession({ authenticated: true, displayName: trimmed })
      setLoginOpen(false)
      pushToast(t('auth.welcomeBack', { name: trimmed }), 'success')
      const queued = pendingIntent
      setPendingIntent(null)
      if (queued) {
        await queued.action()
      }
    },
    [pendingIntent, pushToast, t],
  )

  const signOut = useCallback(() => {
    setSession({ authenticated: false })
    pushToast(t('auth.signedOut'), 'info')
  }, [pushToast, t])

  const effectiveSeedHex = useMemo(() => resolveEffectiveSeedHex(visualPrefs), [visualPrefs])

  const value = useMemo<AppShellContextValue>(
    () => ({
      ports,
      locale,
      setLocale,
      t,
      visualPrefs,
      effectiveSeedHex,
      isDark,
      setThemeType,
      toggleDarkMode,
      selectPalette,
      setCustomSeedHex,
      setAcrylicEnabled,
      setColoredDock,
      setReducedMotion,
      appearanceOpen,
      setAppearanceOpen,
      session,
      openLoginModal,
      signInWithDisplayName,
      signOut,
      requireAuthThen,
      pushToast,
    }),
    [
      ports,
      locale,
      setLocale,
      t,
      visualPrefs,
      effectiveSeedHex,
      isDark,
      setThemeType,
      toggleDarkMode,
      selectPalette,
      setCustomSeedHex,
      setAcrylicEnabled,
      setColoredDock,
      setReducedMotion,
      appearanceOpen,
      session,
      openLoginModal,
      signInWithDisplayName,
      signOut,
      requireAuthThen,
      pushToast,
    ],
  )

  const handleSchemeClick =
    (mode: VisualPreferencesSnapshot['themeType']) => (e: MouseEvent<HTMLButtonElement>) => {
      void setThemeType(mode, resolveTransitionOriginFromEvent(e))
    }

  return (
    <AppShellContext.Provider value={value}>
      <TooltipProvider>
        {children}

        {/* KIRAKIRA-Cerasus-inspired Appearance & Accent Personalization Modal */}
      <Dialog
        open={appearanceOpen}
        onOpenChange={setAppearanceOpen}
        title={t('appearance.title')}
        description={t('appearance.subtitle')}
        closeLabel={t('common.close')}
      >
        <div className="dkf-appearance-body" data-testid="appearance-modal-body">
          <section className="dkf-appearance-section">
            <h3 className="dkf-appearance-heading">
              <Sun size={15} />
              <span>{t('appearance.schemeSection')}</span>
            </h3>
            <div className="dkf-scheme-grid" role="radiogroup" aria-label={t('appearance.schemeSection')}>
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

          <section className="dkf-appearance-section">
            <h3 className="dkf-appearance-heading">
              <Palette size={15} />
              <span>{t('appearance.paletteSection')}</span>
            </h3>
            <div className="dkf-palette-grid" role="radiogroup" aria-label={t('appearance.paletteSection')}>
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
                side="top"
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
                    onValueChange={setCustomSeedHex}
                    hexPlaceholder={t('appearance.hexPlaceholder')}
                  />
                </div>
              </Popover>
            </div>
          </section>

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
        </div>
      </Dialog>

      {/* In-Place Login Continuation Modal */}
      <Dialog
        compact
        open={loginOpen}
        onOpenChange={open => {
          setLoginOpen(open)
          if (!open) setPendingIntent(null)
        }}
        title={t('auth.loginTitle')}
        description={
          pendingIntent
            ? t('auth.continueAfterLogin', { action: pendingIntent.label })
            : undefined
        }
        closeLabel={t('common.close')}
      >
        <form
          data-testid="shell-login-form"
          onSubmit={e => {
            e.preventDefault()
            void signInWithDisplayName(loginHandle)
          }}
          style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}
        >
          <TextField
            value={loginHandle}
            onValueChange={setLoginHandle}
            placeholder={t('auth.nicknamePlaceholder')}
            aria-label={t('auth.nicknamePlaceholder')}
            clearLabel={t('common.clearInput')}
          />
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '10px' }}>
            <Button
              variant="ghost"
              shape="capsule"
              onClick={() => {
                setLoginOpen(false)
                setPendingIntent(null)
              }}
            >
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="filled" shape="capsule" data-testid="shell-login-submit">
              {t('common.confirm')}
            </Button>
          </div>
        </form>
      </Dialog>

      <ToastStack items={toasts} onDismiss={dismissToast} closeLabel={t('common.close')} />
      </TooltipProvider>
    </AppShellContext.Provider>
  )
}

export function useAppShell(): AppShellContextValue {
  const ctx = useContext(AppShellContext)
  if (!ctx) {
    throw new Error('useAppShell must be used inside <AppShellProvider>.')
  }
  return ctx
}

export function useAuthIntent() {
  const { session, requireAuthThen, openLoginModal, signOut } = useAppShell()
  return { session, requireAuthThen, openLoginModal, signOut }
}
