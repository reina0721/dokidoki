import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const consoleDir = path.resolve(archDir, '../..')
const backendDir = path.resolve(consoleDir, '../backend')

export interface OpenApiOperationMeta {
  readonly method: string
  readonly path: string
  readonly security: readonly string[]
  readonly bearerOnly: boolean
}

export interface ConsoleApiCallSite {
  readonly file: string
  readonly line: number
  readonly method: string
  readonly rawPath: string
  readonly normalizedKey: string
  readonly highSec: boolean
}

const HTTP_METHODS = new Set(['get', 'post', 'put', 'patch', 'delete', 'head', 'options'])

export function normalizeRouteTemplate(rawPath: string): string {
  return rawPath
    .replace(/\$\{[^}]+\}/g, '{}')
    .replace(/\{[^}]+\}/g, '{}')
    .replace(/\?.*$/, '')
}

/**
 * Parses OpenAPI 3.1 YAML paths and per-operation `security` blocks without external YAML dependencies.
 */
export function parseOpenApiOperations(yamlText: string): Map<string, OpenApiOperationMeta> {
  const operations = new Map<string, OpenApiOperationMeta>()
  const lines = yamlText.split(/\r?\n/)
  let inPaths = false
  let currentPath: string | null = null
  let currentMethod: string | null = null
  let inSecurity = false
  let currentSecurity: string[] = []

  const flush = () => {
    if (!currentPath || !currentMethod) return
    const method = currentMethod.toUpperCase()
    const hasBearer = currentSecurity.includes('bearerAuth')
    const hasCookie = currentSecurity.includes('sessionCookie')
    operations.set(`${method} ${normalizeRouteTemplate(currentPath)}`, {
      method,
      path: currentPath,
      security: [...currentSecurity],
      bearerOnly: hasBearer && !hasCookie,
    })
  }

  for (const line of lines) {
    if (/^paths:\s*$/.test(line)) {
      inPaths = true
      continue
    }
    if (inPaths && /^[a-zA-Z0-9_-]+:/.test(line)) {
      flush()
      currentPath = null
      currentMethod = null
      inPaths = false
      continue
    }
    if (!inPaths) continue

    const pathMatch = line.match(/^ {2}(\/[^:]+):\s*$/)
    if (pathMatch?.[1]) {
      flush()
      currentPath = pathMatch[1]
      currentMethod = null
      inSecurity = false
      currentSecurity = []
      continue
    }

    const methodMatch = line.match(/^ {4}([a-z]+):\s*$/)
    if (methodMatch?.[1] && HTTP_METHODS.has(methodMatch[1])) {
      flush()
      currentMethod = methodMatch[1]
      inSecurity = false
      currentSecurity = []
      continue
    }

    if (!currentMethod) continue
    if (/^ {6}security:\s*\[\]\s*$/.test(line)) {
      inSecurity = false
      currentSecurity = ['PUBLIC']
      continue
    }
    if (/^ {6}security:\s*$/.test(line)) {
      inSecurity = true
      continue
    }
    if (inSecurity) {
      const secItem = line.match(/^ {8}-\s*([A-Za-z0-9_]+):/) ?? line.match(/^ {10}([A-Za-z0-9_]+):/)
      if (secItem?.[1]) {
        currentSecurity.push(secItem[1])
      } else if (/^ {6}[a-zA-Z0-9_-]+:/.test(line)) {
        inSecurity = false
      }
    }
  }
  flush()
  return operations
}

function findOpenParenAfterCall(src: string, startIdx: number): number {
  let angleDepth = 0
  for (let i = startIdx; i < src.length; i++) {
    const ch = src[i]
    if (ch === '<') angleDepth++
    else if (ch === '>') angleDepth--
    else if (ch === '(' && angleDepth === 0) return i
  }
  return -1
}

