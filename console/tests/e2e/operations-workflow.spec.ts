import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const topology = {
  topology: { clusterMode: 'single_node', version: 3, bindings: { config: 'control', groups: { content: 'data' } },
    stores: [{ id: 'control', driver: 'sqlite', kind: 'document', locality: 'embedded_local' },
      { id: 'data', driver: 'sqlite', kind: 'document', locality: 'embedded_local' }], slots: [] },
  cluster: { appliedSeq: 5, restartRequired: false },
}

async function selectSectionTab(page: Page, name: RegExp) {
  const group = page.locator('.dk-tabs-shell')
  await expect(group.locator('.dk-select-tool:visible, [role="tab"]:visible').first()).toBeVisible()
  const compact = group.locator('.dk-select-tool')
  if (await compact.isVisible()) {
    await compact.click()
    await page.getByRole('menuitemradio', { name }).click()
    return
  }
  await group.getByRole('tab', { name }).click()
}

async function mockHighSecElevated(page: Page) {
  const grant = { elevated: true, nonce: 'fixture', expiresAt: new Date(Date.now() + 300_000).toISOString() }
  await page.route('**/_console/high-sec/status', route => route.fulfill({ json: grant }))
}

test('read-only topology renders scoped bindings without management controls', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: ['observer'], permissions: ['admin.runtimeconfig.read'] },
    '/api/v1/admin/runtime-config/topology': topology,
  })
  await page.goto('/site/storage-topology')
  await expect(page.getByRole('heading', { name: 'Dynamic Storage Topology' })).toBeVisible()
  await expect(page.getByText('content', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save Bindings' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Start Migration' })).toHaveCount(0)
  await expect(page.locator('main textarea')).toHaveCount(0)
  await selectSectionTab(page, /Physical Stores/)
  await expect(page.getByRole('button', { name: 'Add Store' })).toHaveCount(0)
  await selectSectionTab(page, /Live Migrations/)
  await expect(page.getByRole('button', { name: 'Start Migration' })).toHaveCount(0)
})

test('support-only operator opening a placement deep link lands in tickets', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: ['support'], permissions: ['admin.support.manage'] },
  })
  const paths: string[] = []
  page.on('request', request => paths.push(new URL(request.url()).pathname))
  await page.goto('/site/operations?tab=placements')
  await expect(page.getByRole('tab', { name: /ticket/i })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: /placement/i })).toHaveCount(0)
  expect(paths).not.toContain('/api/v1/admin/site/placements')
})

test('binding changes are reviewed before a versioned write', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/admin/runtime-config/topology': topology })
  await mockHighSecElevated(page)
  const writes: unknown[] = []
  await page.route('**/api/v1/admin/runtime-config/bindings', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: topology.topology } })
  })
  await page.goto('/site/storage-topology')
  const group = page.getByRole('region', { name: 'Group overrides', exact: true })
  const save = page.getByRole('button', { name: 'Save Bindings' })
  await group.getByRole('button', { name: /add entry/i }).click()
  await expect(save).toBeDisabled()
  await group.getByRole('textbox').last().fill('content')
  await group.getByRole('combobox').last().click()
  await page.getByRole('option', { name: /data .*sqlite/ }).click()
  await expect(save).toBeDisabled()
  await group.getByRole('textbox').last().fill('archive')
  await save.click()
  const review = page.getByRole('alertdialog', { name: 'Save Bindings' })
  await expect(review).toBeVisible()
  await expect(page.getByText(/Apply changes to topology v3/)).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  expect(writes).toEqual([])
  await expect(review).toBeHidden()
  await save.click()
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0]).toMatchObject({ expectedVersion: 3, bindings: { config: 'control', groups: { content: 'data', archive: 'data' } } })
})

