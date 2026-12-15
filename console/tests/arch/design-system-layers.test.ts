import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')
const uiSrcDir = path.join(frontendDir, 'ui')
const appsDir = path.join(frontendDir, 'app')

function walkConsumerLayers(exts: readonly string[]): string[] {
  return [
    ...walkFiles(path.join(frontendDir, 'platform'), exts),
    ...walkFiles(path.join(frontendDir, 'domains'), exts),
  ]
}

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

function extractStyleBlocks(relPath: string, source: string): string[] {
  if (relPath.endsWith('.vue')) {
    const blocks: string[] = []
    const re = /<style\b[^>]*>([\s\S]*?)<\/style>/gi
    let m: RegExpExecArray | null
    while ((m = re.exec(source)) !== null) {
      blocks.push(m[1] ?? '')
    }
    return blocks
  }
  return [source]
}

export function detectUngovernedUiFontSizes(relPath: string, source: string): string[] {
  if (relPath.replaceAll('\\', '/').endsWith('tokens/scales.css')) return []
  const styleBlocks = extractStyleBlocks(relPath, source)

  const violations: string[] = []
  const rawFontSizeRe = /font-size\s*:\s*\d*\.?\d+(?:px|rem)\b/g
  for (const block of styleBlocks) {
    let match: RegExpExecArray | null
    while ((match = rawFontSizeRe.exec(block)) !== null) {
      violations.push(
        `${relPath}: ungoverned raw typography "${match[0]}" (consume --dk-text-* token from tokens/scales.css so --dk-font-scale applies uniformly)`,
      )
    }
  }
  return violations
}

export function detectRawInvertedSurfaceTokens(relPath: string, source: string): string[] {
  const normalized = relPath.replaceAll('\\', '/')
  if (normalized.endsWith('tokens/surfaces.css') || normalized.endsWith('tokens/palette.ts')) {
    return []
  }
  const violations: string[] = []
  const invertedSurfaceRe = /--md-sys-color-surface-container-low(?:est)?\b/g
  for (const block of extractStyleBlocks(relPath, source)) {
    let match: RegExpExecArray | null
    while ((match = invertedSurfaceRe.exec(block)) !== null) {
      violations.push(
        `${relPath}: raw "${match[0]}" inverts dark-mode luminance (#101010/#151515); consume semantic --dk-surface-{canvas,card,subtle,inset,field,overlay}`,
      )
    }
  }
  return violations
}

export function detectTransitionAllAntiPattern(relPath: string, source: string): string[] {
  const violations: string[] = []
  const transitionAllRe = /transition\s*:\s*all\b/g
  for (const block of extractStyleBlocks(relPath, source)) {
    let match: RegExpExecArray | null
    while ((match = transitionAllRe.exec(block)) !== null) {
      violations.push(
        `${relPath}: forbidden "${match[0]}" (declare explicit animated properties and tokens)`,
      )
    }
  }
  return violations
}

export function detectConsumerRippleOrPhysicsBypass(relPath: string, source: string): string[] {
  const violations: string[] = []
  const bypassRe = /\b(v-ripple|vRipple|dk-action-surface|dk-press-actuator|dk-press-row|dk-press-nav|dk-nav-surface)\b/g
  let match: RegExpExecArray | null
  while ((match = bypassRe.exec(source)) !== null) {
    violations.push(
      `${relPath}: raw tactile directive/class "${match[1]}" in consumer layer (consume governed primitives such as DkButton, DkNavItem, DkVerticalTabs, DkQueueItem, or DkOptionCard from @dokidoki/ui)`,
    )
  }
  return violations
}

export function detectRetiredUiSurfaceClasses(relPath: string, source: string): string[] {
  const violations: string[] = []
  const retiredRe = /\b(dk-action-surface|dk-nav-surface)\b/g
  let match: RegExpExecArray | null
  while ((match = retiredRe.exec(source)) !== null) {
    violations.push(
      `${relPath}: retired legacy dual-track surface class "${match[1]}" inside @dokidoki/ui (migrate to .dk-press-actuator, .dk-press-row, or .dk-press-nav)`,
    )
  }
  return violations
}

