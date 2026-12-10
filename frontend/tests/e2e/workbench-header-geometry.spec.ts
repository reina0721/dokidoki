import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test.use({ launchOptions: {
  ignoreDefaultArgs: ['--hide-scrollbars'],
  args: ['--disable-features=OverlayScrollbar,FluentOverlayScrollbar'],
} })

const casesPath = '/api/v1/admin/moderation/cases'
const samples = Array.from({ length: 20 }, (_, i) => ({
  sampleId: 'qa-sample-' + (i + 1), caseId: 'case-' + (i + 1),
  originalReviewer: 'account-' + (i + 1), originalDecision: 'dismiss',
  targetType: 'video', targetId: 'video-with-long-identifier-' + (i + 1),
  status: 'pending', drawnAt: 1767225600000,
}))

async function geometry(page: Page) {
  return page.locator('.dk-work-page').evaluate(async root => {
    await document.fonts.ready
    await new Promise(requestAnimationFrame)
    const rail = root.querySelector('.dk-tabs-shell')!
    const compact = rail.querySelector('.dk-select-tool')
    const rect = (selector: string) => {
      const { x, y, width, height } = root.querySelector(selector)!.getBoundingClientRect()
      return { x, y, width, height }
    }
    const main = root.closest('main')!
    const content = [...root.children].find(el => !el.matches('header') && el.getBoundingClientRect().height > 0)!
    return {
      fixed: {
        title: rect('h1'), description: rect('header p'),
        track: rect(compact ? '.dk-tabs-shell' : '.dk-tabs-track'),
        queue: rect(compact ? '.dk-tabs-shell .dk-select-tool' : '[data-id=queue]'),
        qa: rect(compact ? '.dk-tabs-shell .dk-select-tool' : '[data-id=qa]'),
      },
      compact: Boolean(compact),
      contentTop: content.getBoundingClientRect().top,
      documentOverflowsVertically: document.scrollingElement!.scrollHeight > innerHeight + 1,
      gutterWidth: innerWidth - document.documentElement.getBoundingClientRect().width,
      documentOverflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
      mainOverflow: main.scrollWidth - main.clientWidth,
      left: document.scrollingElement!.scrollLeft + main.scrollLeft,
    }
  })
}

type WorkbenchGeometry = Awaited<ReturnType<typeof geometry>>

function expectAnchors(state: string, before: WorkbenchGeometry, after: WorkbenchGeometry) {
  expect(after.compact, state).toBe(before.compact)
  expect(Math.abs(after.contentTop - before.contentTop), state + ' content top').toBeLessThanOrEqual(1)
  for (const key of ['title', 'description', 'track', 'queue', 'qa'] as const) {
    for (const coord of ['x', 'y', 'width', 'height'] as const) {
      const initial = before.fixed[key][coord], current = after.fixed[key][coord]
      expect(Math.abs(current - initial), `${state} ${key}.${coord}: ${initial} → ${current}`).toBeLessThanOrEqual(1)
    }
  }
  expect(after.documentOverflow, state).toBeLessThanOrEqual(1)
  expect(after.mainOverflow, state).toBeLessThanOrEqual(1)
  expect(after.left, state).toBe(0)
}

async function choose(page: Page, id: 'queue' | 'qa', keyboard = false) {
  const group = page.locator('.dk-tabs-shell')
  const compact = group.locator('.dk-select-tool')
  const name = id === 'qa' ? 'QA Sampling' : 'Review Queue'
  if (await compact.isVisible()) {
    await compact.click()
    await page.getByRole('menuitemradio', { name, exact: true }).click()
    await expect(compact).toContainText(name)
    await expect(compact).toBeFocused()
    return
  }
  const tab = group.getByRole('tab', { name: new RegExp(name) })
  if (keyboard) {
    const previous = group.getByRole('tab', { selected: true })
    await previous.focus()
    await page.keyboard.press(id === 'qa' ? 'ArrowRight' : 'ArrowLeft')
    await expect(tab).toBeFocused()
    await page.keyboard.press('Enter')
  } else {
    await tab.click()
  }
  await expect(tab).toHaveAttribute('aria-selected', 'true')
  await expect(tab).toBeFocused()
}

