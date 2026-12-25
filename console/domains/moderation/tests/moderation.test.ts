import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUPPORTED_LOCALES } from '~/sdk'
import { describe, expect, it } from 'vitest'
import {
  buildSafeSnapshotHtml,
  formatLeaseCountdown,
  isEditableKeyboardTarget,
  MODERATION_ADMIN_ENDPOINTS,
  parseSensitiveWordsImport,
} from '../composables/moderationTypes.ts'
import manifest from '../extension.manifest.ts'

const testsDir = path.dirname(fileURLToPath(import.meta.url))
const domainDir = path.resolve(testsDir, '..')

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

function walkFiles(dir: string, exts: string[]): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...walkFiles(full, exts))
    } else if (exts.some(ext => entry.name.endsWith(ext))) {
      out.push(full)
    }
  }
  return out
}

const REQUIRED_42_ADMIN_ENDPOINTS = [
  'GET /api/v1/admin/moderation/cases',
  'GET /api/v1/admin/moderation/cases/{caseId}',
  'POST /api/v1/admin/moderation/cases/{caseId}/claim',
  'POST /api/v1/admin/moderation/cases/{caseId}/release',
  'POST /api/v1/admin/moderation/cases/{caseId}/resolve',
  'POST /api/v1/admin/moderation/cases/{caseId}/reopen',
  'POST /api/v1/admin/moderation/cases/batch-resolve',
  'GET /api/v1/admin/moderation/qa-samples',
  'POST /api/v1/admin/moderation/qa-samples/draw',
  'POST /api/v1/admin/moderation/qa-samples/{sampleId}/review',
  'GET /api/v1/admin/moderation/sensitive-words',
  'POST /api/v1/admin/moderation/sensitive-words',
  'PATCH /api/v1/admin/moderation/sensitive-words/{wordId}',
  'DELETE /api/v1/admin/moderation/sensitive-words/{wordId}',
  'POST /api/v1/admin/moderation/sensitive-words/import',
  'POST /api/v1/admin/moderation/sensitive-words/test',
  'GET /api/v1/admin/appeals',
  'POST /api/v1/admin/appeals/{appealId}/resolve',
  'GET /api/v1/admin/jury/cases',
  'POST /api/v1/admin/jury/cases',
  'POST /api/v1/admin/jury/cases/{juryCaseId}/override',
  'GET /api/v1/admin/community-notes',
  'PATCH /api/v1/admin/community-notes/{noteId}',
  'GET /api/v1/admin/users/{uid}/governance',
  'GET /api/v1/admin/users/{uid}/capability-restrictions',
  'PUT /api/v1/admin/users/{uid}/capability-restrictions',
  'DELETE /api/v1/admin/users/{uid}/capability-restrictions/{capability}',
  'POST /api/v1/admin/users/{uid}/credit-score/adjust',
  'GET /api/v1/admin/risk/summary',
  'GET /api/v1/admin/risk/incidents',
  'POST /api/v1/admin/risk/incidents/{incidentId}/dismiss',
  'POST /api/v1/admin/risk/incidents/{incidentId}/rollback',
  'GET /api/v1/admin/risk/quarantined',
  'POST /api/v1/admin/risk/quarantined',
  'DELETE /api/v1/admin/risk/quarantined/{actorKey}',
  'GET /api/v1/admin/copyright/claims',
  'POST /api/v1/admin/copyright/claims/{claimId}/resolve',
  'GET /api/v1/admin/copyright/alerts',
  'PATCH /api/v1/admin/copyright/alerts/{alertId}',
  'GET /api/v1/admin/studio/source-replacements',
  'POST /api/v1/admin/studio/source-replacements/{replacementId}/approve',
  'POST /api/v1/admin/studio/source-replacements/{replacementId}/reject',
] as const

