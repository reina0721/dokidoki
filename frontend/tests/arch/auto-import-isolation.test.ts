import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

/**
 * Extracts a brace-balanced object literal assigned to `propName:` inside a TypeScript config file,
 * supporting nested `{}` blocks (such as `imports: { transform: { exclude: [] }, scan: false }`)
 * without failing on inner closing braces.
 */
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

describe('Arch Guard 02: Domain layer Nuxt global auto-import isolation', () => {
  it('requires every layers/domains/*/nuxt.config.ts to disable global components and imports scan', () => {
    const domainsRoot = path.join(frontendDir, 'layers', 'domains')
    if (!fs.existsSync(domainsRoot)) return

    const domains = fs
      .readdirSync(domainsRoot, { withFileTypes: true })
      .filter(d => d.isDirectory())
      .map(d => d.name)

    const violations: string[] = []
    for (const domain of domains) {
      const cfgPath = path.join(domainsRoot, domain, 'nuxt.config.ts')
      if (!fs.existsSync(cfgPath)) {
        violations.push(`${domain}: missing nuxt.config.ts`)
        continue
      }
      const { componentsIsolated, importsIsolated } = hasAutoImportIsolation(fs.readFileSync(cfgPath, 'utf8'))
      if (!componentsIsolated) {
        violations.push(`${domain}/nuxt.config.ts: must explicitly set components: []`)
      }
      if (!importsIsolated) {
        violations.push(`${domain}/nuxt.config.ts: must explicitly set imports.scan = false`)
      }
    }

    expect(violations).toEqual([])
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
