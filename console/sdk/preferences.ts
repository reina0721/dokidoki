import type {
  SupportedLocale,
  UserVisualSettings,
  VisualSettingKey,
  WorkbenchDevicePreferences,
} from '~/ui/tokens/types.ts'
import type { AccountSettingsPayload } from './auth.ts'

export const VISUAL_SETTING_KEYS: readonly VisualSettingKey[] = Object.freeze([
  'locale',
  'timezone',
  'unitSystem',
  'reducedMotion',
  'themeType',
  'themeColor',
  'themeColorCustom',
  'coloredSidebar',
  'dataSaverMode',
  'sharpAppearanceMode',
  'flatAppearanceMode',
])

export const DEFAULT_WORKBENCH_PREFERENCES: WorkbenchDevicePreferences = Object.freeze({
  sidebarCollapsed: false,
  tablePageSizes: Object.freeze({}),
  loadingStyle: 'veil',
  skeletonAnimation: 'shimmer',
  density: 'compact',
  radiusPreset: 'default',
  fontScale: 1,
  motionScale: 1,
  pageTransitionStyle: 'slide',
  rippleEnabled: true,
  defaultPageSize: 20,
})

export const CURATED_IANA_TIMEZONES = Object.freeze([
  'UTC',
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Taipei',
  'Asia/Tokyo',
  'Asia/Seoul',
  'Asia/Singapore',
  'Europe/London',
  'Europe/Berlin',
  'America/Los_Angeles',
  'America/New_York',
  'Australia/Sydney',
] as const)

export interface DevicePreferenceEnvironment {
  readonly locale: SupportedLocale
  readonly timezone: string
  readonly reducedMotion: boolean
}

export function matchSupportedLocale(raw?: string | null): SupportedLocale | null {
  if (!raw) return null
  const lower = raw.trim().toLowerCase().replaceAll('_', '-')
  if (!lower) return null
  if (lower.startsWith('zh-hant') || lower.startsWith('zh-tw') || lower.startsWith('zh-hk') || lower.startsWith('zh-mo')) {
    return 'zh-Hant'
  }
  if (lower.startsWith('zh')) return 'zh-Hans'
  if (lower.startsWith('ja')) return 'ja'
  if (lower.startsWith('ko')) return 'ko'
  if (lower.startsWith('en')) return 'en'
  return null
}

export function detectBrowserLocale(
  languages?: readonly string[] | null,
  fallback: SupportedLocale = 'zh-Hans',
): SupportedLocale {
  if (languages) {
    for (const candidate of languages) {
      const matched = matchSupportedLocale(candidate)
      if (matched) return matched
    }
  }
  return fallback
}

export function normalizeSupportedTimezone(raw?: string | null, fallback = 'UTC'): string {
  const trimmed = raw?.trim()
  if (!trimmed || trimmed.toLowerCase() === 'auto') return fallback
  try {
    return Intl.DateTimeFormat(undefined, { timeZone: trimmed }).resolvedOptions().timeZone || trimmed
  } catch {
    return fallback
  }
}

export function detectDevicePreferences(fallbackLocale: SupportedLocale = 'zh-Hans'): DevicePreferenceEnvironment {
  const browserLanguages: string[] = []
  if (typeof navigator !== 'undefined') {
    if (Array.isArray(navigator.languages)) {
      browserLanguages.push(...navigator.languages)
    }
    if (typeof navigator.language === 'string' && navigator.language) {
      browserLanguages.push(navigator.language)
    }
  }

  let detectedTimezone: string
  try {
    const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone
    detectedTimezone = normalizeSupportedTimezone(resolved, 'UTC')
  } catch {
    detectedTimezone = 'UTC'
  }

  let reducedMotion = false
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    try {
      reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    } catch {
      reducedMotion = false
    }
  }

  return {
    locale: detectBrowserLocale(browserLanguages, fallbackLocale),
    timezone: detectedTimezone,
    reducedMotion,
  }
}

