import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')

const FORBIDDEN_HOST_GLOBALS: readonly { name: string; regex: RegExp }[] = [
  { name: 'localStorage', regex: /\blocalStorage\b/ },
  { name: 'sessionStorage', regex: /\bsessionStorage\b/ },
  { name: 'document.cookie', regex: /\bdocument\.cookie\b/ },
  { name: 'navigator.mediaSession', regex: /\bnavigator\.mediaSession\b/ },
  { name: 'SharedWorker', regex: /\bSharedWorker\b/ },
]

function stripJsComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
}

export function findHostIsolationViolations(files: readonly { relPath: string; content: string }[]): string[] {
  const violations: string[] = []
  for (const file of files) {
    const code = stripJsComments(file.content)
    // contracts-sdk must never rely on SharedWorker (Android WebView lacks it)
    if (file.relPath.startsWith('packages/contracts-sdk/')) {
      if (/\bSharedWorker\b/.test(code)) {
        violations.push(`${file.relPath}: SharedWorker is forbidden for Android WebView compatibility`)
      }
      continue
    }

    // app-shell, domains, media-stage, upload-and-drafts must consume HostPorts instead of raw globals
    if (/^packages\/(?:app-shell|domains|media-stage|upload-and-drafts)\//.test(file.relPath)) {
      for (const rule of FORBIDDEN_HOST_GLOBALS) {
        if (rule.regex.test(code)) {
          violations.push(`${file.relPath}: direct platform global "${rule.name}" is forbidden; route via @dokidoki/host-ports`)
        }
      }
    }
  }
  return violations
}

function collectSources(dir: string, out: { relPath: string; content: string }[] = []) {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.output', '.nitro', '.tanstack', 'dist', 'generated'].includes(entry.name)) continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      collectSources(full, out)
    } else if (/\.(ts|tsx)$/.test(entry.name) && !/\.test\.(ts|tsx)$/.test(entry.name)) {
      out.push({
        relPath: path.relative(frontendRoot, full).replaceAll('\\', '/'),
        content: fs.readFileSync(full, 'utf8'),
      })
    }
  }
  return out
}

export function findHostPortsDocParityViolations(
  portsSource: string,
  domainDoc: string,
  agentsDoc: string,
): string[] {
  const violations: string[] = []
  const ifaceMatch = portsSource.match(/export\s+interface\s+HostPorts\s*\{([\s\S]*?)\}/)
  if (!ifaceMatch) {
    return ['packages/host-ports/src/ports/index.ts: missing export interface HostPorts']
  }
  const portTypes = [...(ifaceMatch[1] ?? '').matchAll(/readonly\s+\w+\s*:\s*(\w+Port)\b/g)].map(
    m => m[1] ?? '',
  )
  const expectedCount = portTypes.length
  for (const portType of portTypes) {
    if (!domainDoc.includes(portType)) {
      violations.push(`docs/architecture/domain-isolation-and-contracts.md: missing documented port ${portType}`)
    }
  }
  if (!agentsDoc.includes(`${expectedCount}`)) {
    violations.push(`frontend/AGENTS.md: expected HostPorts count (${expectedCount}) not reflected in docs`)
  }
  return violations
}

describe('architecture guard: host-ports isolation & SharedWorker ban', () => {
  it('ensures business packages and contracts-sdk respect HostPorts and avoid SharedWorker', () => {
    const files = collectSources(path.join(frontendRoot, 'packages'))
    expect(findHostIsolationViolations(files)).toEqual([])
  })

  it('keeps HostPorts interface members synchronized with frontend/AGENTS.md and domain-isolation-and-contracts.md', () => {
    const portsSource = fs.readFileSync(
      path.join(frontendRoot, 'packages', 'host-ports', 'src', 'ports', 'index.ts'),
      'utf8',
    )
    const domainDoc = fs.readFileSync(
      path.join(frontendRoot, 'docs', 'architecture', 'domain-isolation-and-contracts.md'),
      'utf8',
    )
    const agentsDoc = fs.readFileSync(path.join(frontendRoot, 'AGENTS.md'), 'utf8')
    expect(findHostPortsDocParityViolations(portsSource, domainDoc, agentsDoc)).toEqual([])
  })

  it('negative control: catches direct localStorage, document.cookie, mediaSession, SharedWorker, and HostPorts doc drift', () => {
    const violations = findHostIsolationViolations([
      { relPath: 'packages/app-shell/src/leak.ts', content: 'const x = localStorage.getItem("k")' },
      { relPath: 'packages/domains/player/src/leak.ts', content: 'navigator.mediaSession.metadata = null' },
      { relPath: 'packages/domains/auth/src/leak.ts', content: 'document.cookie = "a=b"' },
      { relPath: 'packages/contracts-sdk/src/realtime/bad.ts', content: 'new SharedWorker("w.js")' },
    ])
    expect(violations).toHaveLength(4)

    expect(
      findHostPortsDocParityViolations(
        'export interface HostPorts { readonly a: AlphaPort; readonly b: BetaPort }',
        'Only AlphaPort is documented here.',
        'Contains 9 ports.',
      ),
    ).toHaveLength(2)
  })
})
