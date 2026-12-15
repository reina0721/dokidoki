import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

function walkFiles(dir: string, exts: string[]): string[] {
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

function isTestFile(relPath: string): boolean {
  return /\.(?:test|spec)\.[cm]?[jt]s$/.test(relPath)
}

describe('Arch Guard 09: Preference storage sovereignty and single UI locale write owner', () => {
  it('restricts console preference localStorage keys to ui/tokens/boot-script.ts', () => {
    const roots = ['app', 'server', 'ui', 'sdk', 'platform', 'domains']
    const allowedCodec = 'ui/tokens/boot-script.ts'
    const forbiddenKeyPattern = /['"]dokidoki:console:(?:locale|theme(?::guest)?|prefs(?::v\d+)?)['"]/
    const violations: string[] = []

    for (const root of roots) {
      for (const file of walkFiles(path.join(consoleDir, root), ['.ts', '.mts', '.js', '.mjs', '.vue'])) {
        const rel = path.relative(consoleDir, file).replaceAll('\\', '/')
        if (rel === allowedCodec || isTestFile(rel)) continue
        const content = fs.readFileSync(file, 'utf8')
        if (forbiddenKeyPattern.test(content)) {
          violations.push(`${rel}: references console preference storage key outside ${allowedCodec}`)
        }
      }
    }

    expect(violations).toEqual([])
  })

  it('injects the pre-hydration boot script dynamically via a Nitro render:html server plugin rather than static nuxt.config.ts baking', () => {
    const nuxtConfigPath = path.join(consoleDir, 'nuxt.config.ts')
    const serverPluginsDir = path.join(consoleDir, 'server', 'plugins')
    const nuxtConfig = fs.readFileSync(nuxtConfigPath, 'utf8')

    expect(nuxtConfig).not.toMatch(/getThemeHydrationInlineScript|tokens\/(?:palette|boot-script)/)

    const pluginFiles = walkFiles(serverPluginsDir, ['.ts', '.mts', '.js', '.mjs']).filter(
      f => !isTestFile(f),
    )
    const hasDynamicRenderHtmlBootHook = pluginFiles.some(file => {
      const src = fs.readFileSync(file, 'utf8')
      return /render:html/.test(src) && /~\/ui(?:\/boot-script)?/.test(src)
    })
    expect(hasDynamicRenderHtmlBootHook).toBe(true)
  })

  it('forbids Vue components and pages from calling setLocale or setConsoleLocale directly', () => {
    const roots = ['app', 'platform', 'domains']
    const directLocaleWritePattern = /\b(?:setLocale|setConsoleLocale)\b/
    const violations: string[] = []

    for (const root of roots) {
      for (const file of walkFiles(path.join(consoleDir, root), ['.vue'])) {
        const rel = path.relative(consoleDir, file).replaceAll('\\', '/')
        const content = fs.readFileSync(file, 'utf8')
        if (directLocaleWritePattern.test(content)) {
          violations.push(`${rel}: bypasses updateVisualSettings() by referencing setLocale/setConsoleLocale directly`)
        }
      }
    }

    expect(violations).toEqual([])
  })
})