test('public quiz hydration cannot silently assign an answer or overwrite the bank', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/auth/entrance-quiz': { questions: [{ questionId: 'q1', prompt: 'Fixture question', options: ['First', 'Second'] }] },
  })
  const writes: unknown[] = []
  await page.route('**/api/v1/admin/auth/entrance-quiz', route => {
    const payload = route.request().postDataJSON()
    writes.push(payload)
    return route.fulfill({ json: { data: payload } })
  })
  await page.goto('/identity/admission')
  const save = page.getByRole('main').getByRole('button', { name: 'Save Question Bank' })
  await expect(page.getByRole('radio', { name: '#2', exact: true })).toBeVisible()
  await expect(save).toBeDisabled()
  await page.getByRole('radio', { name: '#2', exact: true }).click()
  await save.click()
  const review = page.getByRole('alertdialog', { name: 'Save Question Bank' })
  await expect(review).toBeVisible()
  await expect(page.getByText(/Replace the entire quiz bank/)).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  expect(writes).toEqual([])
  await expect(review).toBeHidden()
  await save.click()
  await page.getByRole('button', { name: 'Save Question Bank' }).last().click()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0]).toMatchObject({ questions: [{ correctIndex: 1 }] })
})

test('an incentives reader sees only the authorized settlement tab', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: ['finance_reader'], permissions: ['admin.commerce.incentives.read'] },
  })
  await page.goto('/commerce/settlement')
  await expect(page.getByRole('tab', { name: /Creator Incentives/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: /Refund Disputes|Wallet/ })).toHaveCount(0)
})

test('a cutover needs confirmation and cancellation makes no migration request', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/admin/runtime-config/topology': topology })
  const writes: string[] = []
  page.on('request', request => {
    if (request.method() !== 'GET' && request.url().includes('runtime-config/migrations')) writes.push(request.url())
  })
  await page.goto('/site/storage-topology')
  await selectSectionTab(page, /Live Migrations/)
  await page.getByRole('button', { name: 'Start Migration', exact: true }).click()
  const editor = page.getByRole('dialog', { name: 'Start Migration' })
  await expect(editor).toBeVisible()
  await page.getByRole('combobox', { name: 'Target Store', exact: true }).click()
  await page.getByRole('option', { name: /data .*sqlite/ }).click()
  const copy = page.getByRole('switch', { name: /Copy only/ })
  await expect(copy).toBeChecked()
  await copy.click()
  await page.getByRole('button', { name: 'Start Migration', exact: true }).last().click()
  await expect(page.getByText(/Move default to data/)).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  expect(writes).toEqual([])
})

test('locking the secrets inspector clears values and drops late reads', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await mockHighSecElevated(page)
  await page.route('**/_console/high-sec/lock', route => route.fulfill({ json: { elevated: false } }))
  await page.route('**/api/v1/admin/secrets/smtp', route => route.fulfill({ json: { data: { resource: 'smtp', values: { key: 'fixture-only-value' } } } }))
  let finish!: () => void
  const ready = new Promise<void>(resolve => { finish = resolve })
  await page.route('**/api/v1/admin/secrets/oauth', async route => {
    await ready
    await route.fulfill({ json: { data: { resource: 'oauth', values: { key: 'late-fixture' } } } }).catch(() => {})
  })
  await page.goto('/site/secrets')
  const lock = page.getByRole('button', { name: 'Lock Now' })
  await expect(lock).toBeVisible()
  await page.getByRole('button', { name: 'smtp', exact: true }).click()
  await page.getByRole('button', { name: 'Reveal', exact: true }).click()
  await expect(page.getByText('fixture-only-value')).toBeVisible()
  const reading = page.waitForRequest('**/api/v1/admin/secrets/oauth')
  await page.getByRole('button', { name: 'oauth', exact: true }).click()
  await reading
  const done = page.waitForEvent('requestfailed', { predicate: req => req.url().endsWith('/api/v1/admin/secrets/oauth') })
  try { await lock.click(); await done } finally { finish() }
  await expect(page.getByRole('button', { name: 'Reveal', exact: true })).toHaveCount(0)
  await expect(page.getByText('fixture-only-value')).toHaveCount(0)
})

