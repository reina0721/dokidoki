import { SUPPORTED_LOCALES, type SupportedLocale, type UserVisualSettings } from '~/ui/tokens/types.ts'
import { z } from 'zod'
import { matchSupportedLocale } from './preferences.ts'

export {
  humanizeIdentifier,
  lookupCommonEnumLabel,
  normalizeEnumToken,
} from './enums.ts'
export {
  CURATED_IANA_TIMEZONES,
  DEFAULT_WORKBENCH_PREFERENCES,
  VISUAL_SETTING_KEYS,
  detectBrowserLocale,
  detectDevicePreferences,
  getUnconfiguredAccountFields,
  isFactorySeededAccountSettings,
  listAvailableTimezones,
  matchSupportedLocale,
  normalizeSupportedTimezone,
  parsePreferenceCookie,
  type DevicePreferenceEnvironment,
  type ParsedPreferenceCookie,
  resolveGuestPreferences,
} from './preferences.ts'

export const consolePublicConfigSchema = z.object({
  appName: z.string().min(1).default('DokiDoki Console'),
  apiBase: z.string().default(''),
  communitySiteUrl: z.string().url().or(z.literal('')).default('http://127.0.0.1:3000'),
  defaultLocale: z.enum(SUPPORTED_LOCALES as [SupportedLocale, ...SupportedLocale[]]).default('zh-Hans'),
  environment: z.enum(['development', 'staging', 'production']).default('development'),
  excludedDomains: z.array(z.string()).default([]),
})

export type ConsolePublicConfig = z.infer<typeof consolePublicConfigSchema>

export const consoleServerConfigSchema = z.object({
  backendOrigin: z.string().url().default('https://127.0.0.1:30000'),
  allowInsecureBackendTls: z.boolean().default(false),
  highSecSessionSecret: z.string().min(16).optional(),
  highSecTtlSeconds: z.number().int().min(60).max(3600).default(900),
  allowedOrigins: z.array(z.string()).default([]),
})

export type ConsoleServerConfig = z.infer<typeof consoleServerConfigSchema>

export const DEFAULT_VISUAL_SETTINGS: UserVisualSettings = Object.freeze({
  locale: 'zh-Hans',
  timezone: 'Asia/Shanghai',
  unitSystem: 'metric',
  reducedMotion: false,
  themeType: 'system',
  themeColor: '#f06e8e',
  themeColorCustom: '',
  coloredSidebar: false,
  dataSaverMode: false,
  sharpAppearanceMode: false,
  flatAppearanceMode: false,
})

export function parseConsolePublicConfig(input: unknown): ConsolePublicConfig {
  return consolePublicConfigSchema.parse(input ?? {})
}

export function parseConsoleServerConfig(input: unknown): ConsoleServerConfig {
  return consoleServerConfigSchema.parse(input ?? {})
}

export function normalizeSupportedLocale(raw?: string | null): SupportedLocale {
  return matchSupportedLocale(raw) ?? 'en'
}
