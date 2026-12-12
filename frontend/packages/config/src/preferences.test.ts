import { describe, expect, it } from 'vitest'
import {
  DEFAULT_VISUAL_SETTINGS,
  detectBrowserLocale,
  getUnconfiguredAccountFields,
  isFactorySeededAccountSettings,
  listAvailableTimezones,
  normalizeSupportedTimezone,
  parsePreferenceCookie,
  resolveGuestPreferences,
} from './index.ts'

describe('preference resolution cascade and normalization', () => {
  it('scans navigator.languages in order and falls back cleanly', () => {
    expect(detectBrowserLocale(['fr-FR', 'ja-JP', 'en-US'], 'zh-Hans')).toBe('ja')
    expect(detectBrowserLocale(['zh-TW', 'en-US'], 'zh-Hans')).toBe('zh-Hant')
    expect(detectBrowserLocale(['zh-CN'], 'en')).toBe('zh-Hans')
    expect(detectBrowserLocale(['de-DE', 'es-ES'], 'zh-Hans')).toBe('zh-Hans')
  })

  it('validates IANA timezones and rejects pseudo-values like auto or CST abbreviations', () => {
    expect(normalizeSupportedTimezone('Asia/Tokyo', 'UTC')).toBe('Asia/Tokyo')
    expect(normalizeSupportedTimezone('auto', 'Asia/Shanghai')).toBe('Asia/Shanghai')
    expect(normalizeSupportedTimezone('Invalid/Zone', 'UTC')).toBe('UTC')
    expect(normalizeSupportedTimezone('', 'UTC')).toBe('UTC')
  })

  it('applies explicit guest values over device detection and falls back to device env for unset fields', () => {
    const resolved = resolveGuestPreferences({
      guestValues: { themeType: 'dark', themeColor: '#14b8a6' },
      explicitFields: ['themeType', 'themeColor'],
      device: { locale: 'ja', timezone: 'Asia/Tokyo', reducedMotion: false },
      defaults: DEFAULT_VISUAL_SETTINGS,
    })

    expect(resolved.themeType).toBe('dark')
    expect(resolved.themeColor).toBe('#14b8a6')
    expect(resolved.locale).toBe('ja')
    expect(resolved.timezone).toBe('Asia/Tokyo')
  })

  it('respects explicit guest locale and timezone over browser environment', () => {
    const resolved = resolveGuestPreferences({
      guestValues: { locale: 'ko', timezone: 'Asia/Seoul' },
      explicitFields: ['locale', 'timezone'],
      device: { locale: 'en', timezone: 'UTC', reducedMotion: false },
      defaults: DEFAULT_VISUAL_SETTINGS,
    })

    expect(resolved.locale).toBe('ko')
    expect(resolved.timezone).toBe('Asia/Seoul')
  })

  it('detects untouched factory-seeded account settings deterministically', () => {
    expect(isFactorySeededAccountSettings({
      profileCreatedAt: '2026-12-13T00:00:00.000Z',
      settingsUpdatedAt: '2026-12-13T00:00:00.000Z',
    })).toBe(true)
    expect(isFactorySeededAccountSettings({
      profileCreatedAt: '2026-12-13T00:00:00.000Z',
      settingsUpdatedAt: '2026-12-13T00:05:00.000Z',
    })).toBe(false)
    expect(isFactorySeededAccountSettings({
      profileCreatedAt: undefined,
      settingsUpdatedAt: undefined,
    })).toBe(false)
  })

  it('deduplicates curated and custom valid IANA timezones', () => {
    const zones = listAvailableTimezones(['Pacific/Auckland', 'Asia/Tokyo', 'bad/zone'])
    expect(zones[0]).toBe('Pacific/Auckland')
    expect(zones.filter(z => z === 'Asia/Tokyo')).toHaveLength(1)
    expect(zones).not.toContain('bad/zone')
  })

  it('uses backend explicitFields to identify unconfigured fields even after onboarding edits', () => {
    const keys = ['locale', 'timezone', 'themeType', 'reducedMotion'] as const
    expect(getUnconfiguredAccountFields(
      { locale: 'en', timezone: 'UTC', explicitFields: [], updatedAt: '2026-12-13T05:00:00Z' },
      keys,
      { profileCreatedAt: '2026-12-13T00:00:00Z' },
    )).toEqual(['locale', 'timezone', 'themeType', 'reducedMotion'])

    expect(getUnconfiguredAccountFields(
      { locale: 'en', timezone: 'UTC', explicitFields: ['reducedMotion'] },
      keys,
    )).toEqual(['locale', 'timezone', 'themeType'])
  })

  it('parses and sanitizes the host-scoped dk_console_prefs cookie safely', () => {
    const encoded = encodeURIComponent(JSON.stringify({ l: 'zh-Hans', t: 'dark', tz: 'Asia/Shanghai' }))
    expect(parsePreferenceCookie(`foo=1; dk_console_prefs=${encoded}; bar=2`)).toEqual({
      locale: 'zh-Hans',
      themeType: 'dark',
      timezone: 'Asia/Shanghai',
    })
    expect(parsePreferenceCookie('dk_console_prefs=%7Bbroken')).toBeNull()
  })
})
