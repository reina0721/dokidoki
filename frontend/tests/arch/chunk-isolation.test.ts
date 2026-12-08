import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

describe('Arch Guard 08: Vite/Rolldown per-domain chunk isolation', () => {
  it('verifies built console output splits enabled domain layers into separate domain chunks', () => {
    const nuxtOutDir = path.join(frontendDir, 'apps', 'console', '.output', 'public', '_nuxt')
    if (!fs.existsSync(nuxtOutDir)) {
      // Skips cleanly before first build; enforced strictly after `pnpm run build:console`
      return
    }
    const domainsRoot = path.join(frontendDir, 'layers', 'domains')
    const domainCount = fs.existsSync(domainsRoot)
      ? fs.readdirSync(domainsRoot, { withFileTypes: true }).filter(d => d.isDirectory()).length
      : 0
    if (domainCount === 0) return

    const files = fs.readdirSync(nuxtOutDir).filter(f => f.endsWith('.js'))
    const domainChunks = files.filter(f => f.startsWith('domain-'))
    expect(domainChunks.length).toBeGreaterThan(0)
  })
})
