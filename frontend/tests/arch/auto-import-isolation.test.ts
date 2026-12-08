import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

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
      const content = fs.readFileSync(cfgPath, 'utf8')
      if (!/components\s*:\s*\[\s*\]/.test(content)) {
        violations.push(`${domain}/nuxt.config.ts: must explicitly set components: []`)
      }
      if (!/imports\s*:\s*\{[^}]*scan\s*:\s*false/.test(content)) {
        violations.push(`${domain}/nuxt.config.ts: must explicitly set imports: { scan: false }`)
      }
    }

    expect(violations).toEqual([])
  })
})
