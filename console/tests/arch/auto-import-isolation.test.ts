import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

export function extractBalancedObjectBlock(source: string, propName: string): string | null {
  const withoutComments = source
    .replaceAll(/\/\*[\s\S]*?\*\//g, '')
    .replaceAll(/\/\/[^\n]*/g, '')
  const startMatch = new RegExp(`\\b${propName}\\s*:\\s*\\{`).exec(withoutComments)
  if (!startMatch) return null
  const openBraceIdx = startMatch.index + startMatch[0].length - 1
  let depth = 0
  for (let i = openBraceIdx; i < withoutComments.length; i++) {
    const ch = withoutComments[i]
    if (ch === '{') depth++
    else if (ch === '}') {
      depth--
      if (depth === 0) {
        return withoutComments.slice(openBraceIdx + 1, i)
      }
    }
  }
  return null
}

export function hasAutoImportIsolation(source: string): { componentsIsolated: boolean; importsIsolated: boolean } {
  const withoutComments = source
    .replaceAll(/\/\*[\s\S]*?\*\//g, '')
    .replaceAll(/\/\/[^\n]*/g, '')
  const componentsIsolated = /\bcomponents\s*:\s*\[\s*\]/.test(withoutComments)
  const importsBlock = extractBalancedObjectBlock(withoutComments, 'imports')
  const importsIsolated = importsBlock !== null && /\bscan\s*:\s*false\b/.test(importsBlock)
  return { componentsIsolated, importsIsolated }
}

describe('Arch Guard 02: Nuxt global auto-import isolation', () => {
  it('requires single console/nuxt.config.ts to explicitly disable global components and imports scan', () => {
    const cfgPath = path.join(consoleDir, 'nuxt.config.ts')
    expect(fs.existsSync(cfgPath)).toBe(true)
    const { componentsIsolated, importsIsolated } = hasAutoImportIsolation(fs.readFileSync(cfgPath, 'utf8'))
    expect(componentsIsolated, 'nuxt.config.ts must explicitly set components: []').toBe(true)
    expect(importsIsolated, 'nuxt.config.ts must explicitly set imports.scan = false').toBe(true)
  })

  it('permits valid nested configuration objects inside imports while rejecting enabled scanning', () => {
    expect(
      hasAutoImportIsolation(`
        export default defineNuxtConfig({
          components: [],
          imports: { dirs: [], transform: { exclude: [/internal/] }, scan: false },
        })
      `),
    ).toEqual({ componentsIsolated: true, importsIsolated: true })

    expect(
      hasAutoImportIsolation(`
        export default defineNuxtConfig({
          components: [],
          imports: { scan: true },
        })
      `),
    ).toEqual({ componentsIsolated: true, importsIsolated: false })
  })
})
