import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')
const uiSrcDir = path.join(frontendDir, 'packages', 'ui', 'src')
const appsDir = path.join(frontendDir, 'apps')
const layersDir = path.join(frontendDir, 'layers')

function walkFiles(dir: string, exts: readonly string[]): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (
      entry.name === 'node_modules'
      || entry.name === 'dist'
      || entry.name === '.nuxt'
      || entry.name === '.output'
    ) {
      continue
    }
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...walkFiles(full, exts))
    } else if (exts.some(ext => entry.name.endsWith(ext))) {
      out.push(full)
    }
  }
  return out
}

function extractTemplateBlocks(source: string): string[] {
  const idx = source.indexOf('<template')
  const lastIdx = source.lastIndexOf('</template>')
  if (idx === -1 || lastIdx === -1 || lastIdx <= idx) return []
  return [source.slice(idx, lastIdx + '</template>'.length)]
}

export function detectUngovernedUiFontSizes(relPath: string, source: string): string[] {
  if (relPath.replaceAll('\\', '/').endsWith('tokens/scales.css')) return []
  const styleBlocks: string[] = []
  if (relPath.endsWith('.vue')) {
    const re = /<style\b[^>]*>([\s\S]*?)<\/style>/gi
    let m: RegExpExecArray | null
    while ((m = re.exec(source)) !== null) {
      styleBlocks.push(m[1] ?? '')
    }
  } else {
    styleBlocks.push(source)
  }

  const violations: string[] = []
  const rawPxFontSizeRe = /font-size\s*:\s*\d+(?:\.\d+)?px\b/g
  for (const block of styleBlocks) {
    let match: RegExpExecArray | null
    while ((match = rawPxFontSizeRe.exec(block)) !== null) {
      violations.push(
        `${relPath}: ungoverned raw pixel typography "${match[0]}" (consume --dk-text-* token from tokens/scales.css)`,
      )
    }
  }
  return violations
}

export function detectWildSemanticMarkupInConsumer(relPath: string, source: string): string[] {
  const violations: string[] = []
  const forbiddenTagRe = /<(table|fieldset|hr|kbd)\b[\s/>]/gi
  for (const tpl of extractTemplateBlocks(source)) {
    let m: RegExpExecArray | null
    while ((m = forbiddenTagRe.exec(tpl)) !== null) {
      violations.push(
        `${relPath}: wild <${m[1]}> in consumer template (consume DkSimpleTable, DkDataTable, DkSegmentedControl, DkDivider, or DkKbd from @dokidoki/ui)`,
      )
    }
  }
  return violations
}

export function detectMultiStripeProgressViolation(relPath: string, source: string): string[] {
  const violations: string[] = []
  const directBarRe = /<DkLinearProgress\b/g
  for (const tpl of extractTemplateBlocks(source)) {
    if (directBarRe.test(tpl)) {
      violations.push(
        `${relPath}: direct <DkLinearProgress> in metric card or domain view violates single-locus async feedback (use DkAsyncBoundary, DkRefreshVeil, or DkDataTable)`,
      )
    }
  }
  return violations
}

export function detectRawEnumBadgeInterpolation(relPath: string, source: string): string[] {
  const violations: string[] = []
  const rawBadgeEnumRe = /<DkBadge\b[^>]*>\s*\{\{\s*[a-zA-Z_$][\w$]*\.(?:status|state|severity|decision|verdict|reloadMode|valueType)\s*\}\}\s*<\/DkBadge>/g
  for (const tpl of extractTemplateBlocks(source)) {
    let m: RegExpExecArray | null
    while ((m = rawBadgeEnumRe.exec(tpl)) !== null) {
      violations.push(
        `${relPath}: raw backend enum interpolation inside <DkBadge> "${m[0].trim()}" (localize via te(...) or domain i18n key)`,
      )
    }
  }
  return violations
}

