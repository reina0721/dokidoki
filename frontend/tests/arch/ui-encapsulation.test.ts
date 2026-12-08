import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

function walkFiles(dir: string, exts = ['.ts', '.mts', '.js', '.mjs', '.vue']): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === '.nuxt' || entry.name === '.output' || entry.name === 'dist') {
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

describe('Arch Guard 03: UI primitive encapsulation & zero @material/web/all.js barrel', () => {
  it('forbids naked <md-*> tags and direct primitive library imports outside packages/ui', () => {
    const roots = [
      path.join(frontendDir, 'apps'),
      path.join(frontendDir, 'layers'),
      path.join(frontendDir, 'packages', 'kernel'),
      path.join(frontendDir, 'packages', 'contracts'),
      path.join(frontendDir, 'packages', 'config'),
      path.join(frontendDir, 'packages', 'api-sdk'),
    ]

    const violations: string[] = []
    for (const root of roots) {
      for (const f of walkFiles(root)) {
        const content = fs.readFileSync(f, 'utf8')
        if (f.endsWith('.vue') && /<md-[a-z0-9-]+[\s/>]/i.test(content)) {
          violations.push(`${path.relative(frontendDir, f)}: naked <md-*> tag outside packages/ui`)
        }
        if (/from\s+['"](?:@material\/web|reka-ui|@tanstack\/vue-table|@tanstack\/vue-virtual)(?:\/[^'"]*)?['"]/.test(content)) {
          violations.push(`${path.relative(frontendDir, f)}: direct UI primitive library import outside packages/ui`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids importing @material/web/all.js anywhere in the monorepo', () => {
    const allFiles = [
      ...walkFiles(path.join(frontendDir, 'packages')),
      ...walkFiles(path.join(frontendDir, 'layers')),
      ...walkFiles(path.join(frontendDir, 'apps')),
    ]
    const violations: string[] = []
    for (const f of allFiles) {
      const content = fs.readFileSync(f, 'utf8')
      if (/(?:import|from|require)\s*\(?\s*['"]@material\/web\/all(?:\.js)?['"]/.test(content)) {
        violations.push(`${path.relative(frontendDir, f)}: forbidden @material/web/all barrel import`)
      }
    }
    expect(violations).toEqual([])
  })
})
