import {
  AlertDialog,
  AlertModal,
  Button,
  DEFAULT_PALETTE_ID,
  DEFAULT_SEED_HEX,
  DEFAULT_VISUAL_PREFERENCES,
  DesignSystemProvider,
  Dialog,
  THEME_PREF_STORAGE_KEY,
  THEME_PREF_WEB_STORAGE_FULL_KEY,
  TextField,
  ToastStack,
  TooltipProvider,
  applyDerivedThemeToElement,
  createLazyPreloadable,
  normalizeHexColor,
  resolveEffectiveSeedHex,
  runThemeCircleViewTransition,
  useAlertQueue,
  useConfirmQueue,
  useToastQueue,
  type DesignSystemLinkRenderer,
  type DesignSystemMessages,
  type DesignSystemRuntimeConfig,
  type ThemeTransitionOrigin,
  type ToastPlacement,
  type VisualPreferencesSnapshot,
  type WallpaperPresetId,
} from '@dokidoki/design-system'
import type { HostPorts } from '@dokidoki/host-ports'
import {
  DEFAULT_LOCALE,
  normalizeLocale,
  resolveTextDirection,
  translate,
  type SupportedLocale,
  type TranslationKey,
  type TranslationParams,
} from '@dokidoki/i18n'
import {
  Suspense,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { flushSync } from 'react-dom'
import { TopRouteProgressBar } from '../chrome/TopRouteProgressBar.tsx'
import type {
  AppShellContextValue,
  AppShellSession,
  BrowsingPreferencesSnapshot,
  BrowsingQualityMode,
  DirectJumpTarget,
  QuickPostIntentPayload,
  SettingsTabId,
  ShellBackgroundTask,
  ShellBackgroundTaskStatus,
  ShellNetworkStatus,
  ShellStageMode,
} from './types.ts'

const useIsomorphicLayoutEffect = typeof window !== 'undefined' ? useLayoutEffect : useEffect

const LazySettingsCenterModal = createLazyPreloadable(
  () => import('../settings/SettingsCenterModal.tsx'),
)

export type {
  AppShellContextValue,
  AppShellSession,
  BrowsingPreferencesSnapshot,
  BrowsingQualityMode,
  DirectJumpTarget,
  QuickPostIntentPayload,
  SettingsTabId,
  ShellBackgroundTask,
  ShellBackgroundTaskStatus,
  ShellNetworkStatus,
  ShellStageMode,
}

export const BROWSING_PREF_STORAGE_KEY = 'prefs:browsing:v1'
export const RECENT_SEARCH_STORAGE_KEY = 'prefs:recent-searches:v1'
export const STAGE_MODE_STORAGE_KEY = 'prefs:stage-mode:v1'
export const STUDIO_UPGRADE_HANDOFF_KEY = 'studio:article:upgrade-handoff:v1'

export function parseDirectJumpToken(rawInput: string): DirectJumpTarget | null {
  const trimmed = rawInput.trim()
  if (!trimmed) return null
  const cvMatch = /^cv(\d+)$/i.exec(trimmed)
  if (cvMatch?.[1]) {
    const num = Number(cvMatch[1])
    if (Number.isSafeInteger(num) && num > 0) {
      const ref = `cv${num}`
      return { kind: 'article', ref, href: `/articles/${encodeURIComponent(ref)}` }
    }
  }
  if (/^DA1[1-9A-HJ-NP-Za-km-z]{9}$/.test(trimmed)) {
    return { kind: 'article', ref: trimmed, href: `/articles/${encodeURIComponent(trimmed)}` }
  }
  const circleMatch = /^(?:c\/|circle:)([a-z0-9][a-z0-9_-]{1,63})$/i.exec(trimmed)
  if (circleMatch?.[1]) {
    const slug = circleMatch[1].toLowerCase()
    return { kind: 'circle', ref: slug, href: `/circles/${encodeURIComponent(slug)}` }
  }
  return null
}

export const DEFAULT_BROWSING_PREFERENCES: BrowsingPreferencesSnapshot = {
  qualityMode: 'standard',
  hideTrending: false,
  hideRecommendations: false,
  relativeDates: true,
  syncUrlSearch: true,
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
  if (prefs.wallpaperId && prefs.wallpaperId !== 'none') {
    root.dataset.wallpaper = prefs.wallpaperId
  } else {
    delete root.dataset.wallpaper
  }
}

function isEditableKeyboardTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (target.isContentEditable) return true
  if (target.getAttribute('role') === 'textbox') return true
  return Boolean(target.closest('[contenteditable="true"], [role="textbox"]'))
}

