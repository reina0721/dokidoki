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
const PRIMITIVE_BUTTON_TAG_REGEX = /<button\b[\s\S]*?>/g
const CONSUMER_PRIMITIVE_INLINE_STYLE_REGEX =
  /<(?:Button|SoftIconButton|Dialog)\b[^>]*\bstyle\s*=\s*\{\{[\s\S]*?\}\}/g
const FORBIDDEN_INLINE_OVERRIDE_PROP_REGEX = /\b(?:width|height|minHeight|transition)\s*:/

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

/**
 * Enforces universal O(1) delegated ripple coverage inside `packages/design-system/src/primitives/`:
 * Every raw `<button>` rendered by a design-system primitive MUST bind `rippleProps(...)` or
 * `data-dkf-ripple` (or spread a `*ripple*` attribute object) so no clickable primitive silently
 * drops tactile water-ripple feedback.
 */
export function findUnrippledPrimitiveButtonViolations(files: readonly SourceSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    if (!file.relPath.startsWith('packages/design-system/src/primitives/')) continue
    const cleaned = stripComments(file.content)
    for (const match of cleaned.matchAll(PRIMITIVE_BUTTON_TAG_REGEX)) {
      const openTag = match[0]
      if (/(?:rippleProps\b|data-dkf-ripple\b|\.\.\.[A-Za-z0-9_]*[Rr]ipple[A-Za-z0-9_]*)/.test(openTag)) {
        continue
      }
      violations.push(
        `${file.relPath}: raw <button> inside design-system primitive misses rippleProps / data-dkf-ripple (${openTag.slice(0, 90)})`,
      )
    }
  }
  return violations
}

/**
 * Prevents consumer layers (`app-shell`, `domains/*`, `apps/*`) from hacking around missing
 * primitive size variants or motion tokens via inline `style={{ width / height / minHeight / transition }}`
 * on `<Button>`, `<SoftIconButton>`, or `<Dialog>`.
 */
export function findConsumerPrimitiveInlineOverrideViolations(files: readonly SourceSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    if (file.relPath.startsWith('packages/design-system/')) continue
    const cleaned = stripComments(file.content)
    for (const match of cleaned.matchAll(CONSUMER_PRIMITIVE_INLINE_STYLE_REGEX)) {
      if (FORBIDDEN_INLINE_OVERRIDE_PROP_REGEX.test(match[0])) {
        violations.push(
          `${file.relPath}: inline width/height/minHeight/transition style override on core primitive is forbidden; use official size props (xs/sm/md/lg) or CSS tokens`,
        )
      }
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

  it('enforces universal O(1) ripple bindings on every raw <button> inside design-system primitives', () => {
    const primitiveTsxFiles = collectTsxFiles(
      path.join(frontendRoot, 'packages', 'design-system', 'src', 'primitives'),
    )
    expect(findUnrippledPrimitiveButtonViolations(primitiveTsxFiles)).toEqual([])
  })

  it('forbids inline width/height/minHeight/transition style hacks on Button, SoftIconButton, and Dialog outside design-system', () => {
    const consumerTsxFiles = [
      ...collectTsxFiles(path.join(frontendRoot, 'packages', 'app-shell')),
      ...collectTsxFiles(path.join(frontendRoot, 'packages', 'domains')),
      ...collectTsxFiles(path.join(frontendRoot, 'apps')),
    ]
    expect(findConsumerPrimitiveInlineOverrideViolations(consumerTsxFiles)).toEqual([])
  })

  it('negative control: catches escaped raw <button>, unrippled primitive <button>, inline size overrides, <input type="color">, and legacy Button variants', () => {
    const badSnapshots: SourceSnapshot[] = [
      {
        relPath: 'packages/app-shell/src/Leak.tsx',
        content: 'export const Leak = () => <button onClick={() => {}}>Raw</button>',
      },
      {
        relPath: 'apps/web/src/routes/leak.tsx',
        content:
          'export const Picker = () => <><input type="color" value="#f06e8e" /><Button variant="filled">Go</Button><Button variant="ghost">Skip</Button><SoftIconButton label="X" style={{ width: "26px", height: "26px" }}>x</SoftIconButton></>',
      },
      {
        relPath: 'packages/design-system/src/primitives/display/Forgotten.tsx',
        content: 'export const Forgotten = () => <button type="button" onClick={() => {}}>No Ripple</button>',
      },
    ]
    expect(findRawNativeControlViolations(badSnapshots)).toHaveLength(2)
    expect(findLegacyButtonVariantViolations(badSnapshots)).toHaveLength(2)
    expect(findUnrippledPrimitiveButtonViolations(badSnapshots)).toHaveLength(1)
    expect(findConsumerPrimitiveInlineOverrideViolations(badSnapshots)).toHaveLength(1)
  })
})