describe('Arch Guard 09: 10-Layer Design System completeness, DIY skeleton kit & single-locus async discipline', () => {
  it('verifies all 10 Design System layers and composable DIY skeleton primitives are exported from @dokidoki/ui', () => {
    const requiredLayerDirs = [
      'tokens',
      'typography',
      'layout',
      'motion',
      'motion-ripple',
      'skeleton',
      'feedback',
      'components',
      'overlays-adapter',
    ]
    for (const dir of requiredLayerDirs) {
      expect(fs.existsSync(path.join(uiSrcDir, dir)), `missing packages/ui/src/${dir}`).toBe(true)
    }

    const indexSource = fs.readFileSync(path.join(uiSrcDir, 'index.ts'), 'utf8')
    const requiredExports = [
      // L1 Tokens & Multi-Dimensional Preferences
      'generateMd3Tokens',
      'applyVisualSettingsToDocument',
      'applyWorkbenchPreferencesToDocument',
      'updateWorkbenchPreferences',
      'resetWorkbenchPreferences',
      'subscribeWorkbenchPreferences',
      'DkLocaleProvider',
      'useUiPreferences',
      // L2 Typography, Prose & Copyable
      'DkText',
      'DkCellMeta',
      'DkKeyValue',
      'DkCodeBlock',
      'DkKbd',
      'DkCopyable',
      'DkProse',
      // L3 Spatial Layout & Queue Rhythm
      'DkStack',
      'DkGrid',
      'DkSection',
      'DkDivider',
      'DkQueueItem',
      'DkMasterDetailLayout',
      'DkSettingGroup',
      'DkSettingRow',
      'DkStickyActionBar',
      'DkWorkPage',
      'DkSplitReviewPane',
      // L4 Bidirectional Motion & Refresh Veil
      'vRipple',
      'isRippleMuted',
      'useAsyncVisualState',
      'DkStageTransition',
      'DkStateTransition',
      'DkRefreshVeil',
      'DkAnimatedList',
      'DkCollapse',
      'DkRouteProgress',
      // L5 Composable DIY Skeleton Bones & Structural Blueprints
      'DkSkeletonGroup',
      'DkSkeletonBone',
      'DkSkeletonAvatar',
      'DkSkeletonText',
      'DkSkeletonControl',
      'DkSkeletonCell',
      'DkSkeletonStatGrid',
      'DkSkeletonChart',
      'DkSkeletonTable',
      'DkSkeletonForm',
      'DkSkeletonKeyValue',
      'DkSkeletonSplitView',
      'DkSkeleton',
      // L6 Single-Locus Async Boundaries & Feedback
      'DkAsyncBoundary',
      'DkLinearProgress',
      'DkBanner',
      'DkSpinner',
      'DkToastHost',
      // L7 Form, Segmented & Option Card Controls
      'DkButton',
      'DkSegmentedControl',
      'DkOptionCard',
      // L8 Wayfinding, Wizard Steppers & Pagination
      'DkTabs',
      'DkStepper',
      'DkBreadcrumbs',
      'DkPagination',
      // L9 Virtual Tables, Matrix SimpleTable & Visualization
      'DkDataTable',
      'DkSimpleTable',
      'DkStatCard',
      'DkMeter',
      'DkAvatar',
      'DkActorBadge',
      // L10 Overlays
      'DkDialog',
      'DkDrawer',
      'DkTooltip',
    ]
    for (const symbol of requiredExports) {
      expect(indexSource, `@dokidoki/ui missing export ${symbol}`).toMatch(new RegExp(`\\b${symbol}\\b`))
    }
  })

  it('enforces semantic --dk-text-* scale tokens across all @dokidoki/ui styles (with red-light negative control)', () => {
    expect(
      detectUngovernedUiFontSizes(
        'packages/ui/src/components/Sample.vue',
        '<template><span /></template><style scoped>.x { font-size: 13.5px; }</style>',
      ),
    ).toHaveLength(1)
    expect(
      detectUngovernedUiFontSizes(
        'packages/ui/src/components/Sample.vue',
        '<template><span /></template><style scoped>.x { font-size: var(--dk-text-base); }</style>',
      ),
    ).toEqual([])
    expect(
      detectUngovernedUiFontSizes(
        'packages/ui/src/tokens/scales.css',
        ':root { --dk-text-body: 13px; }',
      ),
    ).toEqual([])

    const violations: string[] = []
    for (const file of walkFiles(uiSrcDir, ['.vue', '.css'])) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectUngovernedUiFontSizes(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })

  it('forbids wild <table>, <fieldset>, <hr>, and <kbd> markup in apps/ and layers/ (with red-light negative control)', () => {
    expect(
      detectWildSemanticMarkupInConsumer(
        'layers/domains/sample/Page.vue',
        '<template><div><table><tr><td>1</td></tr></table><fieldset /><hr /><kbd>K</kbd></div></template>',
      ),
    ).toHaveLength(4)
    expect(
      detectWildSemanticMarkupInConsumer(
        'layers/domains/sample/Page.vue',
        '<template><DkSimpleTable><tbody><tr><td>1</td></tr></tbody></DkSimpleTable><DkKbd>K</DkKbd></template>',
      ),
    ).toEqual([])

    const violations: string[] = []
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkFiles(layersDir, ['.vue'])]) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectWildSemanticMarkupInConsumer(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })

  it('enforces single-locus async feedback (zero rogue DkLinearProgress in DkStatCard or consumer views, with red-light negative control)', () => {
    expect(
      detectMultiStripeProgressViolation(
        'packages/ui/src/components/DkStatCard.vue',
        '<template><section><DkLinearProgress :active="refreshing" attached="top" /></section></template>',
      ),
    ).toHaveLength(1)
    expect(
      detectMultiStripeProgressViolation(
        'layers/domains/overview/analytics.vue',
        '<template><DkAsyncBoundary :loading="fetching"><div /></DkAsyncBoundary></template>',
      ),
    ).toEqual([])

    const statCardPath = path.join(uiSrcDir, 'components', 'DkStatCard.vue')
    const violations: string[] = [
      ...detectMultiStripeProgressViolation(
        'packages/ui/src/components/DkStatCard.vue',
        fs.readFileSync(statCardPath, 'utf8'),
      ),
    ]
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkFiles(layersDir, ['.vue'])]) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectMultiStripeProgressViolation(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })

  it('keeps dynamic Design System CSS variables and root attributes synchronized across scales.css, transitions.css, boot-script.ts, and palette.ts', () => {
    const scalesCss = fs.readFileSync(path.join(uiSrcDir, 'tokens', 'scales.css'), 'utf8')
    const transitionsCss = fs.readFileSync(path.join(uiSrcDir, 'motion', 'transitions.css'), 'utf8')
    const bootScript = fs.readFileSync(path.join(uiSrcDir, 'tokens', 'boot-script.ts'), 'utf8')
    const paletteTs = fs.readFileSync(path.join(uiSrcDir, 'tokens', 'palette.ts'), 'utf8')

    for (const token of ['--dk-font-scale', '--dk-motion-scale', '--dk-radius-scale']) {
      expect(scalesCss).toContain(token)
    }
    for (const radius of ['sharp', 'subtle', 'default', 'soft']) {
      expect(scalesCss).toContain(`data-radius='${radius}'`)
    }
    for (const density of ['comfortable', 'spacious']) {
      expect(scalesCss).toContain(`data-density='${density}'`)
    }
    for (const preset of ['fade', 'scale', 'none']) {
      expect(transitionsCss).toContain(`data-page-transition='${preset}'`)
    }
    for (const bootField of ['dataset.radius', 'dataset.pageTransition', 'dataset.ripple', '--dk-font-scale', '--dk-motion-scale']) {
      expect(bootScript).toContain(bootField)
      expect(paletteTs).toContain(bootField)
    }
  })

  it('enforces unified /settings/[section] workspace, sticky split-pane rails, and zero raw enum badges (with red-light negative control)', () => {
    const shellDir = path.join(layersDir, 'platform', 'shell', 'app')
    expect(fs.existsSync(path.join(shellDir, 'pages', 'settings', '[section].vue'))).toBe(true)
    expect(fs.existsSync(path.join(shellDir, 'components', 'AppearanceSettings.vue'))).toBe(false)
    expect(fs.existsSync(path.join(shellDir, 'components', 'DiagnosticsModal.vue'))).toBe(false)

    const splitComponents = [
      ['layout', 'DkMasterDetailLayout.vue'],
      ['components', 'DkSplitReviewPane.vue'],
    ] as const
    for (const [subDir, splitComponent] of splitComponents) {
      const css = fs.readFileSync(path.join(uiSrcDir, subDir, splitComponent), 'utf8')
      expect(css, `${splitComponent} must anchor master rail with position: sticky`).toContain('position: sticky')
    }

    expect(
      detectRawEnumBadgeInterpolation(
        'layers/domains/sample/Page.vue',
        '<template><DkBadge tone="warning">{{ row.status }}</DkBadge></template>',
      ),
    ).toHaveLength(1)
    expect(
      detectRawEnumBadgeInterpolation(
        'layers/domains/sample/Page.vue',
        '<template><DkBadge tone="warning">{{ te(null, row.status) }}</DkBadge></template>',
      ),
    ).toEqual([])

    const violations: string[] = []
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkFiles(layersDir, ['.vue'])]) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectRawEnumBadgeInterpolation(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })
})
