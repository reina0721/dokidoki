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
const LEGACY_BUTTON_VARIANT_REGEX = /<Button\b[^>]*\bvariant\s*=\s*['"](?:filled|tonal|ghost)['"]/g

function stripComments(code: string): string {
  return code.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
}

/**
 * Enforces 100% design-system interactive control encapsulation:
 * Consumer layers (`packages/app-shell`, `packages/domains`, `apps/*`) MUST NOT
 * render raw browser `<button>`, `<input>`, `<select>`, or `<textarea>` tags directly.
 * All tactile controls must flow through `@dokidoki/design-system`.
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

/**
 * Enforces the unified `primary | secondary | tertiary` `<Button variant>` vocabulary
 * across all packages and apps, preventing regression to retired `filled | tonal | ghost` aliases.
 */
export function findLegacyButtonVariantViolations(files: readonly SourceSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    const cleaned = stripComments(file.content)
    for (const match of cleaned.matchAll(LEGACY_BUTTON_VARIANT_REGEX)) {
      violations.push(
        `${file.relPath}: legacy <Button variant> alias detected (${match[0]}); use "primary" | "secondary" | "tertiary"`,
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

  it('enforces canonical primary | secondary | tertiary <Button variant> vocabulary across all workspaces', () => {
    const allTsxFiles = [
      ...collectTsxFiles(path.join(frontendRoot, 'packages')),
      ...collectTsxFiles(path.join(frontendRoot, 'apps')),
    ]
    expect(findLegacyButtonVariantViolations(allTsxFiles)).toEqual([])
  })

  it('negative control: catches escaped raw <button>, <input type="color">, and legacy Button variants', () => {
    const badSnapshots: SourceSnapshot[] = [
      {
        relPath: 'packages/app-shell/src/Leak.tsx',
        content: 'export const Leak = () => <button onClick={() => {}}>Raw</button>',
      },
      {
        relPath: 'apps/web/src/routes/leak.tsx',
        content:
          'export const Picker = () => <><input type="color" value="#f06e8e" /><Button variant="filled">Go</Button><Button variant="ghost">Skip</Button></>',
      },
    ]
    expect(findRawNativeControlViolations(badSnapshots)).toHaveLength(2)
    expect(findLegacyButtonVariantViolations(badSnapshots)).toHaveLength(2)
  })
})
