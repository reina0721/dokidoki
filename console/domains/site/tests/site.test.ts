import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUPPORTED_LOCALES } from '~/sdk'
import { describe, expect, it } from 'vitest'
import { SITE_ADMIN_ROUTES } from '../types/site.ts'
import manifest from '../extension.manifest.ts'

const testDir = path.dirname(fileURLToPath(import.meta.url))
const domainRoot = path.resolve(testDir, '..')

function flattenKeys(
  obj: Record<string, unknown>,
  prefix = '',
  out: Record<string, string> = {},
): Record<string, string> {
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

describe('@dokidoki/domain-site manifest, contributions & 59-route coverage', () => {
  it('declares console host, capabilities, and audit_log entity route resolver', () => {
    expect(manifest.id).toBe('domain.site')
    expect(manifest.hosts).toContain('console')
    expect(manifest.providesCapabilities).toEqual([
      'site.runtimeconfig@1',
      'site.audit@1',
      'site.operations@1',
    ])

    const auditResolver = manifest.entityRoutes?.find(r => r.kind === 'audit_log')
    expect(auditResolver).toBeDefined()
    expect(auditResolver?.resolve({ kind: 'audit_log', id: 'aud_0190' })).toBe(
      '/site/audit-logs?id=aud_0190',
    )
    expect(auditResolver?.resolve({ kind: 'audit_log', id: 'a/b?c=1' })).toBe(
      '/site/audit-logs?id=a%2Fb%3Fc%3D1',
    )
    expect(auditResolver?.resolve({ kind: 'tag', tagId: 42 })).toBeNull()
  })

  it('registers all 7 console routes with accurate High-Sec nav marks, commands, and probe widget', async () => {
    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []
    const widgets = (await manifest.contributions?.widgets?.()) ?? []

    const navPaths = navs.map(n => n.to).toSorted()
    expect(navPaths).toEqual([
      '/site/audit-logs',
      '/site/feature-flags',
      '/site/operations',
      '/site/runtime-config',
      '/site/secrets',
      '/site/storage-topology',
      '/site/system-update',
    ])

    // High-Sec nav marks must cover audit-logs, system-update, and secrets
    const highSecNavs = navs.filter(n => n.permissions?.requiresHighSec).map(n => n.to).toSorted()
    expect(highSecNavs).toEqual([
      '/site/audit-logs',
      '/site/secrets',
      '/site/system-update',
    ])

    // Command palette entries mirror all 7 pages
    expect(cmds).toHaveLength(7)
    const highSecCmds = cmds.filter(c => c.permissions?.requiresHighSec).map(c => c.to).toSorted()
    expect(highSecCmds).toEqual([
      '/site/audit-logs',
      '/site/secrets',
      '/site/system-update',
    ])

    // Contributes live storage topology probe widget to overview.health.probes@1
    expect(widgets).toHaveLength(1)
    expect(widgets[0]?.slot).toBe('overview.health.probes@1')
    expect(widgets[0]?.id).toBe('site.health.topology')
  })

  it('declares and wires all 89 backend admin endpoints including all 36 High-Sec routes', () => {
    expect(SITE_ADMIN_ROUTES).toHaveLength(89)

    // Verify exact unique (method + path) count = 89
    const uniqueSignatures = new Set(SITE_ADMIN_ROUTES.map(r => `${r.method} ${r.path}`))
    expect(uniqueSignatures.size).toBe(89)

    // Verify exact 36 RequireBearerOnly High-Sec routes
    const highSecRoutes = SITE_ADMIN_ROUTES.filter(r => r.highSec)
    expect(highSecRoutes).toHaveLength(36)
    expect(highSecRoutes.map(r => `${r.method} ${r.path}`).toSorted()).toEqual([
      'DELETE /api/v1/admin/runtime-config/pools/{poolId}',
      'DELETE /api/v1/admin/runtime-config/stores/{storeId}',
      'DELETE /api/v1/admin/system-update/targets/{targetId}',
      'GET /api/v1/admin/audit-logs',
      'GET /api/v1/admin/runtime-config/explorer/collections',
      'GET /api/v1/admin/secrets/{resource}',
      'POST /api/v1/admin/audit-logs/export',
      'POST /api/v1/admin/contests/{contestId}/settle',
      'POST /api/v1/admin/runtime-config/backups',
      'POST /api/v1/admin/runtime-config/backups/{backupId}/restore',
      'POST /api/v1/admin/runtime-config/clones',
      'POST /api/v1/admin/runtime-config/control-store/migrate',
      'POST /api/v1/admin/runtime-config/explorer/query',
      'POST /api/v1/admin/runtime-config/keyring/rotate',
      'POST /api/v1/admin/runtime-config/migrations',
      'POST /api/v1/admin/runtime-config/migrations/{migrationId}/control',
      'POST /api/v1/admin/runtime-config/stores/probe',
      'POST /api/v1/admin/runtime-config/stores/{storeId}/cordon',
      'POST /api/v1/admin/runtime-config/{namespace}/rollback',
      'POST /api/v1/admin/system-update/apply',
      'POST /api/v1/admin/system-update/operations/{operationId}/cancel',
      'POST /api/v1/admin/system-update/source/verify',
      'POST /api/v1/admin/system-update/stage',
      'POST /api/v1/admin/system/hotcache',
      'POST /api/v1/admin/system/job-schedules/{scheduleId}/trigger',
      'POST /api/v1/admin/system/jobs/{jobId}/cancel',
      'POST /api/v1/admin/system/jobs/{jobId}/retry',
      'POST /api/v1/admin/system/maintenance',
      'POST /api/v1/admin/system/outbox/replay',
      'PUT /api/v1/admin/runtime-config/backups/policy',
      'PUT /api/v1/admin/runtime-config/bindings',
      'PUT /api/v1/admin/runtime-config/pools/{poolId}',
      'PUT /api/v1/admin/runtime-config/stores/{storeId}',
      'PUT /api/v1/admin/runtime-config/{namespace}',
      'PUT /api/v1/admin/system-update/source',
      'PUT /api/v1/admin/system-update/targets/{targetId}',
    ])

    // Verify every single route path pattern is actually wired in useSiteApi.ts
    const apiSource = fs.readFileSync(
      path.join(domainRoot, 'composables', 'useSiteApi.ts'),
      'utf8',
    )

    for (const route of SITE_ADMIN_ROUTES) {
      // Convert OpenAPI path placeholders `{foo}` into regex matching `${enc(...)}` in template strings
      const escaped = route.path
        .replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
        .replace(/\\\{[a-zA-Z0-9_]+\\\}/g, '\\$\\{enc\\([^)]+\\)\\}')
      expect(
        new RegExp(escaped).test(apiSource),
        `Expected useSiteApi.ts to wire ${route.method} ${route.path}`,
      ).toBe(true)
    }

    // Verify verified SHA-256 stream export is wired on audit-logs export
    expect(apiSource).toContain("downloadVerifiedStream('/api/v1/admin/audit-logs/export'")
    expect(apiSource).toContain('await requireHighSec()')

    // Verify all 7 page files exist on disk
    const pages = new Set(SITE_ADMIN_ROUTES.map(r => r.page))
    for (const pagePath of pages) {
      const filePath = path.join(domainRoot, 'pages', `${pagePath.slice(1)}.vue`)
      expect(fs.existsSync(filePath), `Missing page file for ${pagePath}`).toBe(true)
    }
  })

  it('maintains 100% key and placeholder parity across all 5 locales and covers all referenced i18n keys', () => {
    const enMap = flattenKeys(
      JSON.parse(fs.readFileSync(path.join(domainRoot, 'locales', 'en.json'), 'utf8')) as Record<
        string,
        unknown
      >,
    )
    const enKeys = Object.keys(enMap).toSorted()
    expect(enKeys.length).toBeGreaterThan(200)
    expect(enKeys.every(k => k.startsWith('site.'))).toBe(true)

    for (const locale of SUPPORTED_LOCALES) {
      const locMap = flattenKeys(
        JSON.parse(
          fs.readFileSync(path.join(domainRoot, 'locales', `${locale}.json`), 'utf8'),
        ) as Record<string, unknown>,
      )
      expect(Object.keys(locMap).toSorted()).toEqual(enKeys)
      for (const key of enKeys) {
        expect(extractPlaceholders(locMap[key]!)).toEqual(extractPlaceholders(enMap[key]!))
      }
    }

    // Verify every t('site....') call across app/ and contributions/ resolves to a defined en.json key
    const missingKeys: string[] = []
    const scanDirs = ['pages', 'components', 'composables', 'api', 'types', 'utils', 'contributions'].map(d => path.join(domainRoot, d)).filter(d => fs.existsSync(d))
    const walk = (dir: string): string[] => {
      const out: string[] = []
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) out.push(...walk(full))
        else if (entry.name.endsWith('.vue') || entry.name.endsWith('.ts')) out.push(full)
      }
      return out
    }

    for (const dir of scanDirs) {
      for (const file of walk(dir)) {
        const src = fs.readFileSync(file, 'utf8')
        for (const match of src.matchAll(/(?:t\(|labelKey:\s*|titleKey:\s*|subtitleKey:\s*|descKey:\s*)'(site\.[a-zA-Z0-9._-]+)'/g)) {
          const key = match[1]
          if (key && !(key in enMap)) {
            missingKeys.push(`${path.relative(domainRoot, file)}: ${key}`)
          }
        }
      }
    }
    expect(missingKeys).toEqual([])
  })

  it('wires :impact-summary on runtime-config rollback dialog and unified dokidoki-ops CLI runbook commands', () => {
    const runtimeConfigVue = fs.readFileSync(
      path.join(domainRoot, 'pages', 'site', 'runtime-config.vue'),
      'utf8',
    )
    expect(runtimeConfigVue).toContain(':impact-summary="')
    expect(runtimeConfigVue).not.toMatch(/\s:impact="/)
    expect(runtimeConfigVue).toContain('rawJsonError')

    const cliRunbookVue = fs.readFileSync(
      path.join(domainRoot, 'components', 'SiteOpsCliRunbookTab.vue'),
      'utf8',
    )
    expect(cliRunbookVue).toContain('./tools/go --fast run ./cmd/dokidoki-ops account')
    expect(cliRunbookVue).toContain('./tools/go --fast run ./cmd/dokidoki-ops search-index')
    expect(cliRunbookVue).toContain('./tools/go --fast run ./cmd/dokidoki-ops mail-delivery')
    expect(cliRunbookVue).not.toContain('./cmd/account-ops')
    expect(cliRunbookVue).not.toContain('./cmd/video-index-ops')
    expect(cliRunbookVue).not.toContain('./cmd/mail-delivery-ops')
  })
})
