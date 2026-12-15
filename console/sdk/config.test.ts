import { describe, expect, it } from 'vitest'
import { normalizeSupportedLocale, parseConsolePublicConfig, parseConsoleServerConfig } from './index.ts'

describe('@dokidoki/config', () => {
  it('applies safe defaults and rejects invalid server origins', () => {
    const pub = parseConsolePublicConfig({})
    expect(pub.defaultLocale).toBe('zh-Hans')

    const srv = parseConsoleServerConfig({ backendOrigin: 'https://127.0.0.1:30000' })
    expect(srv.highSecTtlSeconds).toBe(900)
    expect(() => parseConsoleServerConfig({ backendOrigin: 'not-a-url' })).toThrow()
  })

  it('normalizes BCP-47 tags into the 5 baseline locales', () => {
    expect(normalizeSupportedLocale('zh_TW')).toBe('zh-Hant')
    expect(normalizeSupportedLocale('zh-CN')).toBe('zh-Hans')
    expect(normalizeSupportedLocale('ja-JP')).toBe('ja')
    expect(normalizeSupportedLocale('ko-KR')).toBe('ko')
    expect(normalizeSupportedLocale('fr-FR')).toBe('en')
  })
})
