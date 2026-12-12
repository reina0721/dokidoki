import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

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
  it('restricts console preference localStorage keys to packages/ui/src/tokens/palette.ts', () => {
    const roots = ['apps', 'layers', 'packages']
    const allowedCodec = 'packages/ui/src/tokens/palette.ts'
    const forbiddenKeyPattern = /['"]dokidoki:console:(?:locale|theme(?::guest)?|prefs(?::v\d+)?)['"]/
    const violations: string[] = []

    for (const root of roots) {
      for (const file of walkFiles(path.join(frontendDir, root), ['.ts', '.mts', '.js', '.mjs', '.vue'])) {
        const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
        if (rel === allowedCodec || isTestFile(rel)) continue
        const content = fs.readFileSync(file, 'utf8')
        if (forbiddenKeyPattern.test(content)) {
          violations.push(`${rel}: references console preference storage key outside ${allowedCodec}`)
        }
      }
    }

    expect(violations).toEqual([])
  })

  it('forbids Vue components and pages from calling setLocale or setConsoleLocale directly', () => {
    const roots = ['apps', 'layers']
    const directLocaleWritePattern = /\b(?:setLocale|setConsoleLocale)\b/
    const violations: string[] = []

    for (const root of roots) {
      for (const file of walkFiles(path.join(frontendDir, root), ['.vue'])) {
        const rel = path.relative(frontendDir, file).replaceAll('\\', '/')
        const content = fs.readFileSync(file, 'utf8')
        if (directLocaleWritePattern.test(content)) {
          violations.push(`${rel}: bypasses updateVisualSettings() by referencing setLocale/setConsoleLocale directly`)
        }
      }
    }

    expect(violations).toEqual([])
  })
})
