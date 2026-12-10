import type { UserVisualSettings } from '@dokidoki/contracts'
import { argbFromHex, hexFromArgb, themeFromSourceColor } from '@material/material-color-utilities'

export const THEME_STORAGE_KEY = 'dokidoki:console:theme'
const GUEST_THEME_STORAGE_KEY = THEME_STORAGE_KEY + ':guest'

export const PRESET_THEME_SEEDS = [
  { id: 'sakura', label: 'Sakura Pink', hex: '#f06e8e' },
  { id: 'sky', label: 'Sky Blue', hex: '#3b82f6' },
  { id: 'mint', label: 'Mint Teal', hex: '#14b8a6' },
  { id: 'iris', label: 'Iris Violet', hex: '#6366f1' },
  { id: 'amber', label: 'Warm Amber', hex: '#d97706' },
] as const

export function normalizeHexColor(raw?: string | null, fallback = '#f06e8e'): string {
  if (!raw) return fallback
  const trimmed = raw.trim()
  if (/^#[0-9a-f]{6}$/i.test(trimmed)) return trimmed
  const preset = PRESET_THEME_SEEDS.find(p => p.id === trimmed.toLowerCase())
  return preset ? preset.hex : fallback
}

export function generateMd3Tokens(seedHex: string, isDark: boolean): Record<string, string> {
  return schemeTokens(themeFromSourceColor(argbFromHex(normalizeHexColor(seedHex))), isDark)
}

function schemeTokens(theme: ReturnType<typeof themeFromSourceColor>, isDark: boolean): Record<string, string> {
  const scheme = isDark ? theme.schemes.dark : theme.schemes.light
  const neutral = theme.palettes.neutral

  const tokens: Record<string, string> = {}
  for (const [key, argb] of Object.entries(scheme.toJSON())) {
    const kebab = key.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
    tokens[`--md-sys-color-${kebab}`] = hexFromArgb(argb as number)
  }

  // MD3 2024+ surface container tonal ladder (critical for borderless elevated hierarchy)
  if (isDark) {
    tokens['--md-sys-color-surface-container-lowest'] = hexFromArgb(neutral.tone(8))
    tokens['--md-sys-color-surface-container-low'] = hexFromArgb(neutral.tone(12))
    tokens['--md-sys-color-surface-container'] = hexFromArgb(neutral.tone(15))
    tokens['--md-sys-color-surface-container-high'] = hexFromArgb(neutral.tone(20))
    tokens['--md-sys-color-surface-container-highest'] = hexFromArgb(neutral.tone(24))
  } else {
    tokens['--md-sys-color-surface-container-lowest'] = '#ffffff'
    tokens['--md-sys-color-surface-container-low'] = hexFromArgb(neutral.tone(97))
    tokens['--md-sys-color-surface-container'] = hexFromArgb(neutral.tone(95))
    tokens['--md-sys-color-surface-container-high'] = hexFromArgb(neutral.tone(92))
    tokens['--md-sys-color-surface-container-highest'] = hexFromArgb(neutral.tone(89))
  }

  return tokens
}

export function resolveEffectiveDarkMode(themeType: 'system' | 'light' | 'dark'): boolean {
  if (themeType === 'dark') return true
  if (themeType === 'light') return false
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  return false
}

function readMirror(key: string): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(key) ?? '{}')
    if (value && typeof value === 'object' && !Array.isArray(value)) return value as Record<string, unknown>
  } catch { /* Storage can be unavailable before startup. */ }
  return {}
}

