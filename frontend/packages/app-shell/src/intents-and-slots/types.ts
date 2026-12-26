import type {
  AlertModalOptions,
  ConfirmDialogOptions,
  ThemeTransitionOrigin,
  ToastPlacement,
  ToastPushOptions,
  ToastTone,
  VisualPreferencesSnapshot,
  WallpaperPresetId,
} from '@dokidoki/design-system'
import type { HostPorts } from '@dokidoki/host-ports'
import type { SupportedLocale, TranslationKey, TranslationParams } from '@dokidoki/i18n'

export type SettingsTabId = 'appearance' | 'preferences' | 'language' | 'shortcuts'
export type BrowsingQualityMode = 'saver' | 'standard' | 'original'
export type ShellStageMode = 'media' | 'community'

export type DirectJumpTarget =
  | { readonly kind: 'article'; readonly ref: string; readonly href: string }
  | { readonly kind: 'circle'; readonly ref: string; readonly href: string }

export interface QuickPostIntentPayload {
  readonly circleId?: string
  readonly circleSlug?: string
  readonly circleName?: string
  readonly flairId?: string
}

export interface BrowsingPreferencesSnapshot {
  readonly qualityMode: BrowsingQualityMode
  readonly hideTrending: boolean
  readonly hideRecommendations: boolean
  readonly relativeDates: boolean
  readonly syncUrlSearch: boolean
}

export interface AppShellSession {
  readonly authenticated: boolean
  readonly displayName?: string
}

export type ShellNetworkStatus = 'online' | 'offline' | 'reconnected'
export type ShellBackgroundTaskStatus = 'running' | 'paused' | 'completed' | 'error'

export interface ShellBackgroundTask {
  readonly id: string
  readonly title: string
  readonly detail?: string
  /** Progress `[0..100]`, or `null` for calm indeterminate wave. */
  readonly progress: number | null
  readonly status: ShellBackgroundTaskStatus
  readonly onRetry?: () => void
  readonly onCancel?: () => void
}

export interface AppShellContextValue {
  readonly ports: HostPorts
  readonly locale: SupportedLocale
  readonly setLocale: (next: SupportedLocale) => void
  readonly t: (key: TranslationKey, params?: TranslationParams) => string
  readonly visualPrefs: VisualPreferencesSnapshot
  readonly effectiveSeedHex: string
  readonly isDark: boolean
  readonly setThemeType: (
    mode: VisualPreferencesSnapshot['themeType'],
    origin?: ThemeTransitionOrigin,
  ) => Promise<void>
  readonly toggleDarkMode: (origin?: ThemeTransitionOrigin) => Promise<void>
  readonly selectPalette: (paletteId: string) => void
  readonly setCustomSeedHex: (hex: string, options?: { readonly persist?: boolean }) => void
  readonly setWallpaperId: (wallpaperId: WallpaperPresetId) => void
  readonly setAcrylicEnabled: (enabled: boolean) => void
  readonly setColoredDock: (enabled: boolean) => void
  readonly setReducedMotion: (enabled: boolean) => void
  readonly browsingPrefs: BrowsingPreferencesSnapshot
  readonly updateBrowsingPrefs: (patch: Partial<BrowsingPreferencesSnapshot>) => void
  readonly stageMode: ShellStageMode
  readonly setStageMode: (next: ShellStageMode) => void
  readonly quickPostIntent: QuickPostIntentPayload | null
  readonly openQuickPostIntent: (payload?: QuickPostIntentPayload) => void
  readonly clearQuickPostIntent: () => void
  readonly appearanceOpen: boolean
  readonly setAppearanceOpen: (open: boolean) => void
  readonly settingsTab: SettingsTabId
  readonly setSettingsTab: (tab: SettingsTabId) => void
  readonly openSettingsCenter: (tab?: SettingsTabId) => void
  readonly preloadSettingsCenter: () => Promise<void>
  readonly routeLoading: boolean
  readonly setLocalRouteLoading: (sourceId: string, loading: boolean) => void
  readonly networkStatus: ShellNetworkStatus
  readonly simulatedOffline: boolean | null
  readonly setSimulatedOffline: (offline: boolean | null) => void
  readonly versionSkewExhausted: boolean
  readonly clearVersionSkewNotice: () => void
  readonly backgroundTasks: readonly ShellBackgroundTask[]
  readonly upsertBackgroundTask: (task: ShellBackgroundTask) => void
  readonly removeBackgroundTask: (id: string) => void
  readonly clearCompletedBackgroundTasks: () => void
  readonly registerSearchInput: (el: HTMLInputElement | null) => void
  readonly focusGlobalSearch: () => void
  readonly searchShortcutPulse: number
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
  readonly updateToast: (
    id: string,
    message: string,
    tone?: ToastTone,
    options?: Omit<ToastPushOptions, 'id'>,
  ) => void
  readonly promiseToast: <V>(
    promise: Promise<V>,
    messages: {
      readonly loading: string
      readonly success: string | ((val: V) => string)
      readonly error: string | ((err: unknown) => string)
    },
  ) => Promise<V>
  readonly toastPlacement: ToastPlacement
  readonly setToastPlacement: (placement: ToastPlacement) => void
  readonly showAlert: (input: string | AlertModalOptions) => Promise<void>
  readonly confirm: (options: ConfirmDialogOptions) => Promise<boolean>
}
