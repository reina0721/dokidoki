import fs from 'node:fs'
import path from 'node:path'

/**
 * Reads the third-party UI runtime dependencies encapsulated strictly inside `console/ui/`
 * directly from `console/package.json` (`uiEncapsulatedDependencies`), keeping depcruise,
 * ESLint, and Vitest architecture guards aligned on a single source of truth.
 */
export function readUiEncapsulatedPackages(consoleDir: string): string[] {
  const pkgJsonPath = path.join(consoleDir, 'package.json')
  const parsed = JSON.parse(fs.readFileSync(pkgJsonPath, 'utf8')) as {
    uiEncapsulatedDependencies?: string[]
  }
  return [...(parsed.uiEncapsulatedDependencies ?? [])].toSorted()
}

export function matchesPackageImport(specifier: string, packages: readonly string[]): boolean {
  return packages.some(pkg => specifier === pkg || specifier.startsWith(`${pkg}/`))
}

export function extractModuleSpecifiers(source: string): string[] {
  const specs: string[] = []
  const regex = /(?:import|export)\s+(?:[^'"]*?\s+from\s+)?['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]\s*\)/g
  let match: RegExpExecArray | null
  while ((match = regex.exec(source)) !== null) {
    const spec = match[1] || match[2]
    if (spec) specs.push(spec)
  }
  return specs
}
