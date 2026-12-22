import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')

export interface SourceSnapshot {
  readonly relPath: string
  readonly content: string
}

const RAW_INTERACTIVE_TAG_REGEX = /<(?:button|input|select|textarea)\b/g

function stripComments(code: string): string {
  return code.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
}

/**
 * Enforces 100% design-system interactive control encapsulation:
 * Consumer layers (`packages/app-shell`, `packages/domains`, `apps/*`) MUST NOT
 * render raw browser `<button>`, `<input>`, `<select>`, or `<textarea>` tags directly.
 * All tactile controls (including custom 2D ColorPicker, PaletteCard, Switch, TextField,
 * Button, SoftIconButton, TabBar, Segmented) must flow through `@dokidoki/design-system`.
 */
export function findRawNativeControlViolations(files: readonly SourceSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    if (file.relPath.startsWith('packages/design-system/')) continue
    const cleaned = stripComments(file.content)
    const matches = [...cleaned.matchAll(RAW_INTERACTIVE_TAG_REGEX)]
    for (const match of matches) {
      violations.push(
        `${file.relPath}: raw native ${match[0]}> tag is forbidden outside packages/design-system; consume @dokidoki/design-system primitives`,
      )
    }
  }
  return violations
}

function collectTsxFiles(dir: string, out: SourceSnapshot[] = []): SourceSnapshot[] {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.output', '.nitro', '.tanstack', 'dist', 'generated'].includes(entry.name)) {
      continue
    }
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      collectTsxFiles(full, out)
    } else if (
      entry.name.endsWith('.tsx') &&
      !entry.name.endsWith('.test.tsx') &&
      entry.name !== 'routeTree.gen.ts'
    ) {
      out.push({
        relPath: path.relative(frontendRoot, full).replaceAll('\\', '/'),
        content: fs.readFileSync(full, 'utf8'),
      })
    }
  }
  return out
}

describe('architecture guard: 100% design-system interactive control encapsulation', () => {
  it('forbids raw <button>, <input>, <select>, and <textarea> JSX tags outside packages/design-system', () => {
    const consumerTsxFiles = [
      ...collectTsxFiles(path.join(frontendRoot, 'packages', 'app-shell')),
      ...collectTsxFiles(path.join(frontendRoot, 'packages', 'domains')),
      ...collectTsxFiles(path.join(frontendRoot, 'apps')),
    ]
    expect(findRawNativeControlViolations(consumerTsxFiles)).toEqual([])
  })

  it('forbids native browser <input type="color"> anywhere in packages/ or apps/', () => {
    const allTsxFiles = [
      ...collectTsxFiles(path.join(frontendRoot, 'packages')),
      ...collectTsxFiles(path.join(frontendRoot, 'apps')),
    ]
    const systemColorInputs = allTsxFiles
      .filter(f => /type\s*=\s*['"]color['"]/.test(stripComments(f.content)))
      .map(f => f.relPath)
    expect(systemColorInputs).toEqual([])
  })

  it('negative control: catches escaped raw <button> and <input type="color"> in consumer TSX', () => {
    const badSnapshots: SourceSnapshot[] = [
      {
        relPath: 'packages/app-shell/src/Leak.tsx',
        content: 'export const Leak = () => <button onClick={() => {}}>Raw</button>',
      },
      {
        relPath: 'apps/web/src/routes/leak.tsx',
        content: 'export const Picker = () => <input type="color" value="#f06e8e" />',
      },
    ]
    expect(findRawNativeControlViolations(badSnapshots)).toHaveLength(2)
  })
})