function hydrateVisualPrefs(saved: Partial<VisualPreferencesSnapshot> | null | undefined): VisualPreferencesSnapshot {
  if (!saved) return DEFAULT_VISUAL_PREFERENCES
  return {
    themeType:
      saved.themeType === 'light' || saved.themeType === 'dark' || saved.themeType === 'system'
        ? saved.themeType
        : DEFAULT_VISUAL_PREFERENCES.themeType,
    paletteId: typeof saved.paletteId === 'string' ? saved.paletteId : DEFAULT_PALETTE_ID,
    customSeedHex: normalizeHexColor(saved.customSeedHex, DEFAULT_SEED_HEX),
    acrylicEnabled: saved.acrylicEnabled ?? DEFAULT_VISUAL_PREFERENCES.acrylicEnabled,
    coloredDock: saved.coloredDock ?? DEFAULT_VISUAL_PREFERENCES.coloredDock,
    reducedMotion: saved.reducedMotion ?? DEFAULT_VISUAL_PREFERENCES.reducedMotion,
    wallpaperId:
      saved.wallpaperId === 'sakura-breeze' ||
      saved.wallpaperId === 'starlight-harbor' ||
      saved.wallpaperId === 'atelier-sky'
        ? saved.wallpaperId
        : 'none',
  }
}

function hydrateBrowsingPrefs(
  saved: Partial<BrowsingPreferencesSnapshot> | null | undefined,
): BrowsingPreferencesSnapshot {
  if (!saved) return DEFAULT_BROWSING_PREFERENCES
  return {
    qualityMode:
      saved.qualityMode === 'saver' ||
      saved.qualityMode === 'standard' ||
      saved.qualityMode === 'original'
        ? saved.qualityMode
        : DEFAULT_BROWSING_PREFERENCES.qualityMode,
    hideTrending: saved.hideTrending ?? DEFAULT_BROWSING_PREFERENCES.hideTrending,
    hideRecommendations:
      saved.hideRecommendations ?? DEFAULT_BROWSING_PREFERENCES.hideRecommendations,
    relativeDates: saved.relativeDates ?? DEFAULT_BROWSING_PREFERENCES.relativeDates,
    syncUrlSearch: saved.syncUrlSearch ?? DEFAULT_BROWSING_PREFERENCES.syncUrlSearch,
  }
}

export interface AppShellProviderProps {
  readonly ports: HostPorts
  readonly initialLocale?: SupportedLocale
  readonly initialSession?: AppShellSession
  readonly renderLink?: DesignSystemLinkRenderer | null
  /** Live router pending / loading signal bridging TanStack Router directly into persistent TopRouteProgressBar. */
  readonly routeLoading?: boolean
  readonly children: ReactNode
}

