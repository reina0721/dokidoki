import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')
const uiSrcDir = path.join(frontendDir, 'packages', 'ui', 'src')

function walkStyleFiles(dir: string): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === 'dist') continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...walkStyleFiles(full))
    } else if (entry.name.endsWith('.vue') || entry.name.endsWith('.css')) {
      out.push(full)
    }
  }
  return out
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
      violations.push(`${relPath}: ungoverned raw pixel typography "${match[0]}" (consume --dk-text-* token from tokens/scales.css)`)
    }
  }
  return violations
}

describe('Arch Guard 09: 7-Layer Design System completeness & internal typography token discipline', () => {
  it('verifies all 7 Design System layers are present and exported from @dokidoki/ui', () => {
    const requiredLayerDirs = [
      'tokens',
      'typography',
      'layout',
      'motion',
      'motion-ripple',
      'feedback',
      'components',
      'overlays-adapter',
    ]
    for (const dir of requiredLayerDirs) {
      expect(fs.existsSync(path.join(uiSrcDir, dir)), `missing packages/ui/src/${dir}`).toBe(true)
    }

    const indexSource = fs.readFileSync(path.join(uiSrcDir, 'index.ts'), 'utf8')
    const requiredExports = [
      // L1 Tokens & Preferences
      'generateMd3Tokens',
      'applyVisualSettingsToDocument',
      'DkLocaleProvider',
      // L2 Typography & Data Display
      'DkText',
      'DkCellMeta',
      'DkKeyValue',
      'DkCodeBlock',
      'DkKbd',
      // L3 Spatial Layout & Section Rhythm
      'DkStack',
      'DkGrid',
      'DkSection',
      'DkDivider',
      // L4 Bidirectional Motion & Temporal Dwell
      'vRipple',
      'useAsyncVisualState',
      'DkStageTransition',
      'DkStateTransition',
      'DkAnimatedList',
      'DkCollapse',
      'DkRouteProgress',
      // L5 Async Boundaries & Feedback
      'DkAsyncBoundary',
      'DkSkeleton',
      'DkLinearProgress',
      'DkBanner',
      'DkSpinner',
      'DkToastHost',
      // L6 & L7 Controls, Identity & Workbench Organisms
      'DkAvatar',
      'DkButton',
      'DkDataTable',
      'DkStatCard',
      'DkReviewPanel',
      'DkWorkPage',
    ]
    for (const symbol of requiredExports) {
      expect(indexSource, `@dokidoki/ui missing export ${symbol}`).toMatch(new RegExp(`\\b${symbol}\\b`))
    }
  })

  it('enforces semantic --dk-text-* scale tokens across all @dokidoki/ui styles (with red-light negative control)', () => {
    // Red-light negative control: raw pixel font-size inside UI component styles must be flagged
    expect(
      detectUngovernedUiFontSizes(
        'packages/ui/src/components/Sample.vue',
        '<template><span /></template><style scoped>.x { font-size: 13.5px; }</style>',
      ),
    ).toHaveLength(1)
    // Positive freedom control: semantic token reference and scales.css definition pass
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
    for (const file of walkStyleFiles(uiSrcDir)) {
      const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
      violations.push(...detectUngovernedUiFontSizes(rel, fs.readFileSync(file, 'utf8')))
    }
    expect(violations).toEqual([])
  })
})
