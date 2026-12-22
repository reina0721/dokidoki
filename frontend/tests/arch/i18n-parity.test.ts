import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const REQUIRED_LOCALES = ['zh-Hans', 'zh-Hant', 'en', 'ja', 'ko'] as const

function extractPlaceholders(text: string): string[] {
  return [...text.matchAll(/\{([a-zA-Z0-9_]+)\}/g)]
    .map(m => m[1] ?? '')
    .sort()
}

export function findLocaleParityViolations(
  bundleName: string,
  dictionaries: Readonly<Record<string, Record<string, string>>>,
): string[] {
  const violations: string[] = []
  for (const loc of REQUIRED_LOCALES) {
    if (!dictionaries[loc]) {
      violations.push(`${bundleName}: missing locale dictionary "${loc}"`)
    }
  }
  const base = dictionaries['zh-Hans']
  if (!base) return violations

  const baseKeys = Object.keys(base).sort()
  for (const loc of REQUIRED_LOCALES) {
    const dict = dictionaries[loc]
    if (!dict) continue
    const keys = Object.keys(dict).sort()
    for (const k of baseKeys) {
      if (!(k in dict)) {
        violations.push(`${bundleName} [${loc}]: missing key "${k}"`)
        continue
      }
      if (!dict[k] || dict[k].trim().length === 0) {
        violations.push(`${bundleName} [${loc}]: empty value for key "${k}"`)
      }
      const expectedParams = extractPlaceholders(base[k] ?? '')
      const actualParams = extractPlaceholders(dict[k] ?? '')
      if (expectedParams.join(',') !== actualParams.join(',')) {
        violations.push(
          `${bundleName} [${loc}]: placeholder mismatch for "${k}" (expected {${expectedParams.join(',')}}, got {${actualParams.join(',')}})`,
        )
      }
    }
    for (const k of keys) {
      if (!(k in base)) {
        violations.push(`${bundleName} [${loc}]: unexpected extra key "${k}"`)
      }
    }
  }
  return violations
}

function loadLocaleBundle(localesDir: string): Record<string, Record<string, string>> {
  const result: Record<string, Record<string, string>> = {}
  for (const loc of REQUIRED_LOCALES) {
    const filePath = path.join(localesDir, `${loc}.json`)
    if (fs.existsSync(filePath)) {
      result[loc] = JSON.parse(fs.readFileSync(filePath, 'utf8')) as Record<string, string>
    }
  }
  return result
}

describe('architecture guard: five-locale i18n key and placeholder parity', () => {
  it('verifies packages/i18n and any domain locale bundles stay 100% aligned across 5 locales', () => {
    const coreLocalesDir = path.join(frontendRoot, 'packages', 'i18n', 'src', 'locales')
    const coreViolations = findLocaleParityViolations('packages/i18n', loadLocaleBundle(coreLocalesDir))
    expect(coreViolations).toEqual([])

    const domainsDir = path.join(frontendRoot, 'packages', 'domains')
    if (fs.existsSync(domainsDir)) {
      for (const entry of fs.readdirSync(domainsDir, { withFileTypes: true })) {
        if (!entry.isDirectory()) continue
        const domainLocales = path.join(domainsDir, entry.name, 'src', 'locales')
        if (fs.existsSync(domainLocales)) {
          expect(findLocaleParityViolations(`domains/${entry.name}`, loadLocaleBundle(domainLocales))).toEqual([])
        }
      }
    }
  })

  it('negative control: catches missing keys and mismatched interpolation placeholders', () => {
    const bad = {
      'zh-Hans': { greeting: '你好 {name}', close: '关闭' },
      'zh-Hant': { greeting: '你好 {name}', close: '關閉' },
      en: { greeting: 'Hello {user}', close: 'Close' },
      ja: { greeting: 'こんにちは {name}' },
      ko: { greeting: '안녕 {name}', close: '닫기', extra: '여분' },
    }
    const violations = findLocaleParityViolations('sample', bad)
    expect(violations).toHaveLength(3)
  })
})
