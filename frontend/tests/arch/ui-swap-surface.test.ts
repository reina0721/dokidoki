import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import {
  extractModuleSpecifiers,
  matchesPackageImport,
  readUiEncapsulatedPackages,
} from './helpers/ui-encapsulation-deps.ts'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

/**
 * Strips `@media (...)` blocks dedicated to W3C accessibility contrast modes (`forced-colors`, `prefers-contrast`)
 * so borderless default surface checks never block legitimate high-contrast accessibility outlines.
 */
export function stripHighContrastMediaBlocks(source: string): string {
  const mediaRe = /@media\s*[^{]*(?:forced-colors|prefers-contrast)[^{]*\{/gi
  let out = ''
  let cursor = 0
  let match: RegExpExecArray | null
  while ((match = mediaRe.exec(source)) !== null) {
    if (match.index < cursor) continue
    out += source.slice(cursor, match.index)
    let depth = 1
    let idx = match.index + match[0].length
    while (idx < source.length && depth > 0) {
      if (source[idx] === '{') depth++
      else if (source[idx] === '}') depth--
      idx++
    }
    cursor = idx
  }
  out += source.slice(cursor)
  return out
}

export function hasDecorativeSolid1pxBorder(source: string): boolean {
  return /border\s*:\s*1px\s+solid/i.test(stripHighContrastMediaBlocks(source))
}

describe('Arch Guard 07: UI adapter swappability surface & borderless surface token hygiene', () => {
  const uiPrivatePackages = readUiEncapsulatedPackages(frontendDir)

  it('ensures packages/ui/src/index.ts exports only semantic Dk* abstractions with zero raw adapter leaks', () => {
    const indexPath = path.join(frontendDir, 'packages', 'ui', 'src', 'index.ts')
    const content = fs.readFileSync(indexPath, 'utf8')
    const leaked = extractModuleSpecifiers(content).filter(spec => matchesPackageImport(spec, uiPrivatePackages))
    expect(leaked).toEqual([])
    expect(content).not.toMatch(/export\s+\*\s+from\s+['"]\.\/overlays-adapter/)
    expect(content).not.toMatch(/export\s+\*\s+from\s+['"]\.\/material-adapter/)
  })

  it('ensures core card & canvas components keep borderless MD3 defaults while permitting forced-colors accessibility', () => {
    const cardPath = path.join(frontendDir, 'packages', 'ui', 'src', 'components', 'DkElevatedCard.vue')
    const canvasPath = path.join(frontendDir, 'packages', 'ui', 'src', 'components', 'DkInsetCanvas.vue')
    expect(hasDecorativeSolid1pxBorder(fs.readFileSync(cardPath, 'utf8'))).toBe(false)
    expect(hasDecorativeSolid1pxBorder(fs.readFileSync(canvasPath, 'utf8'))).toBe(false)

    // Positive freedom & negative control self-test:
    expect(hasDecorativeSolid1pxBorder('.dk-elevated-card { border: 1px solid #ccc; }')).toBe(true)
    expect(
      hasDecorativeSolid1pxBorder(
        '@media (forced-colors: active) { .dk-elevated-card { border: 1px solid CanvasText; } }',
      ),
    ).toBe(false)
  })
})
