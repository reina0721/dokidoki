import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { applyVisualSettingsToDocument, generateMd3Tokens, getThemeHydrationInlineScript, THEME_STORAGE_KEY } from './palette.ts'

describe('first paint appearance', () => {
  afterEach(() => vi.unstubAllGlobals())
  beforeEach(() => {
    const values = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
    })
    document.documentElement.removeAttribute('style')
  })

  it.each([false, true])('restores custom colors before Vue starts (dark=%s)', dark => {
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: dark } as MediaQueryList)
    try {
      applyVisualSettingsToDocument({ themeType: 'system', themeColorCustom: '#169887', coloredSidebar: true })
      document.documentElement.removeAttribute('style')
      new Function(getThemeHydrationInlineScript())()
      const root = document.documentElement
      expect(root.style.getPropertyValue('--md-sys-color-primary')).toBe(generateMd3Tokens('#169887', dark)['--md-sys-color-primary'])
      expect(root.dataset.coloredSidebar).toBe('true')
      expect(root.style.colorScheme).toBe(dark ? 'dark' : 'light')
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
})
