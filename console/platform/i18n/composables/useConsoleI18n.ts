import {
  SUPPORTED_LOCALES,
  humanizeIdentifier,
  lookupCommonEnumLabel,
  normalizeEnumToken,
  normalizeSupportedLocale,
  normalizeSupportedTimezone,
  type SupportedLocale,
} from '~/sdk'
import { computed, reactive, ref } from 'vue'

export { humanizeIdentifier, lookupCommonEnumLabel, normalizeEnumToken }

export const LOCALE_LABELS: Record<SupportedLocale, string> = {
  en: 'English',
  'zh-Hans': '简体中文',
  'zh-Hant': '繁體中文',
  ja: '日本語',
  ko: '한국어',
}

const rawLocaleModules = import.meta.glob<{ default?: Record<string, unknown> }>([
  '../../*/locales/*.json',
  '../../../domains/*/locales/*.json',
])

const localeLoadersByLocale: Record<SupportedLocale, Array<() => Promise<Record<string, unknown>>>> = {
  en: [],
  'zh-Hans': [],
  'zh-Hant': [],
  ja: [],
  ko: [],
}

for (const [filePath, loader] of Object.entries(rawLocaleModules)) {
  const match = /\/locales\/([^/]+)\.json$/.exec(filePath)
  const loc = match?.[1] as SupportedLocale | undefined
  if (loc && SUPPORTED_LOCALES.includes(loc)) {
    localeLoadersByLocale[loc].push(async () => {
      const mod = await loader()
      return (mod?.default ?? mod ?? {}) as Record<string, unknown>
    })
  }
}

const currentLocale = ref<SupportedLocale>('zh-Hans')
const currentTimezone = ref<string>('UTC')
const currentUnitSystem = ref<'metric' | 'imperial'>('metric')
const bundles = reactive<Record<SupportedLocale, Record<string, string>>>({
  en: {},
  'zh-Hans': {},
  'zh-Hant': {},
  ja: {},
  ko: {},
})
const loadedLocales = new Set<SupportedLocale>()
const loadingPromises = new Map<SupportedLocale, Promise<void>>()
let localeApplySeq = 0

function flattenMessages(input: Record<string, unknown>, prefix = '', out: Record<string, string> = {}): Record<string, string> {
  for (const [key, val] of Object.entries(input)) {
    const fullKey = prefix ? `${prefix}.${key}` : key
    if (typeof val === 'string') {
      out[fullKey] = val
    } else if (val && typeof val === 'object' && !Array.isArray(val)) {
      flattenMessages(val as Record<string, unknown>, fullKey, out)
    }
  }
  return out
}

export async function loadLocaleBundle(locale: SupportedLocale): Promise<void> {
  if (loadedLocales.has(locale)) return
  const existing = loadingPromises.get(locale)
  if (existing) return existing

  const task = (async () => {
    const loaders = localeLoadersByLocale[locale] ?? []
    const merged: Record<string, string> = {}
    const results = await Promise.allSettled(loaders.map(loader => loader()))
    for (const res of results) {
      if (res.status === 'fulfilled' && res.value) {
        flattenMessages(res.value, '', merged)
      }
    }
    bundles[locale] = merged
    loadedLocales.add(locale)
  })().finally(() => {
    loadingPromises.delete(locale)
  })

  loadingPromises.set(locale, task)
  return task
}

export interface RegionalPrefsInput {
  locale?: string
  timezone?: string
  unitSystem?: 'metric' | 'imperial'
}

export async function initConsoleI18n(initial?: string | RegionalPrefsInput): Promise<void> {
  const input: RegionalPrefsInput = typeof initial === 'string' ? { locale: initial } : (initial ?? {})
  const fallbackBrowserLocale = typeof navigator !== 'undefined' ? navigator.language : 'zh-Hans'
  const resolvedLocale = normalizeSupportedLocale(input.locale || fallbackBrowserLocale)
  if (input.timezone) {
    currentTimezone.value = normalizeSupportedTimezone(input.timezone, currentTimezone.value)
  }
  if (input.unitSystem === 'metric' || input.unitSystem === 'imperial') {
    currentUnitSystem.value = input.unitSystem
  }
  const seq = ++localeApplySeq
  await Promise.all([loadLocaleBundle('en'), loadLocaleBundle(resolvedLocale)])
  if (seq !== localeApplySeq) return
  currentLocale.value = resolvedLocale
  if (typeof document !== 'undefined') {
    document.documentElement.lang = resolvedLocale
  }
}

export interface FormattedTimestampWithUtc {
  readonly display: string
  readonly utcIso: string
}

const localeChangeListeners = new Set<(locale: SupportedLocale) => void>()

export function onConsoleLocaleChanged(listener: (locale: SupportedLocale) => void): () => void {
  localeChangeListeners.add(listener)
  return () => localeChangeListeners.delete(listener)
}

function notifyLocaleChanged(next: SupportedLocale) {
  for (const listener of localeChangeListeners) {
    try {
      listener(next)
    } catch {
      // Ignore subscriber errors
    }
  }
}