test('advanced namespace edits submit only declared editable fields and the displayed revision', async ({ page }) => {
  const schema = { namespace: 'ops.example', owner: 'fixture', fields: [
    { key: 'limit', type: 'int', group: 'Limits', hotReload: true },
    { key: 'directory', type: 'string', lockedLocal: true, group: 'Bootstrap', hotReload: false },
  ] }
  const view = { namespace: schema.namespace, schema, version: 7, values: { limit: 2, directory: 'local' }, defaults: {} }
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/runtime-config/schemas': [schema],
    '/api/v1/admin/runtime-config/ops.example': view,
  })
  await mockHighSecElevated(page)
  const writes: unknown[] = []
  await page.route('**/api/v1/admin/runtime-config/ops.example', async route => {
    if (route.request().method() === 'PUT') writes.push(route.request().postDataJSON())
    await route.fulfill({ json: { data: view } })
  })
  await page.goto('/site/runtime-config')
  await expect(page.getByRole('heading', { name: 'Limits' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Bootstrap' })).toBeVisible()
  await page.getByRole('button', { name: 'JSON Editor' }).click()
  await page.getByRole('textbox', { name: 'Namespace Values (JSON)' }).fill(JSON.stringify({ limit: 4, directory: 'changed', unknownField: 1 }))
  await page.getByRole('button', { name: 'Save Configuration' }).click()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes).toEqual([{ expectedVersion: 7, values: { limit: 4 } }])
})

test('runtime config tabs stay anchored when switching between editor modes and revisions', async ({ page }) => {
  const schema = { namespace: 'analytics', owner: 'domains.analytics', fields: [
    { key: 'enabled', type: 'bool', group: 'General settings', hotReload: true },
    { key: 'rollupIntervalMinutes', type: 'int', group: 'General settings', hotReload: true, min: 5, max: 1440 },
  ] }
  const view = { namespace: schema.namespace, schema, version: 0, values: { enabled: true, rollupIntervalMinutes: 30 }, defaults: {} }
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/runtime-config/schemas': [schema],
    '/api/v1/admin/runtime-config/analytics': view,
    '/api/v1/admin/runtime-config/analytics/revisions': [],
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/site/runtime-config')
  await expect(page.locator('.dk-tabs-shell .dk-tabs__indicator')).toBeVisible()
  const measure = () => page.evaluate(() => {
    const rect = (sel: string) => {
      const { x, y, width, height } = document.querySelector(sel)!.getBoundingClientRect()
      return { x, y, width, height }
    }
    return { header: rect('.dk-rc-main__header'), shell: rect('.dk-tabs-shell'), track: rect('.dk-tabs-track') }
  })
  const initial = await measure()
  expect(Math.abs(initial.shell.width - initial.track.width)).toBeLessThanOrEqual(1)
  await page.getByRole('button', { name: 'JSON Editor' }).click()
  await expect(page.getByRole('textbox', { name: 'Namespace Values (JSON)' })).toBeVisible()
  const jsonMode = await measure()
  await page.getByRole('button', { name: 'Schema Form' }).click()
  await expect(page.getByRole('heading', { name: 'General settings' })).toBeVisible()
  await page.getByRole('tab', { name: 'Revision History' }).click()
  await expect(page.getByRole('tab', { name: 'Revision History' })).toHaveAttribute('aria-selected', 'true')
  const revisions = await measure()
  await page.getByRole('tab', { name: 'Config Editor' }).click()
  await expect(page.getByRole('tab', { name: 'Config Editor' })).toHaveAttribute('aria-selected', 'true')
  const returned = await measure()
  for (const state of [jsonMode, revisions, returned]) {
    for (const key of ['header', 'shell', 'track'] as const) {
      for (const coord of ['x', 'y', 'width', 'height'] as const) {
        expect(Math.abs(state[key][coord] - initial[key][coord])).toBeLessThanOrEqual(1)
      }
    }
  }
})
