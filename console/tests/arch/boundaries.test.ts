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
const consoleDir = path.resolve(archDir, '../..')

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

const forbiddenSdkPackages = ['vue', 'vue-router', 'nuxt', '@nuxt', 'pinia', '@tanstack']

describe('Arch Guard 01: Single-package Nuxt 4 layout & strict unidirectional boundaries (ui <- sdk <- platform <- domains/*)', () => {
  const uiPrivatePackages = readUiEncapsulatedPackages(consoleDir)

  it('enforces a single-package Nuxt 4 project with zero legacy monorepo nesting', () => {
    const pkg = JSON.parse(fs.readFileSync(path.join(consoleDir, 'package.json'), 'utf8')) as { name?: string }
    expect(pkg.name).toBe('@dokidoki/console')
    expect(fs.existsSync(path.join(consoleDir, 'pnpm-workspace.yaml'))).toBe(false)
    expect(fs.existsSync(path.join(consoleDir, 'turbo.json'))).toBe(false)
    expect(fs.existsSync(path.join(consoleDir, 'apps'))).toBe(false)
    expect(fs.existsSync(path.join(consoleDir, 'packages'))).toBe(false)
    expect(fs.existsSync(path.join(consoleDir, 'layers'))).toBe(false)

    // Verify no nested package.json or nested nuxt.config.ts files exist under ui, sdk, platform, or domains
    const nestedConfigs = [
      ...walkFiles(path.join(consoleDir, 'ui'), ['package.json', 'nuxt.config.ts']),
      ...walkFiles(path.join(consoleDir, 'sdk'), ['package.json', 'nuxt.config.ts']),
      ...walkFiles(path.join(consoleDir, 'platform'), ['package.json', 'nuxt.config.ts']),
      ...walkFiles(path.join(consoleDir, 'domains'), ['package.json', 'nuxt.config.ts']),
    ]
    expect(nestedConfigs).toEqual([])
  })

  it('ensures ui/ remains transport-agnostic with zero imports from sdk/, platform/, domains/, app/, or server/', () => {
    const files = walkFiles(path.join(consoleDir, 'ui'))
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        if (
          s === '~/sdk'
          || s.startsWith('~/sdk/')
          || s.startsWith('~/platform')
          || s.startsWith('~/domains')
          || s.startsWith('@dokidoki/')
          || /(?:^|\/)(?:sdk|platform|domains|app|server)\//.test(s)
        ) {
          violations.push(`${path.relative(consoleDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('ensures sdk/ stays pure contract & HTTP client TypeScript (depending downward only on ui/tokens/types.ts) with zero Vue, framework, platform, or domain imports', () => {
    const files = walkFiles(path.join(consoleDir, 'sdk')).filter(f => !f.endsWith('openapi.d.ts'))
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        const isPureTokenTypes = s === '~/ui/tokens/types' || s === '~/ui/tokens/types.ts'
        if (
          ((s === '~/ui' || s.startsWith('~/ui/')) && !isPureTokenTypes)
          || s.startsWith('~/platform')
          || s.startsWith('~/domains')
          || s.startsWith('@dokidoki/')
          || matchesPackageImport(s, forbiddenSdkPackages)
          || matchesPackageImport(s, uiPrivatePackages)
          || (/(?:^|\/)(?:ui|platform|domains|app|server)\//.test(s) && !isPureTokenTypes)
        ) {
          violations.push(`${path.relative(consoleDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids platform/ from reverse-importing domains/, app/, or server/', () => {
    const files = walkFiles(path.join(consoleDir, 'platform'))
    const violations: string[] = []
    for (const f of files) {
      const specs = extractModuleSpecifiers(fs.readFileSync(f, 'utf8'))
      for (const s of specs) {
        if (
          s.startsWith('~/domains')
          || s.startsWith('@dokidoki/')
          || /(?:^|\/)(?:domains|app|server)\//.test(s)
        ) {
          violations.push(`${path.relative(consoleDir, f)} -> ${s}`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids any domain from importing sibling domains or upward app/server files (including in tests)', () => {
    const domainsRoot = path.join(consoleDir, 'domains')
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
              s === `~/domains/${sibling}`
              || s.startsWith(`~/domains/${sibling}/`)
              || s.includes(`domains/${sibling}/`)
              || s.startsWith(`@dokidoki/domain-${sibling}`)
              || s.includes(`../${sibling}/`)
            ) {
              violations.push(`${path.relative(consoleDir, f)} -> ${s}`)
            }
          }
          if (s.startsWith('@dokidoki/') || /(?:^|\/)(?:app|server)\//.test(s)) {
            violations.push(`${path.relative(consoleDir, f)} -> ${s} (upward app/server import)`)
          }
        }
      }
    }
    expect(violations).toEqual([])
  })
})