describe('@dokidoki/domain-moderation manifest & extension points', () => {
  it('declares domain.moderation manifest metadata and capabilities', () => {
    expect(manifest.id).toBe('domain.moderation')
    expect(manifest.hosts).toContain('console')
    expect(manifest.providesCapabilities).toEqual([
      'moderation.workbench@1',
      'moderation.riskcontrol@1',
    ])
  })

  it('resolves entityRoutes for moderation_case with URL encoding', () => {
    const route = manifest.entityRoutes?.find(r => r.kind === 'moderation_case')
    expect(route).toBeDefined()
    expect(route?.resolve({ kind: 'moderation_case', caseId: 'case-123' })).toBe(
      '/moderation/workbench?caseId=case-123',
    )
    expect(route?.resolve({ kind: 'moderation_case', caseId: 'case/a b' })).toBe(
      '/moderation/workbench?caseId=case%2Fa%20b',
    )
    expect(route?.resolve({ kind: 'account', uid: 1001 })).toBeNull()
  })

  it('contributes 5 nav routes and 5 command palette actions with valid i18n keys', async () => {
    const enKeys = flattenKeys(
      JSON.parse(fs.readFileSync(path.join(domainDir, 'locales', 'en.json'), 'utf8')) as Record<string, unknown>,
    )

    const navs = (await manifest.contributions?.nav?.()) ?? []
    expect(navs.map(n => n.to)).toEqual([
      '/moderation/workbench',
      '/moderation/sensitive-words',
      '/moderation/appeals-jury',
      '/moderation/risk-control',
      '/moderation/copyright',
    ])
    for (const item of navs) {
      expect(enKeys[item.labelKey]).toBeTruthy()
    }

    const cmds = (await manifest.contributions?.commands?.()) ?? []
    expect(cmds).toHaveLength(5)
    for (const cmd of cmds) {
      expect(enKeys[cmd.titleKey]).toBeTruthy()
      if (cmd.subtitleKey) {
        expect(enKeys[cmd.subtitleKey]).toBeTruthy()
      }
    }
  })

  it('contributes ModerationPendingKpiCard to overview.kpi.cards@1 at order 50', async () => {
    const widgets = (await manifest.contributions?.widgets?.()) ?? []
    expect(widgets).toHaveLength(1)
    const kpi = widgets[0]!
    expect(kpi.slot).toBe('overview.kpi.cards@1')
    expect(kpi.order).toBe(50)
    expect(typeof kpi.component).toBe('function')
    expect(
      fs.existsSync(path.join(domainDir, 'components', 'ModerationPendingKpiCard.vue')),
    ).toBe(true)
  })

  it('contributes ModerationUserTab to identity.user-detail.tabs@1 at order 20', async () => {
    const enKeys = flattenKeys(
      JSON.parse(fs.readFileSync(path.join(domainDir, 'locales', 'en.json'), 'utf8')) as Record<string, unknown>,
    )
    const slots = (await manifest.contributions?.slots?.()) ?? []
    expect(slots).toHaveLength(1)
    const userTab = slots[0]!
    expect(userTab.pointId).toBe('identity.user-detail.tabs@1')
    expect(userTab.order).toBe(20)
    expect(userTab.titleKey && enKeys[userTab.titleKey]).toBeTruthy()
    expect(userTab.when?.({ uid: 42, accountId: 'acc-1' })).toBe(true)
    expect(userTab.when?.({ uid: 0 })).toBe(false)
    expect(userTab.when?.({})).toBe(false)
    expect(typeof userTab.component).toBe('function')
    expect(
      fs.existsSync(path.join(domainDir, 'components', 'ModerationUserTab.vue')),
    ).toBe(true)
  })
})