for (const width of [1905, 1180, 390, 320]) {
  test('queue and QA keep their header and navigation anchored at ' + width + 'px', async ({ page }, info) => {
    await page.setViewportSize({ width, height: 950 })
    await mockConsole(page, 'authenticated', { [casesPath]: [] })
    let release!: () => void
    const pending = new Promise<void>(resolve => { release = resolve })
    await page.route('**/moderation/qa-samples?**', async route => {
      await pending
      return route.fulfill({ json: {
        data: {
          items: samples,
          stats: { totalSamples: 140, reviewedCount: 0, accurateCount: 0, overturnedCount: 0, accuracyRate: 0 },
        },
        meta: { page: { page: 1, pageSize: 20, total: 140, hasMore: true } },
      } })
    })
    try {
      await page.goto('/moderation/workbench')
      await expect(page.getByRole('heading', { name: 'Moderation Workbench', exact: true })).toBeVisible()
      await expect(page.getByText('Moderation queue is clear', { exact: true })).toBeVisible()
      await expect(page.locator('.dk-tabs-shell [data-id=queue]')).toHaveAttribute('aria-selected', 'true')
      // The server-rendered custom elements have different text metrics before upgrade.
      await expect(page.locator('.dk-tabs-shell md-secondary-tab:defined')).toHaveCount(2)
      await expect(page.locator('.dk-tabs-shell .dk-tabs__indicator:visible, .dk-tabs-shell .dk-select-tool:visible')).toHaveCount(1)
      const queue = await geometry(page)
      if (width === 320) expect(queue.compact).toBe(true)
      await choose(page, 'qa', width === 1180)
      await expect(page.locator('.dk-qa-panel')).toBeVisible()
      const loading = await geometry(page)
      release()
      await expect(page.getByRole('cell', { name: 'qa-sample-1', exact: true })).toBeAttached()
      const loaded = await geometry(page)
      const table = page.locator('.dk-qa-panel .dk-table__viewport')
      const horizontalScroll = await table.evaluate(el => { el.scrollLeft = el.scrollWidth; return el.scrollLeft })
      if (width < 1200) expect(horizontalScroll).toBeGreaterThan(0)
      const scrolled = await geometry(page)
      await choose(page, 'queue', width === 1180)
      await expect(page.locator('.dk-qa-panel')).toHaveCount(0)
      const returned = await geometry(page)
      const seen = { queue, loading, loaded, scrolled, returned }
      await info.attach('workbench-geometry', { body: JSON.stringify(seen, null, 2), contentType: 'application/json' })
      if (width === 1905) {
        expect(queue.documentOverflowsVertically).toBe(false)
        expect(loaded.documentOverflowsVertically).toBe(true)
      }
      for (const [state, point] of Object.entries(seen)) expectAnchors(state, queue, point)
    } finally {
      release()
    }
  })
}

test('a cold QA deep link reserves room for the first delayed queue count', async ({ page }, info) => {
  await page.setViewportSize({ width: 1905, height: 950 })
  const cases = Array.from({ length: 20 }, (_, i) => ({
    caseId: 'leased-case-' + i, targetType: 'video', targetId: 'video-' + i,
    status: 'in_review', priorityScore: 2, escalated: false, reportCount: 1,
    reasonCounts: {}, snapshot: { title: 'Review sample ' + i },
    leasedBy: 'another-reviewer', leaseExpiresAt: 4102444800000,
    createdAt: 1767225600000, updatedAt: 1767225600000,
  }))
  const writes: string[] = []
  let queueReads = 0
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await mockConsole(page, 'authenticated', {
    [casesPath + '/' + cases[0]!.caseId]: { case: cases[0], reports: [], actions: [] },
    '/api/v1/admin/moderation/qa-samples': { items: samples },
  })
  page.on('request', request => {
    if (request.url().includes('/api/v1/') && request.method() !== 'GET') writes.push(request.url())
  })
  await page.route('**/moderation/cases?**', async route => {
    if (route.request().method() !== 'GET') return route.abort()
    queueReads++
    await gate
    return route.fulfill({ json: {
      data: cases, meta: { page: { page: 1, pageSize: 20, total: 1250, hasMore: true } },
    } })
  })
  try {
    await page.goto('/moderation/workbench?tab=qa&status=in_review')
    const tabs = page.locator('.dk-tabs-shell')
    const queue = tabs.getByRole('tab', { name: /Review Queue/ })
    await expect(tabs.getByRole('tab', { name: 'QA Sampling' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('cell', { name: 'qa-sample-1', exact: true })).toBeAttached()
    await expect(tabs.locator('.dk-tabs__indicator')).toBeVisible()
    expect(queueReads).toBe(0)
    await expect(queue).not.toHaveAccessibleName(/\b0\b/)
    const cold = await geometry(page)
    await choose(page, 'queue')
    await expect.poll(() => queueReads).toBe(1)
    const waiting = await geometry(page)
    release()
    await expect(page.locator('.dk-queue-total')).toHaveText(/^Total:\s*1,?250$/)
    const loaded = await geometry(page)
    const badge = await queue.locator('.dk-tabs__badge').innerText()
    await choose(page, 'qa')
    await expect(page.locator('.dk-qa-panel')).toBeVisible()
    const returned = await geometry(page)
    const seen = { cold, waiting, loaded, returned }
    await info.attach('cold-queue-count', { body: JSON.stringify(seen, null, 2), contentType: 'application/json' })
    for (const [state, point] of Object.entries(seen)) expectAnchors(state, cold, point)
    expect(badge).toBe('99+')
    expect(writes).toEqual([])
  } finally {
    release()
  }
})