export function AppShellProvider({
  ports,
  initialLocale = DEFAULT_LOCALE,
  initialSession = { authenticated: false },
  renderLink = null,
  routeLoading: externalRouteLoading = false,
  children,
}: AppShellProviderProps) {
  const [locale, setLocaleState] = useState<SupportedLocale>(() => normalizeLocale(initialLocale))
  const [visualPrefs, setVisualPrefs] = useState<VisualPreferencesSnapshot>(
    DEFAULT_VISUAL_PREFERENCES,
  )
  // Keep SSR & first hydration commit deterministic (`false`) to prevent OS-dark aria-label mismatch;
  // useIsomorphicLayoutEffect converges synchronously before first paint while boot-script locks frame-0 CSS.
  const [isDark, setIsDark] = useState<boolean>(false)
  const [browsingPrefs, setBrowsingPrefs] = useState<BrowsingPreferencesSnapshot>(
    DEFAULT_BROWSING_PREFERENCES,
  )
  const [stageMode, setStageModeState] = useState<ShellStageMode>('media')
  const [quickPostIntent, setQuickPostIntent] = useState<QuickPostIntentPayload | null>(null)
  const prefsRef = useRef<VisualPreferencesSnapshot>(DEFAULT_VISUAL_PREFERENCES)
  const isDarkRef = useRef<boolean>(false)
  const hasUserMutatedPrefsRef = useRef(false)
  const searchInputRef = useRef<HTMLInputElement | null>(null)

  const [appearanceOpen, setAppearanceOpenState] = useState(false)
  const [settingsMounted, setSettingsMounted] = useState(false)
  const [settingsTab, setSettingsTab] = useState<SettingsTabId>('appearance')
  const [session, setSession] = useState<AppShellSession>(initialSession)
  const [loginOpen, setLoginOpen] = useState(false)
  const [loginHandle, setLoginHandle] = useState('KiraCreator')
  const [pendingIntentLabel, setPendingIntentLabel] = useState<string | null>(null)
  const pendingActionRef = useRef<(() => void | Promise<void>) | null>(null)
  const [searchShortcutPulse, setSearchShortcutPulse] = useState(0)

  const [localRouteLoaders, setLocalRouteLoaders] = useState<ReadonlySet<string>>(() => new Set())
  const [hostOnline, setHostOnline] = useState<boolean>(true)
  const [simulatedOffline, setSimulatedOffline] = useState<boolean | null>(null)
  const [reconnectedFlash, setReconnectedFlash] = useState<boolean>(false)
  const prevEffectiveOnlineRef = useRef<boolean>(true)
  const reconnectedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [versionSkewExhausted, setVersionSkewExhausted] = useState<boolean>(false)
  const [backgroundTasks, setBackgroundTasks] = useState<readonly ShellBackgroundTask[]>([])

  const { manager, items: toasts, pushToast, dismissToast, updateToast, promiseToast } =
    useToastQueue()
  const [toastPlacement, setToastPlacement] = useState<ToastPlacement>('bottom-right')
  const {
    isOpen: alertOpen,
    currentAlert,
    showAlert,
    acknowledgeCurrent,
    onExitComplete: onAlertExitComplete,
  } = useAlertQueue()
  const {
    isOpen: confirmOpen,
    currentConfirm,
    confirm,
    settleCurrent,
    onExitComplete: onConfirmExitComplete,
  } = useConfirmQueue()

  const t = useCallback(
    (key: TranslationKey, params?: TranslationParams) => translate(locale, key, params),
    [locale],
  )

  const setAppearanceOpen = useCallback((open: boolean) => {
    if (open) {
      setSettingsMounted(true)
      setSettingsTab('appearance')
    }
    setAppearanceOpenState(open)
  }, [])

  const openSettingsCenter = useCallback((tab: SettingsTabId = 'appearance') => {
    setSettingsMounted(true)
    setSettingsTab(tab)
    setAppearanceOpenState(true)
  }, [])

  const preloadSettingsCenter = useCallback(() => LazySettingsCenterModal.preload(), [])

  const setLocalRouteLoading = useCallback((sourceId: string, loading: boolean) => {
    setLocalRouteLoaders(prev => {
      const has = prev.has(sourceId)
      if (loading === has) return prev
      const next = new Set(prev)
      if (loading) next.add(sourceId)
      else next.delete(sourceId)
      return next
    })
  }, [])

  const clearVersionSkewNotice = useCallback(() => {
    setVersionSkewExhausted(false)
  }, [])

  const upsertBackgroundTask = useCallback((task: ShellBackgroundTask) => {
    setBackgroundTasks(prev => {
      const idx = prev.findIndex(item => item.id === task.id)
      if (idx === -1) return [task, ...prev]
      const next = [...prev]
      next[idx] = task
      return next
    })
  }, [])

  const removeBackgroundTask = useCallback((id: string) => {
    setBackgroundTasks(prev => prev.filter(item => item.id !== id))
  }, [])

  const clearCompletedBackgroundTasks = useCallback(() => {
    setBackgroundTasks(prev => prev.filter(item => item.status !== 'completed'))
  }, [])

  const effectiveOnline = simulatedOffline !== null ? !simulatedOffline : hostOnline
  const networkStatus: ShellNetworkStatus = !effectiveOnline
    ? 'offline'
    : reconnectedFlash
      ? 'reconnected'
      : 'online'
  const routeLoading = externalRouteLoading || localRouteLoaders.size > 0

  const registerSearchInput = useCallback((el: HTMLInputElement | null) => {
    searchInputRef.current = el
  }, [])

  const focusGlobalSearch = useCallback(() => {
    searchInputRef.current?.focus()
    searchInputRef.current?.select?.()
    setSearchShortcutPulse(c => c + 1)
  }, [])

  useEffect(() => {
    const stopPop = ports.navigation.installHistoryPopObserver()
    const stopPreload = ports.navigation.installPreloadErrorObserver(() => {
      setVersionSkewExhausted(true)
    })
    setHostOnline(ports.navigation.isOnline())
    const stopNet = ports.navigation.subscribeConnectivity(online => {
      setHostOnline(online)
    })
    return () => {
      stopPop()
      stopPreload()
      stopNet()
    }
  }, [ports])

  useEffect(() => {
    const wasOnline = prevEffectiveOnlineRef.current
    prevEffectiveOnlineRef.current = effectiveOnline

    if (reconnectedTimerRef.current !== null) {
      clearTimeout(reconnectedTimerRef.current)
      reconnectedTimerRef.current = null
    }

    if (!effectiveOnline) {
      setReconnectedFlash(false)
      return undefined
    }

    if (!wasOnline && effectiveOnline) {
      setReconnectedFlash(true)
      reconnectedTimerRef.current = setTimeout(() => {
        reconnectedTimerRef.current = null
        setReconnectedFlash(false)
      }, 3200)
    }

    return () => {
      if (reconnectedTimerRef.current !== null) {
        clearTimeout(reconnectedTimerRef.current)
        reconnectedTimerRef.current = null
      }
    }
  }, [effectiveOnline])

  // Synchronous post-hydration layout convergence via peekJSON (zero async microtask color jump)
  useIsomorphicLayoutEffect(() => {
    if (hasUserMutatedPrefsRef.current) return
    const peekedVisual = ports.storage.peekJSON?.<Partial<VisualPreferencesSnapshot>>(
      THEME_PREF_STORAGE_KEY,
    )
    const hydrated = hydrateVisualPrefs(peekedVisual)
    const nextDark = resolveIsDark(hydrated.themeType)
    prefsRef.current = hydrated
    isDarkRef.current = nextDark
    setVisualPrefs(hydrated)
    setIsDark(nextDark)
    syncDocumentVisualState(hydrated, nextDark)

    const peekedBrowsing = ports.storage.peekJSON?.<Partial<BrowsingPreferencesSnapshot>>(
      BROWSING_PREF_STORAGE_KEY,
    )
    if (peekedBrowsing) {
      setBrowsingPrefs(hydrateBrowsingPrefs(peekedBrowsing))
    }
  }, [ports])

  // Keep OS color-scheme listener synchronized when themeType === 'system'
  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onSchemeChange = () => {
      if (prefsRef.current.themeType !== 'system') return
      const nextDark = mq.matches
      isDarkRef.current = nextDark
      setIsDark(nextDark)
      syncDocumentVisualState(prefsRef.current, nextDark)
    }
    mq.addEventListener?.('change', onSchemeChange)
    return () => mq.removeEventListener?.('change', onSchemeChange)
  }, [])

  // Hydrate visual & browsing preferences via HostPorts storage
  useEffect(() => {
    let cancelled = false
    void ports.storage
      .getJSON<Partial<VisualPreferencesSnapshot>>(THEME_PREF_STORAGE_KEY)
      .then(saved => {
        if (cancelled || hasUserMutatedPrefsRef.current) return
        if (!saved) {
          const defaultDark = resolveIsDark(DEFAULT_VISUAL_PREFERENCES.themeType)
          prefsRef.current = DEFAULT_VISUAL_PREFERENCES
          isDarkRef.current = defaultDark
          syncDocumentVisualState(DEFAULT_VISUAL_PREFERENCES, defaultDark)
          return
        }
        const hydrated = hydrateVisualPrefs(saved)
        const nextDark = resolveIsDark(hydrated.themeType)
        prefsRef.current = hydrated
        isDarkRef.current = nextDark
        setVisualPrefs(hydrated)
        setIsDark(nextDark)
        syncDocumentVisualState(hydrated, nextDark)
      })

    void ports.storage
      .getJSON<Partial<BrowsingPreferencesSnapshot>>(BROWSING_PREF_STORAGE_KEY)
      .then(saved => {
        if (cancelled || !saved) return
        setBrowsingPrefs(hydrateBrowsingPrefs(saved))
      })

    void ports.storage
      .getJSON<ShellStageMode>(STAGE_MODE_STORAGE_KEY)
      .then(saved => {
        if (cancelled) return
        if (saved === 'media' || saved === 'community') {
          setStageModeState(saved)
        }
      })

    const onStorageSync = (event: StorageEvent) => {
      if (!event.key || !event.newValue) return
      try {
        if (event.key === THEME_PREF_WEB_STORAGE_FULL_KEY || event.key.endsWith(THEME_PREF_STORAGE_KEY)) {
          const parsed = JSON.parse(event.newValue) as Partial<VisualPreferencesSnapshot>
          const hydrated = hydrateVisualPrefs(parsed)
          const nextDark = resolveIsDark(hydrated.themeType)
          prefsRef.current = hydrated
          isDarkRef.current = nextDark
          setVisualPrefs(hydrated)
          setIsDark(nextDark)
          syncDocumentVisualState(hydrated, nextDark)
        } else if (event.key.endsWith(BROWSING_PREF_STORAGE_KEY)) {
          const parsed = JSON.parse(event.newValue) as Partial<BrowsingPreferencesSnapshot>
          setBrowsingPrefs(hydrateBrowsingPrefs(parsed))
        }
      } catch {
        // Ignore malformed cross-tab payloads
      }
    }

    if (typeof window !== 'undefined') {
      window.addEventListener('storage', onStorageSync)
    }

    return () => {
      cancelled = true
      if (typeof window !== 'undefined') {
        window.removeEventListener('storage', onStorageSync)
      }
    }
  }, [ports])

  // Global community keyboard shortcuts (`/` or `⌘K/Ctrl+K` focuses search, `?` opens shortcut cheatsheet)
  useEffect(() => {
    if (typeof window === 'undefined') return
    const onKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return

      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        if (searchInputRef.current) {
          event.preventDefault()
          focusGlobalSearch()
        }
        return
      }

      if (event.metaKey || event.ctrlKey || event.altKey) return
      if (isEditableKeyboardTarget(event.target)) return

      if (event.key === '/') {
        if (searchInputRef.current) {
          event.preventDefault()
          focusGlobalSearch()
        }
      } else if (event.key === '?') {
        event.preventDefault()
        openSettingsCenter('shortcuts')
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [focusGlobalSearch, openSettingsCenter])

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
    (
      updater: (prev: VisualPreferencesSnapshot) => VisualPreferencesSnapshot,
      options?: { readonly explicitDark?: boolean; readonly deferPersist?: boolean },
    ) => {
      const next = updater(prefsRef.current)
      const nextDark = options?.explicitDark ?? resolveIsDark(next.themeType)
      applyVisualPrefs(next, nextDark, { deferPersist: options?.deferPersist })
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
    (hex: string, options?: { readonly persist?: boolean }) => {
      const normalized = normalizeHexColor(hex, DEFAULT_SEED_HEX)
      commitPrefs(
        prev => ({ ...prev, paletteId: 'custom', customSeedHex: normalized }),
        { deferPersist: options?.persist === false },
      )
    },
    [commitPrefs],
  )

  const setWallpaperId = useCallback(
    (wallpaperId: WallpaperPresetId) => {
      commitPrefs(prev => ({ ...prev, wallpaperId }))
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

  const updateBrowsingPrefs = useCallback(
    (patch: Partial<BrowsingPreferencesSnapshot>) => {
      setBrowsingPrefs(prev => {
        const next = { ...prev, ...patch }
        void ports.storage.setJSON(BROWSING_PREF_STORAGE_KEY, next)
        return next
      })
    },
    [ports],
  )

  const setStageMode = useCallback(
    (next: ShellStageMode) => {
      setStageModeState(next)
      void ports.storage.setJSON(STAGE_MODE_STORAGE_KEY, next)
    },
    [ports],
  )

  const openQuickPostIntent = useCallback((payload: QuickPostIntentPayload = {}) => {
    setQuickPostIntent(payload)
  }, [])

  const clearQuickPostIntent = useCallback(() => {
    setQuickPostIntent(null)
  }, [])

  const setLocale = useCallback((next: SupportedLocale) => {
    const normalized = normalizeLocale(next)
    setLocaleState(normalized)
    if (typeof document !== 'undefined') {
      document.documentElement.lang = normalized
    }
  }, [])

  const openLoginModal = useCallback(() => {
    pendingActionRef.current = null
    setPendingIntentLabel(null)
    setLoginOpen(true)
  }, [])

  const requireAuthThen = useCallback(
    (intentLabel: string, action: () => void | Promise<void>) => {
      if (session.authenticated) {
        void action()
        return
      }
      pendingActionRef.current = action
      setPendingIntentLabel(intentLabel)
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
      const queuedAction = pendingActionRef.current
      pendingActionRef.current = null
      if (queuedAction) {
        await queuedAction()
      }
    },
    [pushToast, t],
  )

  const signOut = useCallback(() => {
    setSession({ authenticated: false })
    pushToast(t('auth.signedOut'), 'info')
  }, [pushToast, t])

  const effectiveSeedHex = useMemo(() => resolveEffectiveSeedHex(visualPrefs), [visualPrefs])
  const textDir = useMemo(() => resolveTextDirection(locale), [locale])

  const dsMessages = useMemo<Partial<DesignSystemMessages>>(
    () => ({
      close: t('common.close'),
      cancel: t('common.cancel'),
      confirm: t('common.confirm'),
      retry: t('common.retry'),
      clear: t('common.clearInput'),
      copy: t('common.copy'),
      copied: t('common.copied'),
      loading: t('common.loading'),
      showPassword: t('common.showPassword'),
      hidePassword: t('common.hidePassword'),
      sendCode: t('common.sendCode'),
      resendCode: t('common.resendCode'),
      noMatches: t('common.noMatches'),
      searchPlaceholder: t('common.searchPlaceholder'),
      prevPage: t('common.prevPage'),
      nextPage: t('common.nextPage'),
      jumpToPage: t('common.jumpToPage'),
      fastPrevPages: t('common.fastPrevPages'),
      fastNextPages: t('common.fastNextPages'),
      paginationLabel: t('common.paginationLabel'),
      spoilerHint: t('common.spoilerHint'),
      tagPlaceholder: t('common.tagPlaceholder'),
      addTag: t('common.addTag'),
      removeTag: t('common.removeTag'),
      duplicateTagHint: t('common.duplicateTagHint'),
      maxTagsHint: t('common.maxTagsHint'),
      dropFileHint: t('common.dropFileHint'),
      rechooseFile: t('common.rechooseFile'),
      removeFile: t('common.removeFile'),
      fileTooLarge: t('common.fileTooLarge'),
      decrease: t('common.decrease'),
      increase: t('common.increase'),
      kaomojiTab: t('common.kaomojiTab'),
      sparkleTab: t('common.sparkleTab'),
      emojiTab: t('common.emojiTab'),
      recentTab: t('common.recentTab'),
      zoomIn: t('common.zoomIn'),
      zoomOut: t('common.zoomOut'),
      resetZoom: t('common.resetZoom'),
      lightboxHint: t('common.lightboxHint'),
      today: t('common.today'),
      now: t('common.now'),
      hours: t('common.hours'),
      minutes: t('common.minutes'),
      seconds: t('common.seconds'),
      cropRotate: t('common.cropRotate'),
      cropReset: t('common.cropReset'),
      cropConfirm: t('common.cropConfirm'),
      writeTab: t('common.writeTab'),
      previewTab: t('common.previewTab'),
      bold: t('common.bold'),
      italic: t('common.italic'),
      strikethrough: t('common.strikethrough'),
      spoiler: t('common.spoiler'),
      mention: t('common.mention'),
      timecode: t('common.timecode'),
      discardChangesTitle: t('common.discardChangesTitle'),
      discardChangesDesc: t('common.discardChangesDesc'),
      discardChangesConfirm: t('common.discardChangesConfirm'),
      keepEditing: t('common.keepEditing'),
      holdToConfirmHint: t('common.holdToConfirmHint'),
      stageBooting: t('stage.booting'),
      stageRefreshing: t('stage.refreshing'),
      feedLoadMore: t('feed.loadMore'),
      feedLoadingMore: t('feed.loadingMore'),
      feedLoadMoreError: t('feed.loadMoreError'),
      feedReachedEnd: t('feed.reachedEnd'),
      emptyClearFilters: t('empty.clearFilters'),
      errorSectionTitle: t('error.sectionTitle'),
      errorSectionDesc: t('error.sectionDesc'),
      errorVersionSkewTitle: t('error.versionSkewTitle'),
      errorVersionSkewDesc: t('error.versionSkewDesc'),
      errorReloadApp: t('error.reloadApp'),
      alertTitle: t('common.alertTitle'),
      calendarView: t('common.calendarView'),
      wheelView: t('common.wheelView'),
      datePickerLabel: t('common.datePickerLabel'),
      datePickerModeLabel: t('common.datePickerModeLabel'),
      clockTimeLabel: t('common.clockTimeLabel'),
      mediaTimecodeLabel: t('common.mediaTimecodeLabel'),
      commentPlaceholder: t('common.commentPlaceholder'),
      commentModeLabel: t('common.commentModeLabel'),
      commentDefaultText: t('common.commentDefaultText'),
      commentBoldText: t('common.commentBoldText'),
      commentItalicText: t('common.commentItalicText'),
      commentStrikeText: t('common.commentStrikeText'),
      commentSpoilerText: t('common.commentSpoilerText'),
      selectPlaceholder: t('common.selectPlaceholder'),
      comboboxLabel: t('common.comboboxLabel'),
      checkboxLabel: t('common.checkboxLabel'),
      selectableCardLabel: t('common.selectableCardLabel'),
      toggleSwitchLabel: t('common.toggleSwitchLabel'),
      sliderLabel: t('common.sliderLabel'),
      sliderRangeStart: t('common.sliderRangeStart'),
      sliderRangeEnd: t('common.sliderRangeEnd'),
      verificationCodeLabel: t('common.verificationCodeLabel'),
      tagInputLabel: t('common.tagInputLabel'),
      numberInputLabel: t('common.numberInputLabel'),
      selectedFileLabel: t('common.selectedFileLabel'),
      breadcrumbLabel: t('common.breadcrumbLabel'),
      sortOrderLabel: t('common.sortOrderLabel'),
      kaomojiCategoriesLabel: t('common.kaomojiCategoriesLabel'),
      progressLabel: t('common.progressLabel'),
      tagDefaultPlaceholder: t('common.tagDefaultPlaceholder'),
      editTagLabel: t('common.editTagLabel'),
      colorPlaneLabel: t('common.colorPlaneLabel'),
      colorHueLabel: t('common.colorHueLabel'),
      colorOpacityLabel: t('common.colorOpacityLabel'),
      colorModelLabel: t('common.colorModelLabel'),
      colorRedLabel: t('common.colorRedLabel'),
      colorGreenLabel: t('common.colorGreenLabel'),
      colorBlueLabel: t('common.colorBlueLabel'),
      colorHueDegLabel: t('common.colorHueDegLabel'),
      colorSaturationLabel: t('common.colorSaturationLabel'),
      colorLightnessLabel: t('common.colorLightnessLabel'),
      colorBrightnessLabel: t('common.colorBrightnessLabel'),
      colorHexLabel: t('common.colorHexLabel'),
      cropSourceAlt: t('common.cropSourceAlt'),
      cropBoxLabel: t('common.cropBoxLabel'),
      cropAspectLabel: t('common.cropAspectLabel'),
      cropZoomLabel: t('common.cropZoomLabel'),
      cropAspectAvatar: t('common.cropAspectAvatar'),
      cropAspectCover: t('common.cropAspectCover'),
      cropAspectBanner: t('common.cropAspectBanner'),
      cropAspectFree: t('common.cropAspectFree'),
    }),
    [t],
  )

  const dsRuntime = useMemo<DesignSystemRuntimeConfig>(
    () => ({
      shouldBypassViewTransition: () => ports.navigation.shouldBypassViewTransition(),
      confirmDiscardChanges: opts =>
        confirm({
          severity: 'warning',
          title: opts.title,
          description: opts.description,
          confirmLabel: opts.confirmLabel,
          cancelLabel: opts.cancelLabel,
        }),
    }),
    [confirm, ports.navigation],
  )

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
      setWallpaperId,
      setAcrylicEnabled,
      setColoredDock,
      setReducedMotion,
      browsingPrefs,
      updateBrowsingPrefs,
      stageMode,
      setStageMode,
      quickPostIntent,
      openQuickPostIntent,
      clearQuickPostIntent,
      appearanceOpen,
      setAppearanceOpen,
      settingsTab,
      setSettingsTab,
      openSettingsCenter,
      preloadSettingsCenter,
      routeLoading,
      setLocalRouteLoading,
      networkStatus,
      simulatedOffline,
      setSimulatedOffline,
      versionSkewExhausted,
      clearVersionSkewNotice,
      backgroundTasks,
      upsertBackgroundTask,
      removeBackgroundTask,
      clearCompletedBackgroundTasks,
      registerSearchInput,
      focusGlobalSearch,
      searchShortcutPulse,
      session,
      openLoginModal,
      signInWithDisplayName,
      signOut,
      requireAuthThen,
      pushToast,
      updateToast,
      promiseToast,
      toastPlacement,
      setToastPlacement,
      showAlert,
      confirm,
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
      setWallpaperId,
      setAcrylicEnabled,
      setColoredDock,
      setReducedMotion,
      browsingPrefs,
      updateBrowsingPrefs,
      stageMode,
      setStageMode,
      quickPostIntent,
      openQuickPostIntent,
      clearQuickPostIntent,
      appearanceOpen,
      setAppearanceOpen,
      settingsTab,
      openSettingsCenter,
      preloadSettingsCenter,
      routeLoading,
      setLocalRouteLoading,
      networkStatus,
      simulatedOffline,
      setSimulatedOffline,
      versionSkewExhausted,
      clearVersionSkewNotice,
      backgroundTasks,
      upsertBackgroundTask,
      removeBackgroundTask,
      clearCompletedBackgroundTasks,
      registerSearchInput,
      focusGlobalSearch,
      searchShortcutPulse,
      session,
      openLoginModal,
      signInWithDisplayName,
      signOut,
      requireAuthThen,
      pushToast,
      updateToast,
      promiseToast,
      toastPlacement,
      showAlert,
      confirm,
    ],
  )

  return (
    <AppShellContext.Provider value={value}>
      <DesignSystemProvider
        direction={textDir}
        messages={dsMessages}
        renderLink={renderLink}
        runtime={dsRuntime}
      >
        <TooltipProvider>
          <TopRouteProgressBar active={routeLoading} testId="shell-route-progress" />
          {children}

          {settingsMounted ? (
            <Suspense fallback={null}>
              <LazySettingsCenterModal shell={value} />
            </Suspense>
          ) : null}

            {/* In-Place Login Continuation Modal */}
            <Dialog
              compact
              open={loginOpen}
              onOpenChange={open => {
                setLoginOpen(open)
                if (!open) pendingActionRef.current = null
              }}
              onOpenChangeComplete={open => {
                if (!open) setPendingIntentLabel(null)
              }}
              title={t('auth.loginTitle')}
              description={
                pendingIntentLabel
                  ? t('auth.continueAfterLogin', { action: pendingIntentLabel })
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
                    variant="tertiary"
                    shape="capsule"
                    onClick={() => {
                      pendingActionRef.current = null
                      setLoginOpen(false)
                    }}
                  >
                    {t('common.cancel')}
                  </Button>
                  <Button
                    type="submit"
                    variant="primary"
                    shape="capsule"
                    data-testid="shell-login-submit"
                  >
                    {t('common.confirm')}
                  </Button>
                </div>
              </form>
            </Dialog>

            <AlertModal
              open={alertOpen}
              onAcknowledge={acknowledgeCurrent}
              onOpenChangeComplete={open => {
                if (!open) onAlertExitComplete()
              }}
              severity={currentAlert?.severity ?? 'info'}
              dismissible={currentAlert?.dismissible}
              title={currentAlert?.title ?? t('alert.defaultTitle')}
              description={currentAlert?.description ?? ''}
              acknowledgeLabel={currentAlert?.acknowledgeLabel ?? t('alert.acknowledge')}
              footerStart={currentAlert?.footerStart}
              testId="shell-alert-modal"
            />

            <AlertDialog
              open={confirmOpen}
              onOpenChange={open => {
                if (!open && currentConfirm) settleCurrent(false, currentConfirm.id)
              }}
              onOpenChangeComplete={open => {
                if (!open) onConfirmExitComplete()
              }}
              severity={currentConfirm?.severity ?? 'warning'}
              title={currentConfirm?.title ?? t('alert.defaultTitle')}
              description={currentConfirm?.description ?? ''}
              cancelLabel={currentConfirm?.cancelLabel ?? t('common.cancel')}
              confirmLabel={currentConfirm?.confirmLabel ?? t('common.confirm')}
              onConfirm={() => {
                if (currentConfirm) settleCurrent(true, currentConfirm.id)
              }}
              testId="shell-confirm-dialog"
            />

          <ToastStack
            manager={manager}
            items={toasts}
            onDismiss={dismissToast}
            closeLabel={t('common.close')}
            placement={toastPlacement}
          />
        </TooltipProvider>
      </DesignSystemProvider>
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
