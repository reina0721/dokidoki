import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

describe('Arch Guard 08: Vite/Rolldown per-domain chunk isolation', () => {
  it('verifies built console output splits domain modules into lazy domain-* chunks without eager entry imports or monolithic dk-ui bundle', () => {
    const nuxtOutDir = path.join(consoleDir, '.output', 'public', '_nuxt')
    if (!fs.existsSync(nuxtOutDir)) {
      // Skips cleanly before first build; enforced strictly after `pnpm run build` in `pnpm run verify`
      return
    }
    const domainsRoot = path.join(consoleDir, 'domains')
    const domainCount = fs.existsSync(domainsRoot)
      ? fs.readdirSync(domainsRoot, { withFileTypes: true }).filter(d => d.isDirectory()).length
      : 0
    if (domainCount === 0) return

    const files = fs.readdirSync(nuxtOutDir).filter(f => f.endsWith('.js'))
    const domainChunks = files.filter(f => f.startsWith('domain-'))
    expect(domainChunks.length).toBeGreaterThan(0)

    // Monolithic dk-ui chunk must stay abolished so heavy table/editor/sanitizer dependencies split naturally
    const monolithicUiChunks = files.filter(f => f.startsWith('dk-ui-'))
    expect(monolithicUiChunks).toEqual([])

    // Non-domain bootstrap/shared chunks must never statically import domain-* page/component chunks
    const eagerDomainImports: string[] = []
    const staticDomainImportRe = /\bimport\b(?!\s*\()(?:[^;'"]|\r|\n)*?['"]\.\/(domain-[^'"]+\.js)['"]/g
    for (const file of files) {
      if (file.startsWith('domain-')) continue
      const code = fs.readFileSync(path.join(nuxtOutDir, file), 'utf8')
      for (const match of code.matchAll(staticDomainImportRe)) {
        eagerDomainImports.push(`${file} -> ${match[1]}`)
      }
    }
    expect(eagerDomainImports).toEqual([])
  })
})
