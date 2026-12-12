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

const forbiddenFrameworkPackages = ['vue', 'vue-router', 'nuxt', '@nuxt', 'pinia', 'ofetch', '@tanstack']

describe('Arch Guard 01: Strict unidirectional and cross-domain isolation boundaries', () => {
  const uiPrivatePackages = readUiEncapsulatedPackages(frontendDir)

  it('ensures @dokidoki/kernel stays pure TypeScript with zero framework/product imports', () => {
    const files = walkFiles(path.join(frontendDir, 'packages', 'kernel'))
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        if (
          s.startsWith('@dokidoki/')
          || matchesPackageImport(s, forbiddenFrameworkPackages)
          || matchesPackageImport(s, uiPrivatePackages)
          || s.includes('/layers/')
          || s.includes('/apps/')
        ) {
          violations.push(`${path.relative(frontendDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('ensures @dokidoki/contracts depends only on @dokidoki/kernel', () => {
    const files = walkFiles(path.join(frontendDir, 'packages', 'contracts'))
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        if (
          (s.startsWith('@dokidoki/') && s !== '@dokidoki/kernel')
          || matchesPackageImport(s, forbiddenFrameworkPackages)
          || matchesPackageImport(s, uiPrivatePackages)
        ) {
          violations.push(`${path.relative(frontendDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids any domain layer from importing sibling domain layers (including in tests)', () => {
    const domainsRoot = path.join(frontendDir, 'layers', 'domains')
    if (!fs.existsSync(domainsRoot)) return
    const domains = fs
      .readdirSync(domainsRoot, { withFileTypes: true })
      .filter(d => d.isDirectory())
      .map(d => d.name)

    const violations: string[] = []
    for (const domain of domains) {
      const files = walkFiles(path.join(domainsRoot, domain))
      for (const f of files) {
        const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
        for (const s of specs) {
          for (const sibling of domains) {
            if (sibling === domain) continue
            if (
              s.includes(`layers/domains/${sibling}`)
              || s === `@dokidoki/domain-${sibling}`
              || s.startsWith(`@dokidoki/domain-${sibling}/`)
              || s.includes(`../${sibling}/`)
            ) {
              violations.push(`${path.relative(frontendDir, f)} -> ${s}`)
            }
          }
          if (s.includes('apps/console') || s.startsWith('@dokidoki/console')) {
            violations.push(`${path.relative(frontendDir, f)} -> ${s} (upward app import)`)
          }
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids platform layers from reverse-importing domain layers or apps', () => {
    const platformRoot = path.join(frontendDir, 'layers', 'platform')
    const files = walkFiles(platformRoot)
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        if (s.includes('layers/domains/') || s.startsWith('@dokidoki/domain-') || s.includes('apps/')) {
          violations.push(`${path.relative(frontendDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })
})
