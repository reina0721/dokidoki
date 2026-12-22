import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')

export interface SourceFileEntry {
  readonly relPath: string
  readonly content: string
}

function walkSourceFiles(dir: string, root: string, out: SourceFileEntry[] = []): SourceFileEntry[] {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.output', '.nitro', '.tanstack', 'dist', 'generated'].includes(entry.name)) {
      continue
    }
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      walkSourceFiles(full, root, out)
    } else if (/\.(ts|tsx)$/.test(entry.name) && !/\.test\.(ts|tsx)$/.test(entry.name) && entry.name !== 'routeTree.gen.ts') {
      out.push({
        relPath: path.relative(root, full).replaceAll('\\', '/'),
        content: fs.readFileSync(full, 'utf8'),
      })
    }
  }
  return out
}

function extractImportSpecifiers(source: string): string[] {
  const specs: string[] = []
  const staticImport = /(?:import|export)\s+(?:type\s+)?(?:[\s\S]*?\s+from\s+)?['"]([^'"]+)['"]/g
  const dynamicImport = /import\(\s*['"]([^'"]+)['"]\s*\)/g
  for (const match of source.matchAll(staticImport)) {
    if (match[1]) specs.push(match[1])
  }
  for (const match of source.matchAll(dynamicImport)) {
    if (match[1]) specs.push(match[1])
  }
  return specs
}

export function findBoundaryViolations(files: readonly SourceFileEntry[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    const specs = extractImportSpecifiers(file.content)
    for (const spec of specs) {
      if (file.relPath.startsWith('packages/') && (spec.includes('/apps/') || spec === '@dokidoki/web' || spec.startsWith('@dokidoki/web/'))) {
        violations.push(`${file.relPath}: packages/* must not import host apps/* (${spec})`)
      }
      if (file.relPath.startsWith('packages/host-ports/')) {
        if (/^(react|react-dom|@base-ui\/react|motion|@tanstack\/|@dokidoki\/(contracts-sdk|i18n|design-system|app-shell|domain-))/.test(spec)) {
          violations.push(`${file.relPath}: host-ports must stay pure & React-free (${spec})`)
        }
      }
      if (file.relPath.startsWith('packages/contracts-sdk/')) {
        if (/^(react|react-dom|@base-ui\/react|motion|lucide-react|@dokidoki\/(i18n|design-system|app-shell|domain-))/.test(spec)) {
          violations.push(`${file.relPath}: contracts-sdk must stay view-framework-free (${spec})`)
        }
      }
      if (file.relPath.startsWith('packages/design-system/')) {
        if (/^@dokidoki\/(contracts-sdk|app-shell|domain-)/.test(spec)) {
          violations.push(`${file.relPath}: design-system must not depend on SDK, app-shell, or domains (${spec})`)
        }
      }
      if (file.relPath.startsWith('packages/app-shell/')) {
        if (spec.startsWith('@dokidoki/domain-') || /packages\/domains\//.test(spec)) {
          violations.push(`${file.relPath}: app-shell must not import business domains (${spec})`)
        }
      }
      const domainMatch = /^packages\/domains\/([^/]+)\//.exec(file.relPath)
      if (domainMatch) {
        const currentDomain = domainMatch[1]
        const siblingPathMatch = /domains\/([^/]+)\//.exec(spec)
        const siblingPkgMatch = /^@dokidoki\/domain-([^/]+)/.exec(spec)
        const targetDomain = siblingPathMatch?.[1] ?? siblingPkgMatch?.[1]
        if (targetDomain && targetDomain !== currentDomain) {
          violations.push(`${file.relPath}: cross-domain import forbidden (${currentDomain} -> ${targetDomain})`)
        }
      }
    }
  }
  return violations
}

describe('architecture guard: unidirectional layer and domain isolation boundaries', () => {
  it('enforces zero boundary violations across frontend packages and apps', () => {
    const files = [
      ...walkSourceFiles(path.join(frontendRoot, 'packages'), frontendRoot),
      ...walkSourceFiles(path.join(frontendRoot, 'apps'), frontendRoot),
    ]
    expect(findBoundaryViolations(files)).toEqual([])
  })

  it('negative control: catches reverse app imports, React in contracts-sdk, and cross-domain imports', () => {
    const badFiles: SourceFileEntry[] = [
      { relPath: 'packages/design-system/src/bad.ts', content: `import { x } from '@dokidoki/web'` },
      { relPath: 'packages/contracts-sdk/src/bad.ts', content: `import { useState } from 'react'` },
      { relPath: 'packages/host-ports/src/bad.ts', content: `import { Button } from '@dokidoki/design-system'` },
      { relPath: 'packages/app-shell/src/bad.ts', content: `import { Feed } from '@dokidoki/domain-feed'` },
      { relPath: 'packages/domains/feed/src/bad.ts', content: `import { Studio } from '@dokidoki/domain-studio'` },
    ]
    const found = findBoundaryViolations(badFiles)
    expect(found).toHaveLength(5)
  })
})
