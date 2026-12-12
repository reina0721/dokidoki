import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'
import { beforeAll, describe, expect, it } from 'vitest'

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

describe('Arch Guard 03: UI primitive encapsulation & zero @material/web/all.js barrel', () => {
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

  it('forbids naked <md-*> tags and direct primitive library imports outside packages/ui', () => {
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
        if (/from\s+['"](?:@material\/web|reka-ui|vue-directive-ripple|@tanstack\/vue-table|@tanstack\/vue-virtual)(?:\/[^'"]*)?['"]/.test(content)) {
          violations.push(`${path.relative(frontendDir, f)}: direct UI primitive library import outside packages/ui`)
        }
      }
    }
    expect(violations).toEqual([])
  })

  it('isolates vue-directive-ripple to packages/ui/src/motion-ripple and forbids dual-track button ripples or hand-rolled ripple engines', () => {
    const uiSrc = path.join(frontendDir, 'packages', 'ui', 'src')
    expect(fs.existsSync(path.join(uiSrc, 'motion-ripple', 'ripple-engine.ts'))).toBe(false)
    expect(fs.existsSync(path.join(uiSrc, 'motion-ripple', 'ripple.css'))).toBe(false)

    const violations: string[] = []
    for (const f of walkFiles(uiSrc)) {
      const rel = path.relative(frontendDir, f).replaceAll('\\', '/')
      const content = fs.readFileSync(f, 'utf8')
      if (!rel.startsWith('packages/ui/src/motion-ripple/') && /(?:import|from)\s+['"]vue-directive-ripple(?:\/[^'"]*)?['"]/.test(content)) {
        violations.push(`${rel}: vue-directive-ripple must only be imported inside packages/ui/src/motion-ripple/`)
      }
      if (/(?:@material\/web\/(?:button|iconbutton|chips|ripple)\/|<md-(?:filled-|filled-tonal-|elevated-|outlined-|text-)?button|<md-(?:filled-tonal-)?icon-button|<md-filter-chip|<md-ripple)/.test(content)) {
        violations.push(`${rel}: dual-track @material/web button/chip/ripple forbidden; use unified @dokidoki/ui v-ripple controls`)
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
