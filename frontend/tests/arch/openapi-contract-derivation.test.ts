import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const generatedPath = path.join(frontendRoot, 'packages', 'contracts-sdk', 'src', 'generated', 'openapi.d.ts')

const SHADOW_DTO_PATTERN =
  /\b(?:interface|type)\s+(?:ApiEnvelope|ApiResponse|BackendResponse|AuthSessionDTO|VideoDetailDTO|UserProfileDTO|RealtimeTicketDTO)\b/

export function findShadowDtoViolations(files: readonly { relPath: string; content: string }[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    if (file.relPath.startsWith('packages/contracts-sdk/')) continue
    if (SHADOW_DTO_PATTERN.test(file.content)) {
      violations.push(`${file.relPath}: hand-written shadow API DTO detected; derive from @dokidoki/contracts-sdk`)
    }
  }
  return violations
}

function collectConsumerSources(dir: string, out: { relPath: string; content: string }[] = []) {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.output', '.nitro', '.tanstack', 'dist', 'generated'].includes(entry.name)) continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      collectConsumerSources(full, out)
    } else if (/\.(ts|tsx)$/.test(entry.name) && !/\.test\.(ts|tsx)$/.test(entry.name)) {
      out.push({
        relPath: path.relative(frontendRoot, full).replaceAll('\\', '/'),
        content: fs.readFileSync(full, 'utf8'),
      })
    }
  }
  return out
}

describe('architecture guard: OpenAPI contract derivation', () => {
  it('ensures generated OpenAPI contract file exists and carries serverfull generation header', () => {
    expect(fs.existsSync(generatedPath)).toBe(true)
    const content = fs.readFileSync(generatedPath, 'utf8')
    expect(content).toContain('Auto-generated from backend/.cache/final-openapi.yaml')
    expect(content).toContain('export interface paths')
  })

  it('forbids hand-written shadow API DTO definitions outside packages/contracts-sdk', () => {
    const files = [
      ...collectConsumerSources(path.join(frontendRoot, 'packages', 'app-shell')),
      ...collectConsumerSources(path.join(frontendRoot, 'packages', 'domains')),
      ...collectConsumerSources(path.join(frontendRoot, 'apps')),
    ]
    expect(findShadowDtoViolations(files)).toEqual([])
  })

  it('negative control: catches hand-written shadow DTOs in consumer layers', () => {
    const violations = findShadowDtoViolations([
      { relPath: 'packages/domains/feed/src/types.ts', content: 'export interface VideoDetailDTO { id: string }' },
      { relPath: 'apps/web/src/dto.ts', content: 'export type ApiEnvelope = { code: number }' },
    ])
    expect(violations).toHaveLength(2)
  })
})