export function detectZeroConsumerUiExports(
  indexSource: string,
  consumerCorpus: string,
  internalFiles: readonly { path: string; content: string }[],
): string[] {
  const exportedComponents = [...indexSource.matchAll(/export\s+\{\s*default\s+as\s+(Dk\w+)\s*\}/g)].map(
    m => m[1]!,
  )
  const deadExports: string[] = []
  for (const comp of exportedComponents) {
    const re = new RegExp(`\\b${comp}\\b`)
    const usedInConsumers = re.test(consumerCorpus)
    const usedInternally = internalFiles.some(
      f => !f.path.endsWith(`/${comp}.vue`) && re.test(f.content),
    )
    if (!usedInConsumers && !usedInternally) {
      deadExports.push(comp)
    }
  }
  return deadExports
}

export function detectWildSemanticMarkupInConsumer(relPath: string, source: string): string[] {
  const violations: string[] = []
  const forbiddenTagRe = /<(table|fieldset|hr|kbd)\b[\s/>]/gi
  for (const tpl of extractTemplateBlocks(source)) {
    let m: RegExpExecArray | null
    while ((m = forbiddenTagRe.exec(tpl)) !== null) {
      violations.push(
        `${relPath}: wild <${m[1]}> in consumer template (consume DkSimpleTable, DkDataTable, DkSegmentedControl, DkSection, or DkKbd from @dokidoki/ui)`,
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
      // L2 Typography & Copyable
      'DkText',
      'DkCellMeta',
      'DkKeyValue',
      'DkCodeBlock',
      'DkKbd',
      'DkCopyable',
      // L3 Spatial Layout, Governed Nav & Queue Rhythm
      'DkStack',
      'DkGrid',
      'DkSection',
      'DkNavItem',
      'DkQueueItem',
      'DkMasterDetailLayout',
      'DkSettingGroup',
      'DkSettingRow',
      'DkStickyActionBar',
      'DkWorkPage',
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
      // L8 Wayfinding, Vertical Sliding Tabs, Wizard Steppers & Pagination
      'DkTabs',
      'DkVerticalTabs',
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

  it('enforces semantic --dk-text-* scale tokens across @dokidoki/ui, apps/, and layers/ (with red-light negative control)', () => {
    expect(
      detectUngovernedUiFontSizes(
        'packages/ui/src/components/Sample.vue',
        '<template><span /></template><style scoped>.x { font-size: 13.5px; } .y { font-size: .95rem; }</style>',
      ),
    ).toHaveLength(2)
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
    const styleTargets = [
      ...walkFiles(uiSrcDir, ['.vue', '.css']),
      ...walkFiles(appsDir, ['.vue', '.css']),
      ...walkConsumerLayers(['.vue', '.css']),
    ]
    for (const file of styleTargets) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectUngovernedUiFontSizes(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })

  it('forbids raw dark-mode-inverting surface-container-low/lowest tokens, transition: all, consumer v-ripple bypasses, and 0-consumer dead UI exports (with red-light negative controls)', () => {
    // 1. Dark-mode surface inversion guard negative control
    expect(
      detectRawInvertedSurfaceTokens(
        'packages/ui/src/components/SampleOverlay.vue',
        '<style scoped>.box { background: var(--md-sys-color-surface-container-lowest); } .sub { background: var(--md-sys-color-surface-container-low); }</style>',
      ),
    ).toHaveLength(2)
    expect(
      detectRawInvertedSurfaceTokens(
        'packages/ui/src/tokens/surfaces.css',
        ':root { --dk-surface-card: var(--md-sys-color-surface-container-lowest); }',
      ),
    ).toEqual([])

    // 2. transition: all guard negative control
    expect(
      detectTransitionAllAntiPattern(
        'packages/ui/src/components/SampleBar.vue',
        '<style scoped>.bar { transition: all 180ms ease; }</style>',
      ),
    ).toHaveLength(1)
    expect(
      detectTransitionAllAntiPattern(
        'packages/ui/src/components/SampleBar.vue',
        '<style scoped>.bar { transition: opacity 180ms var(--dk-ease-out-smooth); }</style>',
      ),
    ).toEqual([])

    // 3. Consumer raw v-ripple / physics class bypass negative control
    expect(
      detectConsumerRippleOrPhysicsBypass(
        'layers/domains/sample/Page.vue',
        '<template><a v-ripple class="dk-action-surface">Go</a></template>',
      ),
    ).toHaveLength(2)
    expect(
      detectConsumerRippleOrPhysicsBypass(
        'layers/domains/sample/Page.vue',
        '<template><DkNavItem tone="list" href="/x" label="Go" /></template>',
      ),
    ).toEqual([])

    // 4. Dead 0-consumer @dokidoki/ui export negative control
    expect(
      detectZeroConsumerUiExports(
        `export { default as DkLive } from './DkLive.vue'\nexport { default as DkGhostShell } from './DkGhostShell.vue'`,
        '<template><DkLive /></template>',
        [],
      ),
    ).toEqual(['DkGhostShell'])

    // 5. Retired legacy dual-track surface classes inside @dokidoki/ui negative control
    expect(
      detectRetiredUiSurfaceClasses(
        'packages/ui/src/components/Sample.vue',
        '<template><button class="dk-btn dk-action-surface dk-nav-surface" /></template>',
      ),
    ).toHaveLength(2)
    expect(
      detectRetiredUiSurfaceClasses(
        'packages/ui/src/components/Sample.vue',
        '<template><button class="dk-btn dk-press-actuator" /></template>',
      ),
    ).toEqual([])

    const styleTargets = [
      ...walkFiles(uiSrcDir, ['.vue', '.css']),
      ...walkFiles(appsDir, ['.vue', '.css']),
      ...walkConsumerLayers(['.vue', '.css']),
    ]
    const surfaceViolations: string[] = []
    const transitionViolations: string[] = []
    for (const file of styleTargets) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      const content = fs.readFileSync(file, 'utf8')
      surfaceViolations.push(...detectRawInvertedSurfaceTokens(rel, content))
      transitionViolations.push(...detectTransitionAllAntiPattern(rel, content))
    }
    expect(surfaceViolations).toEqual([])
    expect(transitionViolations).toEqual([])

    const retiredUiViolations: string[] = []
    for (const file of walkFiles(uiSrcDir, ['.vue', '.css', '.ts']).filter(f => !f.endsWith('.test.ts'))) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      retiredUiViolations.push(...detectRetiredUiSurfaceClasses(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(retiredUiViolations).toEqual([])

    const consumerFiles = [
      ...walkFiles(appsDir, ['.vue', '.ts']),
      ...walkConsumerLayers(['.vue', '.ts']),
    ].filter(f => !f.endsWith('.test.ts') && !f.endsWith('.spec.ts'))
    const bypassViolations: string[] = []
    const consumerChunks: string[] = []
    for (const file of consumerFiles) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      const content = fs.readFileSync(file, 'utf8')
      consumerChunks.push(content)
      bypassViolations.push(...detectConsumerRippleOrPhysicsBypass(rel, content))
    }
    expect(bypassViolations).toEqual([])

    const indexSource = fs.readFileSync(path.join(uiSrcDir, 'index.ts'), 'utf8')
    const internalFiles = walkFiles(uiSrcDir, ['.vue', '.ts'])
      .filter(f => !f.endsWith('.test.ts') && !f.endsWith('/index.ts'))
      .map(f => ({
        path: f.replaceAll('\\', '/'),
        content: fs.readFileSync(f, 'utf8'),
      }))
    expect(detectZeroConsumerUiExports(indexSource, consumerChunks.join('\n'), internalFiles)).toEqual([])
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
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkConsumerLayers(['.vue'])]) {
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
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkConsumerLayers(['.vue'])]) {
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
    const shellDir = path.join(frontendDir, 'platform', 'shell')
    expect(fs.existsSync(path.join(shellDir, 'pages', 'settings', '[section].vue'))).toBe(true)
    expect(fs.existsSync(path.join(shellDir, 'components', 'AppearanceSettings.vue'))).toBe(false)
    expect(fs.existsSync(path.join(shellDir, 'components', 'DiagnosticsModal.vue'))).toBe(false)

    const masterDetailCss = fs.readFileSync(
      path.join(uiSrcDir, 'layout', 'DkMasterDetailLayout.vue'),
      'utf8',
    )
    expect(masterDetailCss, 'DkMasterDetailLayout.vue must anchor master rail with position: sticky').toContain(
      'position: sticky',
    )
    expect(fs.existsSync(path.join(uiSrcDir, 'components', 'DkSplitReviewPane.vue'))).toBe(false)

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
    for (const file of [...walkFiles(appsDir, ['.vue']), ...walkConsumerLayers(['.vue'])]) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectRawEnumBadgeInterpolation(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })
})
