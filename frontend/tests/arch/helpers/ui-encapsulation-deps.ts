import fs from 'node:fs'
import path from 'node:path'

/**
 * Dynamically derives the third-party runtime dependencies encapsulated inside `@dokidoki/ui`
 * directly from `packages/ui/package.json` (excluding `@dokidoki/*` workspace contracts),
 * eliminating duplicated hardcoded package lists across architecture guards.
 */
export function readUiEncapsulatedPackages(frontendDir: string): string[] {
  const pkgJsonPath = path.join(frontendDir, 'packages', 'ui', 'package.json')
  const parsed = JSON.parse(fs.readFileSync(pkgJsonPath, 'utf8')) as {
    dependencies?: Record<string, string>
  }
  return Object.keys(parsed.dependencies ?? {})
    .filter(name => !name.startsWith('@dokidoki/'))
    .toSorted()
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
