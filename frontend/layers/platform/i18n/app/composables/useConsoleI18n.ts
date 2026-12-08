import { domainLocaleLoaders } from '#dokidoki/extensions'
import { normalizeSupportedLocale } from '@dokidoki/config'
import { SUPPORTED_LOCALES, type SupportedLocale } from '@dokidoki/contracts'
import { computed, reactive, ref } from 'vue'

const LOCALE_STORAGE_KEY = 'dokidoki:console:locale'

export const LOCALE_LABELS: Record<SupportedLocale, string> = {
  en: 'English',
  'zh-Hans': '简体中文',
  'zh-Hant': '繁體中文',
  ja: '日本語',
  ko: '한국어',
}

const currentLocale = ref<SupportedLocale>('zh-Hans')
const currentTimezone = ref<string>('Asia/Shanghai')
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
    const loaders = domainLocaleLoaders[locale] ?? {}
    const merged: Record<string, string> = {}
    const results = await Promise.allSettled(
      Object.values(loaders).map(loader => loader()),
    )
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

export async function initConsoleI18n(defaultLocale?: string): Promise<void> {
  let saved: string | null = null
  if (typeof localStorage !== 'undefined') {
    try {
      saved = localStorage.getItem(LOCALE_STORAGE_KEY)
    } catch {
      saved = null
    }
  }
  const initial = normalizeSupportedLocale(
    saved || defaultLocale || (typeof navigator !== 'undefined' ? navigator.language : 'zh-Hans'),
  )
  currentLocale.value = initial
  if (typeof document !== 'undefined') {
    document.documentElement.lang = initial
  }
  await Promise.all([loadLocaleBundle('en'), loadLocaleBundle(initial)])
}

export async function setConsoleLocale(next: SupportedLocale | string): Promise<void> {
  const normalized = normalizeSupportedLocale(next)
  await loadLocaleBundle(normalized)
  currentLocale.value = normalized
  if (typeof document !== 'undefined') {
    document.documentElement.lang = normalized
  }
  if (typeof localStorage !== 'undefined') {
    try {
      localStorage.setItem(LOCALE_STORAGE_KEY, normalized)
    } catch {
      // Ignore storage restrictions
    }
  }
}

export function setConsoleRegionalPrefs(prefs: {
  locale?: string
  timezone?: string
  unitSystem?: 'metric' | 'imperial'
}): void {
  if (prefs.timezone) currentTimezone.value = prefs.timezone
  if (prefs.unitSystem) currentUnitSystem.value = prefs.unitSystem
  if (prefs.locale) {
    void setConsoleLocale(prefs.locale)
  }
}

export function translateKey(key: string, params?: Record<string, string | number>): string {
  const template = bundles[currentLocale.value]?.[key] ?? bundles.en?.[key] ?? key
  if (!params) return template
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (_, name: string) =>
    params[name] !== undefined ? String(params[name]) : `{${name}}`,
  )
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

  function formatNumber(input?: number | null): string {
    if (input === null || input === undefined || Number.isNaN(input)) return '—'
    try {
      return new Intl.NumberFormat(currentLocale.value).format(input)
    } catch {
      return String(input)
    }
  }

  return {
    locale,
    timezone,
    unitSystem,
    supportedLocales: SUPPORTED_LOCALES,
    localeLabels: LOCALE_LABELS,
    t: translateKey,
    setLocale: setConsoleLocale,
    formatDateTime,
    formatNumber,
  }
}
