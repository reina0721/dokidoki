import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const archDir = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(archDir, '../..')

describe('Arch Guard 07: UI adapter swappability surface & borderless surface token hygiene', () => {
  it('ensures packages/ui/src/index.ts exports only semantic Dk* abstractions with zero raw adapter type leaks', () => {
    const indexPath = path.join(frontendDir, 'packages', 'ui', 'src', 'index.ts')
    const content = fs.readFileSync(indexPath, 'utf8')
    expect(content).not.toMatch(/from\s+['"]@material\/web/)
    expect(content).not.toMatch(/from\s+['"]reka-ui/)
    expect(content).not.toMatch(/from\s+['"]vue-directive-ripple/)
    expect(content).not.toMatch(/from\s+['"]@tanstack\/vue-table/)
    expect(content).not.toMatch(/from\s+['"]@tanstack\/vue-virtual/)
    expect(content).not.toMatch(/export\s+\*\s+from\s+['"]\.\/overlays-adapter/)
    expect(content).not.toMatch(/export\s+\*\s+from\s+['"]\.\/material-adapter/)
  })

  it('ensures core card & canvas components keep borderless MD3 elevation defaults (no decorative 1px borders)', () => {
    const cardPath = path.join(frontendDir, 'packages', 'ui', 'src', 'components', 'DkElevatedCard.vue')
    const canvasPath = path.join(frontendDir, 'packages', 'ui', 'src', 'components', 'DkInsetCanvas.vue')
    expect(fs.readFileSync(cardPath, 'utf8')).not.toMatch(/border\s*:\s*1px\s+solid/i)
    expect(fs.readFileSync(canvasPath, 'utf8')).not.toMatch(/border\s*:\s*1px\s+solid/i)
  })
})