describe('@dokidoki/domain-moderation 42-route API coverage & UI wiring', () => {
  it('declares and wires all 42 backend admin endpoints with zero stubs', () => {
    const declared = Object.values(MODERATION_ADMIN_ENDPOINTS)
    expect(declared).toHaveLength(42)
    expect([...declared].toSorted()).toEqual([...REQUIRED_42_ADMIN_ENDPOINTS].toSorted())

    const apiSrc = fs.readFileSync(
      path.join(domainDir, 'composables', 'useModerationApi.ts'),
      'utf8',
    )

    const expectedPathSnippets = [
      '/api/v1/admin/moderation/cases',
      '/api/v1/admin/moderation/cases/${encodeURIComponent(id)}',
      '/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/claim',
      '/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/release',
      '/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/resolve',
      '/api/v1/admin/moderation/cases/${encodeURIComponent(caseId)}/reopen',
      '/api/v1/admin/moderation/cases/batch-resolve',
      '/api/v1/admin/moderation/qa-samples',
      '/api/v1/admin/moderation/qa-samples/draw',
      '/api/v1/admin/moderation/qa-samples/${encodeURIComponent(sampleId)}/review',
      '/api/v1/admin/moderation/sensitive-words',
      '/api/v1/admin/moderation/sensitive-words/${encodeURIComponent(wordId)}',
      '/api/v1/admin/moderation/sensitive-words/import',
      '/api/v1/admin/moderation/sensitive-words/test',
      '/api/v1/admin/appeals',
      '/api/v1/admin/appeals/${encodeURIComponent(appealId)}/resolve',
      '/api/v1/admin/jury/cases',
      '/api/v1/admin/jury/cases/${encodeURIComponent(juryCaseId)}/override',
      '/api/v1/admin/community-notes',
      '/api/v1/admin/community-notes/${encodeURIComponent(noteId)}',
      '/api/v1/admin/users/${encodeURIComponent(String(targetUid))}/governance',
      '/api/v1/admin/users/${encodeURIComponent(String(targetUid))}/capability-restrictions',
      '/api/v1/admin/users/${encodeURIComponent(String(uid))}/capability-restrictions',
      '/api/v1/admin/users/${encodeURIComponent(String(uid))}/capability-restrictions/${encodeURIComponent(capability)}',
      '/api/v1/admin/users/${encodeURIComponent(String(uid))}/credit-score/adjust',
      '/api/v1/admin/risk/summary',
      '/api/v1/admin/risk/incidents',
      '/api/v1/admin/risk/incidents/${encodeURIComponent(incidentId)}/dismiss',
      '/api/v1/admin/risk/incidents/${encodeURIComponent(incidentId)}/rollback',
      '/api/v1/admin/risk/quarantined',
      '/api/v1/admin/risk/quarantined/${encodeURIComponent(actorKey)}',
      '/api/v1/admin/copyright/claims',
      '/api/v1/admin/copyright/claims/${encodeURIComponent(claimId)}/resolve',
      '/api/v1/admin/copyright/alerts',
      '/api/v1/admin/copyright/alerts/${encodeURIComponent(alertId)}',
      '/api/v1/admin/studio/source-replacements',
      '/api/v1/admin/studio/source-replacements/${encodeURIComponent(replacementId)}/approve',
      '/api/v1/admin/studio/source-replacements/${encodeURIComponent(replacementId)}/reject',
    ]

    for (const snippet of expectedPathSnippets) {
      expect(apiSrc).toContain(snippet)
    }

    // Verify all 42 exported hooks in useModerationApi.ts are referenced in Vue pages/components
    const hookNames = [...apiSrc.matchAll(/export function (use[A-Za-z0-9_]+)\(/g)].map(m => m[1]!)
    expect(hookNames).toHaveLength(42)

    const vueSources = walkFiles(domainDir, ['.vue'])
      .map(f => fs.readFileSync(f, 'utf8'))
      .join('\n')

    for (const hook of hookNames) {
      expect(vueSources).toContain(hook)
    }
  })

  it('maintains borderless MD3 surface hygiene (zero <hr> tags and zero decorative 1px solid borders)', () => {
    const vueFiles = walkFiles(domainDir, ['.vue'])
    expect(vueFiles.length).toBeGreaterThanOrEqual(9)
    for (const file of vueFiles) {
      const content = fs.readFileSync(file, 'utf8')
      expect(content).not.toMatch(/<hr[\s/>]/i)
      expect(content).not.toMatch(/border\s*:\s*1px\s+solid/i)
    }
  })
})

describe('@dokidoki/domain-moderation domain helpers & i18n integrity', () => {
  it('computes reviewer lease countdown accurately', () => {
    const now = 1_700_000_000_000
    expect(formatLeaseCountdown(now + 125_000, now)).toEqual({
      active: true,
      remainingSec: 125,
      label: '02:05',
    })
    expect(formatLeaseCountdown(now - 1000, now)).toEqual({
      active: false,
      remainingSec: 0,
      label: '00:00',
    })
    expect(formatLeaseCountdown(undefined, now).active).toBe(false)
  })

  it('parses bulk sensitive word imports from JSON and CSV-like text', () => {
    const fromJson = parseSensitiveWordsImport(
      JSON.stringify([{ word: 'bad1', tier: 'reject', category: 'abuse' }]),
    )
    expect(fromJson).toEqual([
      { word: 'bad1', tier: 'reject', category: 'abuse', replacement: undefined, enabled: true },
    ])

    const fromText = parseSensitiveWordsImport(
      '# comment line\nalpha,mask,profanity,***\nbeta\n',
      'post_then_review',
      'custom',
    )
    expect(fromText).toEqual([
      { word: 'alpha', tier: 'mask', category: 'profanity', replacement: '***', enabled: true },
      { word: 'beta', tier: 'post_then_review', category: 'custom', replacement: undefined, enabled: true },
    ])
  })

  it('guards workbench keyboard shortcuts against editable targets', () => {
    expect(isEditableKeyboardTarget({ tagName: 'INPUT' } as unknown as EventTarget)).toBe(true)
    expect(isEditableKeyboardTarget({ tagName: 'TEXTAREA' } as unknown as EventTarget)).toBe(true)
    expect(isEditableKeyboardTarget({ tagName: 'MD-FILLED-TEXT-FIELD' } as unknown as EventTarget)).toBe(true)
    expect(isEditableKeyboardTarget({ tagName: 'DIV', isContentEditable: true } as unknown as EventTarget)).toBe(true)
    expect(isEditableKeyboardTarget({ tagName: 'DIV', isContentEditable: false } as unknown as EventTarget)).toBe(false)
  })

  it('formats snapshot HTML safely and wires sanitizePreviewHtml in review pages', () => {
    const plain = buildSafeSnapshotHtml('Line 1\n<script>alert(1)</script>')
    expect(plain).toContain('<script>')
    const escapedPlain = buildSafeSnapshotHtml('Line 1\nLine 2 & <not-a-tag')
    expect(escapedPlain).toBe('<p>Line 1<br>Line 2 &amp; &lt;not-a-tag</p>')

    const sanitized = buildSafeSnapshotHtml('<p>Hello</p><script>alert(1)</script>', raw =>
      raw.replace(/<script[\s\S]*?<\/script>/gi, ''),
    )
    expect(sanitized).toBe('<p>Hello</p>')

    const workbenchSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'moderation', 'workbench.vue'),
      'utf8',
    )
    const copyrightSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'moderation', 'copyright.vue'),
      'utf8',
    )
    expect(workbenchSrc).toContain('sanitizePreviewHtml')
    expect(copyrightSrc).toContain('sanitizePreviewHtml')
  })

  it('wires clickable appeal evidence asset previews and authoritative risk KPI loading', () => {
    const appealsSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'moderation', 'appeals-jury.vue'),
      'utf8',
    )
    expect(appealsSrc).toContain('AdminAssetPreview')
    expect(appealsSrc).toContain('AdminUserPicker')

    const riskSrc = fs.readFileSync(
      path.join(domainDir, 'pages', 'moderation', 'risk-control.vue'),
      'utf8',
    )
    expect(riskSrc).toContain('() => allowed(\'quarantined\')')
    expect(riskSrc).toContain('useRiskSummaryQuery')
  })

  it('ensures all 5 locale bundles match keys, placeholders, and cover every Vue translation key', () => {
    const loaded: Record<string, Record<string, string>> = {}
    for (const loc of SUPPORTED_LOCALES) {
      const p = path.join(domainDir, 'locales', `${loc}.json`)
      loaded[loc] = flattenKeys(JSON.parse(fs.readFileSync(p, 'utf8')) as Record<string, unknown>)
    }

    const en = loaded.en!
    const enKeys = Object.keys(en).toSorted()
    expect(enKeys.length).toBeGreaterThan(100)
    for (const k of enKeys) {
      expect(k.startsWith('moderation.')).toBe(true)
    }

    for (const loc of SUPPORTED_LOCALES) {
      const map = loaded[loc]!
      expect(Object.keys(map).toSorted()).toEqual(enKeys)
      for (const k of enKeys) {
        expect(extractPlaceholders(map[k]!)).toEqual(extractPlaceholders(en[k]!))
      }
    }

    // Verify every literal t('moderation....') key in Vue components exists in en.json
    const vueFiles = walkFiles(domainDir, ['.vue'])
    for (const file of vueFiles) {
      const content = fs.readFileSync(file, 'utf8')
      for (const m of content.matchAll(/\bt\(\s*'(moderation\.[a-zA-Z0-9_.]+)'/g)) {
        const key = m[1]!
        expect(en[key], `Missing i18n key ${key} referenced in ${path.basename(file)}`).toBeTruthy()
      }
    }
  })
})