export async function setConsoleRegionalPrefs(prefs: RegionalPrefsInput): Promise<void> {
  if (prefs.timezone) {
    currentTimezone.value = normalizeSupportedTimezone(prefs.timezone, currentTimezone.value)
  }
  if (prefs.unitSystem === 'metric' || prefs.unitSystem === 'imperial') {
    currentUnitSystem.value = prefs.unitSystem
  }
  if (!prefs.locale) return

  const normalized = normalizeSupportedLocale(prefs.locale)
  const seq = ++localeApplySeq
  await loadLocaleBundle(normalized)
  if (seq !== localeApplySeq) return
  const changed = currentLocale.value !== normalized
  currentLocale.value = normalized
  if (typeof document !== 'undefined') {
    document.documentElement.lang = normalized
  }
  if (changed) {
    notifyLocaleChanged(normalized)
  }
}

export function hasTranslationKey(key: string): boolean {
  return Boolean(bundles[currentLocale.value]?.[key] ?? bundles.en?.[key])
}

export function translateKey(key: string, params?: Record<string, string | number>): string {
  const template = bundles[currentLocale.value]?.[key] ?? bundles.en?.[key] ?? key
  if (!params) return template
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (_, name: string) =>
    params[name] !== undefined ? String(params[name]) : `{${name}}`,
  )
}

export function translateEnum(
  prefix: string | null | undefined,
  rawValue: string | number | boolean | null | undefined,
  fallback?: string,
): string {
  if (rawValue === null || rawValue === undefined || rawValue === '') return fallback ?? '—'
  const raw = String(rawValue).trim()
  if (!raw) return fallback ?? '—'
  const norm = normalizeEnumToken(raw)
  if (prefix) {
    const exactKey = `${prefix}.${raw}`
    if (hasTranslationKey(exactKey)) return translateKey(exactKey)
    const normKey = `${prefix}.${norm}`
    if (hasTranslationKey(normKey)) return translateKey(normKey)
  }
  const common = lookupCommonEnumLabel(currentLocale.value, raw)
  if (common) return common
  if (fallback !== undefined) return fallback
  return /^[a-z0-9_.:/-]+$/i.test(raw) ? humanizeIdentifier(raw) : raw
}

export function useConsoleI18n() {
  const locale = computed(() => currentLocale.value)
  const timezone = computed(() => currentTimezone.value)
  const unitSystem = computed(() => currentUnitSystem.value)

  function formatDateTime(input?: string | number | Date | null): string {
    if (!input) return '—'
    const date = input instanceof Date ? input : new Date(input)
    if (Number.isNaN(date.getTime())) return String(input)
    try {
      return new Intl.DateTimeFormat(currentLocale.value, {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: currentTimezone.value || 'UTC',
      }).format(date)
    } catch {
      return date.toISOString().replace('T', ' ').slice(0, 19)
    }
  }

  function formatDateTimeWithUtc(input?: string | number | Date | null): FormattedTimestampWithUtc {
    if (!input) return { display: '—', utcIso: '' }
    const date = input instanceof Date ? input : new Date(input)
    if (Number.isNaN(date.getTime())) return { display: String(input), utcIso: String(input) }
    return {
      display: formatDateTime(date),
      utcIso: date.toISOString(),
    }
  }

  function formatNumber(input?: number | null): string {
    if (input === null || input === undefined || Number.isNaN(input)) return '—'
    try {
      return new Intl.NumberFormat(currentLocale.value).format(input)
    } catch {
      return String(input)
    }
  }

  function formatBytes(bytes?: number | null): string {
    if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) return '—'
    const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'] as const
    let value = bytes
    let idx = 0
    while (value >= 1024 && idx < units.length - 1) {
      value /= 1024
      idx++
    }
    try {
      return new Intl.NumberFormat(currentLocale.value, {
        style: 'unit',
        unit: units[idx],
        unitDisplay: 'short',
        maximumFractionDigits: idx === 0 ? 0 : 1,
      }).format(value)
    } catch {
      const labels = ['B', 'KB', 'MB', 'GB', 'TB']
      return `${idx === 0 ? Math.round(value) : value.toFixed(1)} ${labels[idx]}`
    }
  }

  function formatMeasurement(value?: number | null, kind: 'distance' | 'temperature' = 'distance'): string {
    if (value === null || value === undefined || !Number.isFinite(value)) return '—'
    const imperial = currentUnitSystem.value === 'imperial'
    const converted = kind === 'temperature'
      ? (imperial ? (value * 9) / 5 + 32 : value)
      : (imperial ? value * 0.621371 : value)
    const unit = kind === 'temperature'
      ? (imperial ? 'fahrenheit' : 'celsius')
      : (imperial ? 'mile' : 'kilometer')
    try {
      return new Intl.NumberFormat(currentLocale.value, {
        style: 'unit',
        unit,
        unitDisplay: 'short',
        maximumFractionDigits: 1,
      }).format(converted)
    } catch {
      return `${converted.toFixed(1)} ${unit}`
    }
  }

  return {
    locale,
    timezone,
    unitSystem,
    supportedLocales: SUPPORTED_LOCALES,
    localeLabels: LOCALE_LABELS,
    t: translateKey,
    te: translateEnum,
    hasKey: hasTranslationKey,
    humanize: humanizeIdentifier,
    formatDateTime,
    formatDateTimeWithUtc,
    formatNumber,
    formatBytes,
    formatMeasurement,
  }
}
