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

export function detectDualEngineViolations(relPath: string, content: string): string[] {
  const violations: string[] = []
  if (relPath.endsWith('.vue') && /<md-[a-z0-9-]+[\s/>]/i.test(content)) {
    violations.push(`${relPath}: legacy <md-*> Shadow DOM custom element breaks single-engine UI architecture`)
  }
  if (extractModuleSpecifiers(content).some(spec => matchesPackageImport(spec, ['@material/web']))) {
    violations.push(`${relPath}: @material/web import breaks unified Vue + Reka UI architecture`)
  }
  return violations
}

// `@material/material-color-utilities` is pure HCT math permitted only inside `@dokidoki/ui`;
// all encapsulated UI dependencies of `@dokidoki/ui` are derived dynamically from `packages/ui/package.json`.
describe('Arch Guard 03: UI deep-module encapsulation & unified single-engine physics boundary', () => {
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

  it('forbids raw v-ripple directives and tactile physics classes in consumer apps/ and layers/ (with red-light negative control)', async () => {
    const [neg] = await eslint.lintText(
      `<script setup lang="ts">\nimport { vRipple } from '@dokidoki/ui'\n</script>\n<template>\n  <a v-ripple class="dk-action-surface" href="/x">Go</a>\n</template>`,
      { filePath: 'layers/platform/shell/RawLink.vue' },
    )
    const rippleViolations = neg.messages.filter(m => m.ruleId === 'dokidoki-arch/no-raw-ripple-in-consumers')
    expect(rippleViolations).toHaveLength(3)
  })

  it('forbids direct imports of any @dokidoki/ui encapsulated dependency outside packages/ui', () => {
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
        for (const spec of extractModuleSpecifiers(content)) {
          if (matchesPackageImport(spec, uiPrivatePackages)) {
            violations.push(`${path.relative(frontendDir, f)}: direct encapsulated UI dependency import "${spec}" outside packages/ui`)
          }
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('enforces single-engine Vue + Reka UI primitives and single ripple physics across the entire monorepo', async () => {
    // Red-light negative control check: verify guard catches both <md-*> tags and @material/web imports even inside packages/ui
    expect(
      detectDualEngineViolations(
        'packages/ui/src/components/Sample.vue',
        `<script setup>import '@material/web/dialog/dialog.js'</script><template><md-dialog open /></template>`,
      ),
    ).toHaveLength(2)
    const [lintNeg] = await eslint.lintText(
      `<template><md-dialog open /></template>`,
      { filePath: 'packages/ui/src/components/Sample.vue' },
    )
    expect(lintNeg.messages.some(m => m.ruleId === 'dokidoki-arch/no-raw-md-elements')).toBe(true)

    const allFiles = [
      ...walkFiles(path.join(frontendDir, 'packages')),
      ...walkFiles(path.join(frontendDir, 'layers')),
      ...walkFiles(path.join(frontendDir, 'apps')),
    ]
    const violations: string[] = []
    for (const f of allFiles) {
      if (/\.(?:test|spec)\.[cm]?[jt]s$/.test(f)) continue
      const rel = path.relative(frontendDir, f).replaceAll('\\', '/')
      const content = fs.readFileSync(f, 'utf8')
      violations.push(...detectDualEngineViolations(rel, content))
      if (
        rel.startsWith('packages/ui/src/')
        && !rel.startsWith('packages/ui/src/motion-ripple/')
        && extractModuleSpecifiers(content).some(s => matchesPackageImport(s, ['vue-directive-ripple']))
      ) {
        violations.push(`${rel}: ripple engine dependency must stay isolated to packages/ui/src/motion-ripple/`)
      }
    }
    expect(violations).toEqual([])
  })
})
