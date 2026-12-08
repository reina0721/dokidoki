import type { UserVisualSettings } from '@dokidoki/contracts'
import { argbFromHex, hexFromArgb, themeFromSourceColor } from '@material/material-color-utilities'

export const THEME_STORAGE_KEY = 'dokidoki:console:theme'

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
  const safeHex = normalizeHexColor(seedHex)
  const theme = themeFromSourceColor(argbFromHex(safeHex))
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

export function applyVisualSettingsToDocument(settings: Partial<UserVisualSettings>): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const themeType = settings.themeType ?? 'system'
  const isDark = resolveEffectiveDarkMode(themeType)
  const seed = normalizeHexColor(settings.themeColorCustom || settings.themeColor, '#f06e8e')
  const tokens = generateMd3Tokens(seed, isDark)

  for (const [k, v] of Object.entries(tokens)) {
    root.style.setProperty(k, v)
  }

  root.dataset.theme = isDark ? 'dark' : 'light'
  root.dataset.sharp = settings.sharpAppearanceMode ? 'true' : 'false'
  root.dataset.flat = settings.flatAppearanceMode ? 'true' : 'false'
  root.dataset.coloredSidebar = settings.coloredSidebar ? 'true' : 'false'
  root.dataset.reducedMotion = settings.reducedMotion ? 'true' : 'false'
  root.style.colorScheme = isDark ? 'dark' : 'light'

  try {
    localStorage.setItem(
      THEME_STORAGE_KEY,
      JSON.stringify({
        themeType,
        seed,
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

/**
 * Tiny synchronous inline script injected into <head> to prevent light/dark FOUC before Vue hydration.
 */
export function getThemeHydrationInlineScript(): string {
  return `(function(){try{var raw=localStorage.getItem(${JSON.stringify(THEME_STORAGE_KEY)});var cfg=raw?JSON.parse(raw):{};var mode=cfg.themeType||'system';var dark=mode==='dark'||(mode==='system'&&window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches);var r=document.documentElement;r.dataset.theme=dark?'dark':'light';r.dataset.sharp=cfg.sharpAppearanceMode?'true':'false';r.dataset.flat=cfg.flatAppearanceMode?'true':'false';r.dataset.coloredSidebar=cfg.coloredSidebar?'true':'false';r.dataset.reducedMotion=cfg.reducedMotion?'true':'false';r.style.colorScheme=dark?'dark':'light';}catch(e){}})();`
}