export function resolveGuestPreferences(params: {
  guestValues: Partial<UserVisualSettings>
  explicitFields?: readonly VisualSettingKey[]
  device: DevicePreferenceEnvironment
  defaults: UserVisualSettings
}): UserVisualSettings {
  const { guestValues, explicitFields, device, defaults } = params
  const explicitSet = explicitFields ? new Set<VisualSettingKey>(explicitFields) : null

  const resolved: Record<string, unknown> = {
    ...defaults,
    locale: device.locale,
    timezone: device.timezone,
  }

  for (const key of VISUAL_SETTING_KEYS) {
    const val = guestValues[key]
    if (val === undefined || val === null) continue
    if (explicitSet && explicitSet.size > 0 && !explicitSet.has(key) && (key === 'locale' || key === 'timezone')) {
      continue
    }
    resolved[key] = val
  }

  resolved.locale = matchSupportedLocale(String(resolved.locale ?? '')) ?? device.locale
  resolved.timezone = normalizeSupportedTimezone(String(resolved.timezone ?? ''), device.timezone)

  return resolved as unknown as UserVisualSettings
}

export function isFactorySeededAccountSettings(params: {
  profileCreatedAt?: string | null
  settingsUpdatedAt?: string | null
}): boolean {
  const created = params.profileCreatedAt?.trim() ?? ''
  const updated = params.settingsUpdatedAt?.trim() ?? ''
  return created.length > 0 && updated.length > 0 && created === updated
}

export function getUnconfiguredAccountFields(
  payload: AccountSettingsPayload,
  keys: readonly VisualSettingKey[],
  meta: { profileCreatedAt?: string | null } = {},
): VisualSettingKey[] {
  if (Array.isArray(payload.explicitFields)) {
    const explicit = new Set<string>(payload.explicitFields)
    return keys.filter(key => !explicit.has(key))
  }
  if (
    isFactorySeededAccountSettings({
      profileCreatedAt: meta.profileCreatedAt,
      settingsUpdatedAt: payload.updatedAt,
    })
  ) {
    return [...keys]
  }
  return []
}

export interface ParsedPreferenceCookie {
  readonly locale?: SupportedLocale
  readonly themeType?: 'system' | 'light' | 'dark'
  readonly timezone?: string
}

export function parsePreferenceCookie(
  cookieHeader?: string | null,
  cookieName = 'dk_console_prefs',
): ParsedPreferenceCookie | null {
  if (!cookieHeader) return null
  const prefix = `${cookieName}=`
  const parts = cookieHeader.split(';')
  let encoded = ''
  for (const part of parts) {
    const trimmed = part.trim()
    if (trimmed.startsWith(prefix)) {
      encoded = trimmed.slice(prefix.length)
      break
    }
  }
  if (!encoded) return null
  try {
    const parsed = JSON.parse(decodeURIComponent(encoded)) as Record<string, unknown>
    if (!parsed || typeof parsed !== 'object') return null
    const locale = matchSupportedLocale(typeof parsed.l === 'string' ? parsed.l : undefined) ?? undefined
    const themeType = parsed.t === 'system' || parsed.t === 'light' || parsed.t === 'dark' ? parsed.t : undefined
    const timezone = typeof parsed.tz === 'string' ? normalizeSupportedTimezone(parsed.tz, '') || undefined : undefined
    if (!locale && !themeType && !timezone) return null
    return {
      ...(locale ? { locale } : {}),
      ...(themeType ? { themeType } : {}),
      ...(timezone ? { timezone } : {}),
    }
  } catch {
    return null
  }
}

export function listAvailableTimezones(extraZones: readonly (string | undefined | null)[] = []): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  const pushValid = (zone?: string | null) => {
    if (!zone) return
    const normalized = normalizeSupportedTimezone(zone, '')
    if (!normalized || seen.has(normalized)) return
    seen.add(normalized)
    result.push(normalized)
  }
  for (const extra of extraZones) pushValid(extra)
  for (const curated of CURATED_IANA_TIMEZONES) pushValid(curated)
  return result
}
