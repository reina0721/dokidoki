import { SUPPORTED_LOCALES, type SupportedLocale, type UserVisualSettings } from '@dokidoki/contracts'
import { z } from 'zod'

export const consolePublicConfigSchema = z.object({
  appName: z.string().min(1).default('DokiDoki Console'),
  apiBase: z.string().default(''),
  communitySiteUrl: z.string().url().or(z.literal('')).default('http://127.0.0.1:3000'),
  defaultLocale: z.enum(SUPPORTED_LOCALES as [SupportedLocale, ...SupportedLocale[]]).default('zh-Hans'),
  environment: z.enum(['development', 'staging', 'production']).default('development'),
})

export type ConsolePublicConfig = z.infer<typeof consolePublicConfigSchema>

export const consoleServerConfigSchema = z.object({
  backendOrigin: z.string().url().default('https://127.0.0.1:30000'),
  allowInsecureBackendTls: z.boolean().default(false),
  highSecSessionSecret: z.string().min(16).default('dev-only-console-high-sec-ephemeral-secret'),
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
  if (!raw) return 'en'
  const lower = raw.trim().toLowerCase().replaceAll('_', '-')
  if (lower.startsWith('zh-hant') || lower.startsWith('zh-tw') || lower.startsWith('zh-hk') || lower.startsWith('zh-mo')) {
    return 'zh-Hant'
  }
  if (lower.startsWith('zh')) return 'zh-Hans'
  if (lower.startsWith('ja')) return 'ja'
  if (lower.startsWith('ko')) return 'ko'
  return 'en'
}
