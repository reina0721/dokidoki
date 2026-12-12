import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'
import { beforeAll, describe, expect, it } from 'vitest'
import {
  extractModuleSpecifiers,
  matchesPackageImport,
  readUiEncapsulatedPackages,
} from './helpers/ui-encapsulation-deps.ts'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

function walkFiles(dir: string, exts = ['.ts', '.mts', '.js', '.mjs', '.vue']): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === '.nuxt' || entry.name === '.output' || entry.name === 'dist') {
      continue
    }
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      out.push(...walkFiles(full, exts))
    } else if (exts.some(ext => entry.name.endsWith(ext))) {
      out.push(full)
    }
  }
  return out
}

// `@material/material-color-utilities` is pure HCT math permitted only inside `@dokidoki/ui`;
// all encapsulated UI dependencies of `@dokidoki/ui` are derived dynamically from `packages/ui/package.json`.
describe('Arch Guard 03: UI deep-module encapsulation & unified tactile physics boundary', () => {
  const uiPrivatePackages = readUiEncapsulatedPackages(frontendDir)
  const eslint = new ESLint({
    cwd: frontendDir,
    overrideConfigFile: path.join(frontendDir, 'internal/lint-config/eslint.config.mjs'),
  })
  beforeAll(async () => {
    await eslint.calculateConfigForFile('layers/platform/shell/Controls.vue')
  }, 60_000)

  it('requires semantic components for application controls', async () => {
    const [result] = await eslint.lintText(`
      <template>
        <button>Save</button>
        <select />
        <textarea />
        <input type="date" />
        <DkElevatedCard role="button" />
        <DkButton>Save</DkButton>
        <input type="file" />
        <a href="/login">Login</a>
      </template>`, { filePath: 'layers/platform/shell/Controls.vue' })
    const violations = result.messages.filter(m => m.ruleId === 'dokidoki-arch/no-native-controls')
    expect(violations.map(m => m.line)).toEqual([3, 4, 5, 6, 7])
  })

  it('requires a keyboard action for clickable cards, rows and virtual tables', async () => {
    const [result] = await eslint.lintText(`
      <template>
        <DkDataTable @row-click="inspect" />
        <DkStatCard @click="inspect" />
        <DkTonalRow @click="inspect" />
        <DkElevatedCard @click="inspect" />
        <DkDataTable :row-action-label="label" @row-click="inspect" />
        <DkStatCard :href="link" @click="navigate" />
        <DkTonalRow interactive @click="inspect" />
        <DkElevatedCard :interactive="canEdit" @click="inspect" />
        <DkDataTable />
      </template>`, { filePath: 'layers/platform/shell/Actions.vue' })
    expect(result.messages.filter(m => m.ruleId === 'dokidoki-arch/interactive-surface')
      .map(m => m.line)).toEqual([3, 4, 5, 6])
  })

  it('requires a name for a button rendered with just an icon', async () => {
    const [result] = await eslint.lintText(`
      <template>
        <DkButton icon="trash" />
        <DkButton icon="trash">{{ action }}</DkButton>
        <DkButton icon="trash" :aria-label="action" />
        <DkIconButton icon="trash" :label="action" />
      </template>`, { filePath: 'layers/platform/shell/Actions.vue' })
    expect(result.messages.filter(m => m.messageId === 'iconName').map(m => m.line)).toEqual([3])
  })

  it('forbids naked <md-*> tags and direct imports of any @dokidoki/ui encapsulated dependency outside packages/ui', () => {
    const roots = [
      path.join(frontendDir, 'apps'),
      path.join(frontendDir, 'layers'),
      path.join(frontendDir, 'packages', 'kernel'),
      path.join(frontendDir, 'packages', 'contracts'),
      path.join(frontendDir, 'packages', 'config'),
      path.join(frontendDir, 'packages', 'api-sdk'),
    ]

    const violations: string[] = []
    for (const root of roots) {
      for (const f of walkFiles(root)) {
        const content = fs.readFileSync(f, 'utf8')
        if (f.endsWith('.vue') && /<md-[a-z0-9-]+[\s/>]/i.test(content)) {
          violations.push(`${path.relative(frontendDir, f)}: naked <md-*> tag outside packages/ui`)
        }
        for (const spec of extractModuleSpecifiers(content)) {
          if (matchesPackageImport(spec, uiPrivatePackages)) {
            violations.push(`${path.relative(frontendDir, f)}: direct encapsulated UI dependency import "${spec}" outside packages/ui`)
          }
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('keeps unified single-physics interactive feedback inside packages/ui without dual-track @material/web button/ripple splits', () => {
    const uiSrc = path.join(frontendDir, 'packages', 'ui', 'src')
    const violations: string[] = []
    for (const f of walkFiles(uiSrc)) {
      if (/\.(?:test|spec)\.[cm]?[jt]s$/.test(f)) continue
      const rel = path.relative(frontendDir, f).replaceAll('\\', '/')
      const content = fs.readFileSync(f, 'utf8')
      if (!rel.startsWith('packages/ui/src/motion-ripple/') && extractModuleSpecifiers(content).some(s => matchesPackageImport(s, ['vue-directive-ripple']))) {
        violations.push(`${rel}: ripple engine dependency must stay isolated to packages/ui/src/motion-ripple/`)
      }
      if (/(?:@material\/web\/(?:button|iconbutton|chips|ripple)\/|<md-(?:filled-|filled-tonal-|elevated-|outlined-|text-)?button|<md-(?:filled-tonal-)?icon-button|<md-filter-chip|<md-ripple)/.test(content)) {
        violations.push(`${rel}: dual-track @material/web button/chip/ripple breaks unified tactile physics`)
      }
    }
    expect(violations).toEqual([])
  })

  it('forbids importing @material/web/all.js anywhere in the monorepo', () => {
    const allFiles = [
      ...walkFiles(path.join(frontendDir, 'packages')),
      ...walkFiles(path.join(frontendDir, 'layers')),
      ...walkFiles(path.join(frontendDir, 'apps')),
    ]
    const violations: string[] = []
    for (const f of allFiles) {
      const content = fs.readFileSync(f, 'utf8')
      if (/(?:import|from|require)\s*\(?\s*['"]@material\/web\/all(?:\.js)?['"]/.test(content)) {
        violations.push(`${path.relative(frontendDir, f)}: forbidden @material/web/all barrel import`)
      }
    }
    expect(violations).toEqual([])
  })
})