function extractBalancedCallBody(src: string, openParenIdx: number): string {
  let depth = 0
  let quote: string | null = null
  for (let i = openParenIdx; i < src.length; i++) {
    const ch = src[i]
    if (quote) {
      if (ch === '\\') {
        i++
        continue
      }
      if (ch === quote) quote = null
      continue
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      quote = ch
      continue
    }
    if (ch === '(') depth++
    else if (ch === ')') {
      depth--
      if (depth === 0) return src.slice(openParenIdx + 1, i)
    }
  }
  return ''
}

export function scanConsoleApiCalls(relFile: string, source: string): ConsoleApiCallSite[] {
  const calls: ConsoleApiCallSite[] = []

  const clientRe = /client\.(requestData|requestList|request|downloadVerifiedStream|requestRaw)\b/g
  let m: RegExpExecArray | null
  while ((m = clientRe.exec(source)) !== null) {
    const openIdx = findOpenParenAfterCall(source, m.index + m[0].length)
    if (openIdx < 0) continue
    const callArgs = extractBalancedCallBody(source, openIdx)
    const pathMatch = callArgs.match(/^\s*(['"`])(\/api\/v1\/[^'"`]+)\1([\s\S]*)$/)
    if (!pathMatch?.[2]) continue
    const rest = pathMatch[3] ?? ''
    // Skip dynamic string concatenation such as '/api/v1/admin/bi/' + key
    if (rest.trimStart().startsWith('+')) continue
    const rawPath = pathMatch[2]
    const methodMatch = rest.match(/\bmethod:\s*['"]([A-Z]+)['"]/)
    const method = methodMatch?.[1] ?? 'GET'
    const highSec = /\bhighSec:\s*true\b/.test(rest)
    const line = source.slice(0, m.index).split(/\r?\n/).length
    calls.push({
      file: relFile,
      line,
      method,
      rawPath,
      normalizedKey: `${method} ${normalizeRouteTemplate(rawPath)}`,
      highSec,
    })
  }

  const pagedRe = /\busePagedQuery\b/g
  while ((m = pagedRe.exec(source)) !== null) {
    const openIdx = findOpenParenAfterCall(source, m.index + m[0].length)
    if (openIdx < 0) continue
    const callArgs = extractBalancedCallBody(source, openIdx)
    const pm = callArgs.match(/\bpath:\s*(['"`])(\/api\/v1\/[^'"`]+)\1/)
    if (!pm?.[2]) continue
    const rawPath = pm[2]
    const highSec = /\bhighSec:\s*true\b/.test(callArgs)
    const line = source.slice(0, m.index).split(/\r?\n/).length
    calls.push({
      file: relFile,
      line,
      method: 'GET',
      rawPath,
      normalizedKey: `GET ${normalizeRouteTemplate(rawPath)}`,
      highSec,
    })
  }

  return calls
}

export function auditRouteAndHighSecParity(
  calls: readonly ConsoleApiCallSite[],
  openApiOps: ReadonlyMap<string, OpenApiOperationMeta>,
): {
  ghostRoutes: string[]
  missingHighSec: string[]
  extraHighSec: string[]
} {
  const ghostRoutes: string[] = []
  const missingHighSec: string[] = []
  const extraHighSec: string[] = []

  for (const call of calls) {
    const op = openApiOps.get(call.normalizedKey)
    if (!op) {
      ghostRoutes.push(`${call.file}:${call.line} ${call.method} ${call.rawPath}`)
      continue
    }
    if (op.bearerOnly && !call.highSec) {
      missingHighSec.push(`${call.file}:${call.line} ${call.method} ${call.rawPath} (OpenAPI ${op.method} ${op.path} requires bearerAuth only)`)
    } else if (!op.bearerOnly && call.highSec) {
      extraHighSec.push(`${call.file}:${call.line} ${call.method} ${call.rawPath} (OpenAPI ${op.method} ${op.path} allows ${op.security.join(', ')})`)
    }
  }

  return { ghostRoutes, missingHighSec, extraHighSec }
}

function walkSourceFiles(dir: string, out: string[] = []): string[] {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (entry.name === 'tests' || entry.name === 'node_modules') continue
      walkSourceFiles(full, out)
    } else if (entry.name.endsWith('.ts') || entry.name.endsWith('.vue')) {
      out.push(full)
    }
  }
  return out
}

function loadMergedOpenApiOperations(): Map<string, OpenApiOperationMeta> {
  const finalSpecPath = path.join(backendDir, '.cache', 'final-openapi.yaml')
  if (fs.existsSync(finalSpecPath)) {
    return parseOpenApiOperations(fs.readFileSync(finalSpecPath, 'utf8'))
  }

  // Fallback for fresh checkouts before `.cache/final-openapi.yaml` is exported
  const merged = new Map<string, OpenApiOperationMeta>()
  const extDir = path.join(backendDir, 'extensions')
  const walkYaml = (dir: string) => {
    if (!fs.existsSync(dir)) return
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name)
      if (entry.isDirectory()) walkYaml(full)
      else if (entry.name === 'openapi.yaml') {
        for (const [k, v] of parseOpenApiOperations(fs.readFileSync(full, 'utf8'))) {
          merged.set(k, v)
        }
      }
    }
  }
  walkYaml(extDir)
  return merged
}

describe('Arch Guard 11: OpenAPI route existence & RequireBearerOnly High-Sec parity', () => {
  it('catches ghost endpoints, missing highSec flags, and bogus highSec flags (negative control)', () => {
    const sampleSpec = parseOpenApiOperations(`
openapi: 3.1.0
paths:
  /api/v1/admin/runtime-config/stores/probe:
    post:
      security:
        - bearerAuth: []
  /api/v1/admin/runtime-config/topology:
    get:
      security:
        - bearerAuth: []
        - sessionCookie: []
components: {}
`)

    const badSource = `
      client.requestData('/api/v1/admin/runtime-config/stores/probe', { method: 'POST', body })
      client.requestData('/api/v1/admin/runtime-config/topology', { highSec: true })
      client.requestData('/api/v1/admin/runtime-config/ghost-endpoint', { method: 'DELETE', highSec: true })
    `
    const calls = scanConsoleApiCalls('domains/sample/api.ts', badSource)
    const report = auditRouteAndHighSecParity(calls, sampleSpec)
    expect(report.missingHighSec).toHaveLength(1)
    expect(report.missingHighSec[0]).toContain('/stores/probe')
    expect(report.extraHighSec).toHaveLength(1)
    expect(report.extraHighSec[0]).toContain('/topology')
    expect(report.ghostRoutes).toHaveLength(1)
    expect(report.ghostRoutes[0]).toContain('/ghost-endpoint')
  })

  it('verifies 100% of Console /api/v1/* calls match backend OpenAPI routes and exact High-Sec security parity', () => {
    const openApiOps = loadMergedOpenApiOperations()
    expect(
      openApiOps.size,
      'Expected backend OpenAPI specification to be readable alongside console/',
    ).toBeGreaterThan(800)

    const files = [
      ...walkSourceFiles(path.join(consoleDir, 'domains')),
      ...walkSourceFiles(path.join(consoleDir, 'platform')),
    ]
    const allCalls: ConsoleApiCallSite[] = []
    for (const file of files) {
      const rel = path.relative(consoleDir, file).replaceAll('\\', '/')
      allCalls.push(...scanConsoleApiCalls(rel, fs.readFileSync(file, 'utf8')))
    }

    expect(allCalls.length).toBeGreaterThan(250)

    const report = auditRouteAndHighSecParity(allCalls, openApiOps)
    expect(report.ghostRoutes, 'Ghost /api/v1/* calls not present in backend OpenAPI').toEqual([])
    expect(report.missingHighSec, 'RequireBearerOnly routes missing { highSec: true }').toEqual([])
    expect(report.extraHighSec, 'Non-High-Sec routes erroneously marked { highSec: true }').toEqual([])
  })
})