export function readVisualSettingsMirror(accountId?: string | null): Partial<UserVisualSettings> {
  let mirror = readMirror(THEME_STORAGE_KEY)
  if (accountId === null && mirror.accountId) mirror = readMirror(GUEST_THEME_STORAGE_KEY)
  if (accountId !== undefined && (mirror.accountId ?? null) !== accountId) return {}
  const { themeType, themeColor, themeColorCustom, seed, locale, unitSystem, timezone } = mirror
  return {
    ...(themeType === 'system' || themeType === 'light' || themeType === 'dark' ? { themeType } : {}),
    ...(typeof themeColor === 'string' ? { themeColor } : typeof seed === 'string' ? { themeColor: normalizeHexColor(seed) } : {}),
    ...(typeof themeColorCustom === 'string' && /^#[0-9a-f]{6}$/i.test(themeColorCustom) ? { themeColorCustom } : {}),
    ...(typeof locale === 'string' ? { locale } : {}),
    ...(typeof timezone === 'string' ? { timezone } : {}),
    ...(unitSystem === 'metric' || unitSystem === 'imperial' ? { unitSystem } : {}),
    sharpAppearanceMode: mirror.sharpAppearanceMode === true,
    flatAppearanceMode: mirror.flatAppearanceMode === true,
    coloredSidebar: mirror.coloredSidebar === true,
    reducedMotion: mirror.reducedMotion === true,
  }
}

export function applyVisualSettingsToDocument(
  settings: Partial<UserVisualSettings>,
  { accountId = null, persist = true }: { accountId?: string | null; persist?: boolean } = {},
): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const themeType = settings.themeType ?? 'system'
  const isDark = resolveEffectiveDarkMode(themeType)
  const seed = normalizeHexColor(settings.themeColorCustom || settings.themeColor, '#f06e8e')
  const theme = themeFromSourceColor(argbFromHex(seed))
  const tokens = schemeTokens(theme, isDark)

  for (const [k, v] of Object.entries(tokens)) {
    root.style.setProperty(k, v)
  }

  root.dataset.theme = isDark ? 'dark' : 'light'
  root.dataset.sharp = settings.sharpAppearanceMode ? 'true' : 'false'
  root.dataset.flat = settings.flatAppearanceMode ? 'true' : 'false'
  root.dataset.coloredSidebar = settings.coloredSidebar ? 'true' : 'false'
  root.dataset.reducedMotion = settings.reducedMotion ? 'true' : 'false'
  root.style.colorScheme = isDark ? 'dark' : 'light'

  if (!persist) return
  try {
    if (accountId) {
      const previous = readMirror(THEME_STORAGE_KEY)
      if (!previous.accountId && previous.themeType) {
        localStorage.setItem(GUEST_THEME_STORAGE_KEY, JSON.stringify(previous))
      }
    }
    localStorage.setItem(
      THEME_STORAGE_KEY,
      JSON.stringify({
        themeType,
        accountId,
        seed,
        themeColor: settings.themeColor,
        themeColorCustom: settings.themeColorCustom,
        locale: settings.locale,
        timezone: settings.timezone,
        unitSystem: settings.unitSystem,
        light: isDark ? schemeTokens(theme, false) : tokens,
        dark: isDark ? tokens : schemeTokens(theme, true),
        sharpAppearanceMode: Boolean(settings.sharpAppearanceMode),
        flatAppearanceMode: Boolean(settings.flatAppearanceMode),
        coloredSidebar: Boolean(settings.coloredSidebar),
        reducedMotion: Boolean(settings.reducedMotion),
      }),
    )
  } catch {
    // Ignore restricted storage contexts
  }
}

/** Applies the saved scheme before the console renders its first frame. */
export function getThemeHydrationInlineScript(): string {
  return `(function () {
  var cfg = {}, root = document.documentElement;
  try { cfg = JSON.parse(localStorage.getItem(${JSON.stringify(THEME_STORAGE_KEY)})) || {}; } catch (_) {}
  var dark = cfg.themeType === 'dark' || (cfg.themeType !== 'light' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  var mode = dark ? 'dark' : 'light';
  root.style.colorScheme = root.dataset.theme = mode;
  root.dataset.sharp = cfg.sharpAppearanceMode === true;
  root.dataset.flat = cfg.flatAppearanceMode === true;
  root.dataset.coloredSidebar = cfg.coloredSidebar === true;
  root.dataset.reducedMotion = cfg.reducedMotion === true;
  var colors = cfg[mode] || {};
  Object.keys(colors).forEach(function (key) {
    if (/^--md-sys-color-[a-z-]+$/.test(key) && /^#[0-9a-f]{6}$/i.test(colors[key])) root.style.setProperty(key, colors[key]);
  });
})();`
}
