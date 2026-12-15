import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUPPORTED_LOCALES } from '~/sdk'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

function flattenKeys(obj: Record<string, unknown>, prefix = '', out: Record<string, string> = {}): Record<string, string> {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') {
      out[key] = v
    } else if (v && typeof v === 'object' && !Array.isArray(v)) {
      flattenKeys(v as Record<string, unknown>, key, out)
    }
  }
  return out
}

function extractPlaceholders(str: string): string[] {
  const found = new Set<string>()
  for (const m of str.matchAll(/\{([a-zA-Z0-9_]+)\}/g)) {
    if (m[1]) found.add(m[1])
  }
  return [...found].toSorted()
}

describe('Arch Guard 05: Five-locale i18n key parity, placeholder parity & namespace isolation', () => {
  it('verifies every platform/* and domains/* locales/ directory has identical keys and placeholders across all 5 locales', () => {
    const layerGroups = ['platform', 'domains']
    const violations: string[] = []

    for (const group of layerGroups) {
      const groupDir = path.join(consoleDir, group)
      if (!fs.existsSync(groupDir)) continue
      for (const entry of fs.readdirSync(groupDir, { withFileTypes: true })) {
        if (!entry.isDirectory()) continue
        const localesDir = path.join(groupDir, entry.name, 'locales')
        if (!fs.existsSync(localesDir)) {
          violations.push(`${group}/${entry.name}: missing locales/ directory`)
          continue
        }

        const loaded: Record<string, Record<string, string>> = {}
        for (const loc of SUPPORTED_LOCALES) {
          const filePath = path.join(localesDir, `${loc}.json`)
          if (!fs.existsSync(filePath)) {
            violations.push(`${group}/${entry.name}/locales/${loc}.json: missing`)
            continue
          }
          const raw = JSON.parse(fs.readFileSync(filePath, 'utf8')) as Record<string, unknown>
          loaded[loc] = flattenKeys(raw)
        }

        const base = loaded.en
        if (!base) continue
        const baseKeys = Object.keys(base).toSorted()

        for (const key of baseKeys) {
          if (!key.startsWith(`${entry.name}.`)) {
            violations.push(`${group}/${entry.name}: key "${key}" must be prefixed with "${entry.name}."`)
          }
        }

        for (const loc of SUPPORTED_LOCALES) {
          if (loc === 'en' || !loaded[loc]) continue
          const locMap = loaded[loc]!
          const locKeys = Object.keys(locMap).toSorted()
          if (JSON.stringify(locKeys) !== JSON.stringify(baseKeys)) {
            const missing = baseKeys.filter(k => !(k in locMap))
            const extra = locKeys.filter(k => !(k in base))
            violations.push(
              `${group}/${entry.name}/locales/${loc}.json parity drift: missing=[${missing.join(',')}], extra=[${extra.join(',')}]`,
            )
            continue
          }
          for (const key of baseKeys) {
            const pBase = extractPlaceholders(base[key]!)
            const pLoc = extractPlaceholders(locMap[key]!)
            if (JSON.stringify(pBase) !== JSON.stringify(pLoc)) {
              violations.push(
                `${group}/${entry.name}/locales/${loc}.json key "${key}" placeholders mismatch: expected [${pBase.join(',')}], got [${pLoc.join(',')}]`,
              )
            }
          }
        }
      }
    }

    expect(violations).toEqual([])
  })
})
