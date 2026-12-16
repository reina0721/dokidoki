import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')

function loadOpenApiSchemaNames(): Set<string> {
  const openapiSource = fs.readFileSync(
    path.join(consoleDir, 'sdk', 'generated', 'openapi.d.ts'),
    'utf8',
  )
  const schemasStart = openapiSource.indexOf('    schemas: {')
  const responsesStart = openapiSource.indexOf('    responses:', schemasStart)
  const block = openapiSource.slice(schemasStart, responsesStart > schemasStart ? responsesStart : undefined)
  const names = new Set<string>()
  for (const m of block.matchAll(/^\s{8}([A-Za-z0-9_]+):/gm)) {
    if (m[1]) names.add(m[1])
  }
  return names
}

/**
 * Detects hand-copied shadow DTO declarations in domain contract/API modules:
 * any exported `interface Foo { ... }` or `type Foo = { ... }` whose name matches an existing
 * OpenAPI schema in `sdk/generated/openapi.d.ts` without deriving from `components['schemas']` / `ApiSchemas`.
 */
export function detectShadowOpenApiDtos(
  relPath: string,
  source: string,
  openApiSchemas: ReadonlySet<string>,
): string[] {
  const violations: string[] = []
  const derivesFromOpenApi = /\b(?:components|ApiComponents)\s*\[\s*['"]schemas['"]\s*\]/.test(source)
  if (!derivesFromOpenApi) {
    violations.push(
      `${relPath}: domain contract/API module must derive backend DTOs from OpenAPI components['schemas'] via ~/sdk`,
    )
  }

  for (const m of source.matchAll(/export\s+(?:interface\s+([A-Za-z0-9_]+)\s*\{|type\s+([A-Za-z0-9_]+)\s*=\s*\{)/g)) {
    const typeName = m[1] || m[2]
    if (typeName && openApiSchemas.has(typeName)) {
      violations.push(
        `${relPath}: hand-copied shadow DTO "${typeName}" duplicates OpenAPI components['schemas']['${typeName}']`,
      )
    }
  }

  return violations
}

describe('Arch Guard 10: Compile-time OpenAPI contract derivation across all domains', () => {
  const openApiSchemas = loadOpenApiSchemaNames()

  const domainContractModules = [
    'platform/auth/composables/useAuth.ts',
    'domains/overview/composables/useOverviewQueries.ts',
    'domains/identity/api/identityApi.ts',
    'domains/site/types/site.ts',
    'domains/moderation/composables/moderationTypes.ts',
    'domains/video/api/videoApi.ts',
    'domains/community/api/communityApi.ts',
    'domains/commerce/types/commerce.ts',
  ] as const

  it('loads 1,000+ OpenAPI schema names from sdk/generated/openapi.d.ts and catches hand-copied shadow DTOs (negative control)', () => {
    expect(openApiSchemas.size).toBeGreaterThan(1000)
    expect(openApiSchemas.has('RuntimeConfigSchema')).toBe(true)

    const shadowViolations = detectShadowOpenApiDtos(
      'domains/sample/types.ts',
      `export type RuntimeConfigSchema = { namespace: string; owner: string }`,
      openApiSchemas,
    )
    expect(shadowViolations).toHaveLength(2)

    const cleanDerivation = detectShadowOpenApiDtos(
      'domains/sample/types.ts',
      `import type { components } from '~/sdk'\ntype ApiSchemas = components['schemas']\nexport type RuntimeConfigSchema = ApiSchemas['RuntimeConfigSchema']`,
      openApiSchemas,
    )
    expect(cleanDerivation).toEqual([])
  })

  it('verifies all 7 console domains derive backend DTOs from OpenAPI schemas via ~/sdk without shadow DTO copies', () => {
    const violations: string[] = []
    for (const rel of domainContractModules) {
      const fullPath = path.join(consoleDir, rel)
      expect(fs.existsSync(fullPath), `Missing domain contract module ${rel}`).toBe(true)
      const src = fs.readFileSync(fullPath, 'utf8')
      violations.push(...detectShadowOpenApiDtos(rel, src, openApiSchemas))
    }
    expect(violations).toEqual([])
  })
})
