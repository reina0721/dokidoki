import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import type { ExtensionManifest } from '~/sdk'
import { bootDomainRegistry, getDiagnostics, resetDomainRegistryForTest } from '~/platform/shell'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

function flattenKeys(obj: Record<string, unknown>, prefix = '', out: Record<string, string> = {}): Record<string, string> {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out[key] = v
    else if (v && typeof v === 'object' && !Array.isArray(v)) flattenKeys(v as Record<string, unknown>, key, out)
  }
  return out
}

describe('Arch Guard 06: Static domain registry closure, diagnostics, and i18n key verification', () => {
  it('registers all 7 domain manifests cleanly with live diagnostics and valid nav/command i18n keys', async () => {
    const domainsRoot = path.join(consoleDir, 'domains')
    const domainDirs = fs
      .readdirSync(domainsRoot, { withFileTypes: true })
      .filter(d => d.isDirectory())
      .map(d => d.name)
      .toSorted()

    expect(domainDirs).toEqual([
      'commerce',
      'community',
      'identity',
      'moderation',
      'overview',
      'site',
      'video',
    ])

    const manifests: ExtensionManifest[] = []
    const violations: string[] = []

    for (const domain of domainDirs) {
      const manifestPath = path.join(domainsRoot, domain, 'extension.manifest.ts')
      if (!fs.existsSync(manifestPath)) {
        violations.push(`${domain}: missing extension.manifest.ts`)
        continue
      }
      const mod = (await import(pathToFileURL(manifestPath).href)) as { default?: ExtensionManifest }
      const manifest = mod.default
      if (!manifest) {
        violations.push(`${domain}: extension.manifest.ts must default-export ExtensionManifest`)
        continue
      }
      manifests.push(manifest)

      const enPath = path.join(domainsRoot, domain, 'locales', 'en.json')
      const enKeys = fs.existsSync(enPath)
        ? flattenKeys(JSON.parse(fs.readFileSync(enPath, 'utf8')) as Record<string, unknown>)
        : {}

      if (manifest.contributions?.nav) {
        const navs = await manifest.contributions.nav()
        for (const item of navs) {
          if (!enKeys[item.labelKey]) {
            violations.push(`${domain}: nav item "${item.id}" references missing i18n key "${item.labelKey}"`)
          }
        }
      }
      if (manifest.contributions?.commands) {
        const cmds = await manifest.contributions.commands()
        for (const cmd of cmds) {
          if (!enKeys[cmd.titleKey]) {
            violations.push(`${domain}: command "${cmd.id}" references missing i18n key "${cmd.titleKey}"`)
          }
        }
      }
    }

    resetDomainRegistryForTest()
    await bootDomainRegistry(manifests)
    const snap = getDiagnostics()
    expect(snap.state).toBe('ready')
    expect(snap.extensions).toHaveLength(7)
    expect(violations).toEqual([])
    resetDomainRegistryForTest()
  })
})
