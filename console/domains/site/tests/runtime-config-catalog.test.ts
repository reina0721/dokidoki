import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUPPORTED_LOCALES } from '~/sdk'
import { beforeAll, describe, expect, it } from 'vitest'
import {
  RUNTIME_NAMESPACE_CATALOG,
  detectFieldUnit,
  loadRuntimeConfigCatalogLocale,
  resolveFieldTitle,
  resolveGroupLabel,
  resolveNamespaceSummary,
  resolveNamespaceTitle,
  resolveOwnerLabel,
} from '../utils/runtimeConfigCatalog.ts'

const testDir = path.dirname(fileURLToPath(import.meta.url))
const backendExtDir = path.resolve(testDir, '../../../../backend/extensions')

function walkGoFiles(dir: string): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...walkGoFiles(full))
    } else if (entry.name.endsWith('.go') && !entry.name.endsWith('_test.go')) {
      out.push(full)
    }
  }
  return out
}

describe('RuntimeConfig 5-Locale Catalog & Backend Schema Completeness Guard', () => {
  beforeAll(async () => {
    await Promise.all(SUPPORTED_LOCALES.map(loc => loadRuntimeConfigCatalogLocale(loc)))
  })

  it('covers 100% of backend runtimecfg SchemaSpec namespaces across all 5 supported locales', () => {
    const hasBackendExt = fs.existsSync(backendExtDir)
    const goFiles = walkGoFiles(backendExtDir)
    const discoveredNamespaces = new Set<string>(
      hasBackendExt ? [] : Object.keys(RUNTIME_NAMESPACE_CATALOG),
    )
    const discoveredOwners = new Set<string>()

    for (const file of goFiles) {
      const src = fs.readFileSync(file, 'utf8')
      if (!src.includes('SchemaSpec')) continue
      for (const m of src.matchAll(/Namespace\s*=\s*"([^"]+)"/g)) {
        if (m[1]) discoveredNamespaces.add(m[1])
      }
      for (const m of src.matchAll(/Namespace:\s*"([^"]+)"/g)) {
        if (m[1]) discoveredNamespaces.add(m[1])
      }
      for (const m of src.matchAll(/Owner(?:ID)?\s*=\s*"([^"]+)"/g)) {
        if (m[1]) discoveredOwners.add(m[1])
      }
      for (const m of src.matchAll(/Owner:\s*"([^"]+)"/g)) {
        if (m[1] && m[1] !== 'runtimeconfig') discoveredOwners.add(m[1])
      }
    }

    expect(discoveredNamespaces.size).toBeGreaterThanOrEqual(45)

    const missingNamespaces: string[] = []
    for (const ns of [...discoveredNamespaces].toSorted()) {
      if (!RUNTIME_NAMESPACE_CATALOG[ns]) {
        missingNamespaces.push(ns)
        continue
      }
      for (const loc of SUPPORTED_LOCALES) {
        const title = resolveNamespaceTitle(ns, loc)
        const summary = resolveNamespaceSummary(ns, loc)
        expect(title.length, `empty title for ${ns} in ${loc}`).toBeGreaterThan(1)
        expect(summary.length, `empty summary for ${ns} in ${loc}`).toBeGreaterThan(2)
        if (loc !== 'en') {
          expect(title, `${ns} fell back to raw technical namespace in ${loc}`).not.toBe(ns)
        }
      }
    }

    expect(missingNamespaces).toEqual([])

    for (const owner of [...discoveredOwners].toSorted()) {
      for (const loc of SUPPORTED_LOCALES) {
        const ownerLabel = resolveOwnerLabel(owner, loc)
        expect(ownerLabel).not.toBe(owner)
      }
    }
  })

  it('localizes field titles, group titles, and numeric units naturally across all 5 locales', () => {
    expect(resolveFieldTitle('analytics', { key: 'rollupIntervalMinutes', type: 'int' }, 'zh-Hans')).toBe('统计指标聚合周期')
    expect(resolveFieldTitle('analytics', { key: 'rollupIntervalMinutes', type: 'int' }, 'en')).toBe('Metrics Rollup Interval')
    expect(detectFieldUnit({ key: 'rollupIntervalMinutes', type: 'int' }, 'zh-Hans')).toBe('分钟')
    expect(detectFieldUnit({ key: 'moderationSlaTargetSeconds', type: 'int' }, 'en')).toBe('sec')
    expect(detectFieldUnit({ key: 'brandDealCommissionBps', type: 'int' }, 'zh-Hans')).toContain('bps')

    const composedZh = resolveFieldTitle('promotions', { key: 'brandDealCommissionBps', type: 'int' }, 'zh-Hans')
    expect(composedZh).not.toContain('brandDeal')
    expect(composedZh.length).toBeGreaterThan(2)

    expect(resolveGroupLabel('brand_deals', 'zh-Hans', '通用')).toBe('花火商单撮合与托管')
    expect(resolveGroupLabel('limits', 'en', 'General')).toBe('Limits')
  })
})
