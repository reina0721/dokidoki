import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  PREFERENCE_COOKIE_KEY,
  PREFERENCE_STORAGE_KEY,
  THEME_STORAGE_KEY,
  applyVisualSettingsToDocument,
  generateMd3Tokens,
  getThemeHydrationInlineScript,
  readPreferenceStorage,
  readVisualSettingsMirror,
  updateWorkbenchPreferences,
  writePendingPreferenceSync,
} from './palette.ts'

describe('first paint appearance and v2 preference storage', () => {
  afterEach(() => vi.unstubAllGlobals())
  beforeEach(() => {
    const values = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
    })
    document.documentElement.removeAttribute('style')
    document.documentElement.removeAttribute('lang')
    document.documentElement.removeAttribute('data-theme')
    document.documentElement.removeAttribute('data-sidebar-collapsed')
    document.documentElement.removeAttribute('data-reduced-motion')
  })

  it.each([false, true])('restores custom colors, locale, and sidebar state before Vue starts (dark=%s)', dark => {
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: query.includes('color-scheme') ? dark : false,
    }) as MediaQueryList)
    try {
      applyVisualSettingsToDocument({
        locale: 'ja',
        timezone: 'Asia/Tokyo',
        themeType: 'system',
        themeColorCustom: '#169887',
        coloredSidebar: true,
      })
      updateWorkbenchPreferences({ sidebarCollapsed: true, tablePageSizes: { '/identity/users': 50 } })
      document.documentElement.removeAttribute('style')
      document.documentElement.removeAttribute('lang')
      document.documentElement.removeAttribute('data-sidebar-collapsed')

      new Function(getThemeHydrationInlineScript())()

      const root = document.documentElement
      expect(root.lang).toBe('ja')
      expect(root.style.getPropertyValue('--md-sys-color-primary')).toBe(generateMd3Tokens('#169887', dark)['--md-sys-color-primary'])
      expect(root.dataset.coloredSidebar).toBe('true')
      expect(root.dataset.sidebarCollapsed).toBe('true')
      expect(root.style.colorScheme).toBe(dark ? 'dark' : 'light')
      expect(document.cookie).toContain(`${PREFERENCE_COOKIE_KEY}=`)
    } finally {
      vi.restoreAllMocks()
    }
  })

  it('honors OS prefers-reduced-motion in first paint script even when stored preference is false', () => {
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: query.includes('reduced-motion'),
    }) as MediaQueryList)
    try {
      applyVisualSettingsToDocument({ themeType: 'light', reducedMotion: false })
      document.documentElement.removeAttribute('data-reduced-motion')
      new Function(getThemeHydrationInlineScript())()
      expect(document.documentElement.dataset.reducedMotion).toBe('true')
    } finally {
      vi.restoreAllMocks()
    }
  })

  it('migrates legacy theme + locale keys into v2 storage and prunes legacy keys on write', () => {
    localStorage.setItem(THEME_STORAGE_KEY, JSON.stringify({ themeType: 'dark', seed: '#14b8a6' }))
    localStorage.setItem('dokidoki:console:locale', 'ko')

    const migrated = readPreferenceStorage()
    expect(migrated.schemaVersion).toBe(2)
    expect(migrated.guest.values).toMatchObject({ themeType: 'dark', themeColor: '#14b8a6', locale: 'ko' })
    expect(migrated.guest.explicitFields).toContain('locale')

    applyVisualSettingsToDocument({ themeType: 'dark', themeColor: '#14b8a6', locale: 'ko' }, { accountId: null })
    expect(localStorage.getItem(PREFERENCE_STORAGE_KEY)).toBeTruthy()
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
    expect(localStorage.getItem('dokidoki:console:locale')).toBeNull()
  })

  it('caps per-account local mirrors at 5 entries using LRU eviction', () => {
    let now = 1000
    vi.spyOn(Date, 'now').mockImplementation(() => ++now)
    try {
      for (let i = 1; i <= 7; i++) {
        applyVisualSettingsToDocument({ locale: 'en', themeType: i % 2 ? 'dark' : 'light' }, { accountId: `acc-${i}` })
      }
      const storage = readPreferenceStorage()
      const keys = Object.keys(storage.accounts)
      expect(keys).toHaveLength(5)
      expect(keys).not.toContain('acc-1')
      expect(keys).not.toContain('acc-2')
      expect(readVisualSettingsMirror('acc-7').themeType).toBe('dark')
    } finally {
      vi.restoreAllMocks()
    }
  })

  it('applies the system mode even when the stored mirror is malformed', () => {
    localStorage.setItem(THEME_STORAGE_KEY, '{')
    document.documentElement.removeAttribute('data-theme')
    new Function(getThemeHydrationInlineScript())()
    expect(document.documentElement.dataset.theme).toBe(window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
  })

  it('overlays matching pendingSync changes and marks data-booting during first paint', () => {
    applyVisualSettingsToDocument({ locale: 'en', themeType: 'light' }, { accountId: 'acc-1' })
    writePendingPreferenceSync('acc-1', { locale: 'zh-Hans', themeType: 'dark' })
    document.documentElement.removeAttribute('lang')
    document.documentElement.removeAttribute('data-theme')
    document.documentElement.removeAttribute('data-booting')

    new Function(getThemeHydrationInlineScript())()

    expect(document.documentElement.lang).toBe('zh-Hans')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.dataset.booting).toBe('true')
  })
})
