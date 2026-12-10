import { expect, test } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

test('queue filter hints fit their actual input and an empty queue has a single useful viewport', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/moderation/workbench')
  const queue = page.locator('.dk-queue-card')
  await expect(queue.locator('.dk-empty__title')).toBeVisible()
  const split = page.locator('.dk-split-pane')
  const detail = split.locator('.dk-split-pane__right')
  for (const width of [1440, 1040, 768, 400]) {
    await page.setViewportSize({ width, height: 900 })
    if (width === 768) await selectConsoleLocale(page, 'zh-Hans')
    if (width === 400) await selectConsoleLocale(page, 'ja')
    const hint = page.locator('.dk-filter-bar input').filter({ visible: true }).first()
    await expect(hint).toBeVisible()
    const metrics = await hint.evaluate(input => {
      const field = input as HTMLInputElement
      const css = getComputedStyle(field)
      const canvas = document.createElement('canvas').getContext('2d')!
      canvas.font = css.font
      return { text: field.placeholder, required: canvas.measureText(field.placeholder).width, available: field.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight) }
    })
    expect.soft(metrics.available, `target hint at ${width}px — ${metrics.text}`).toBeGreaterThanOrEqual(Math.ceil(metrics.required))
    await expect.soft(detail, `unused detail at ${width}px`).toBeHidden({ timeout: 500 })
  }
  const height = await queue.evaluate(node => node.getBoundingClientRect().height)
  expect(height).toBeLessThan(360)
  await expect(queue.getByRole('checkbox')).toHaveCount(0)
  await expect(queue.locator('footer')).toHaveCount(0)
})

test('a populated queue follows list length independently of long evidence', async ({ page }) => {
  const item = { caseId: 'case-one', targetType: 'video', targetId: 'vid-18', status: 'open', priorityScore: 2, reportCount: 1, reasonCounts: {}, snapshot: { title: 'Evidence example', body: 'First paragraph. '.repeat(300) } }
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/moderation/cases': [item],
    '/api/v1/admin/moderation/cases/case-one': { case: item, reports: [], actions: [] },
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/moderation/workbench')
  const queue = page.locator('.dk-queue-card')
  await expect(page.getByRole('heading', { name: 'Evidence example' })).toBeVisible()
  const marginAfterPager = await queue.evaluate(el => el.getBoundingClientRect().bottom - el.querySelector('footer')!.getBoundingClientRect().bottom)
  expect(marginAfterPager).toBeLessThan(36)
  await expect(queue.getByRole('radio', { name: /Evidence example/ })).toBeVisible()
})

test('QA metrics and filters fit the available workspace without oversized empty rows', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/moderation/qa-samples': { items: [], stats: { totalSamples: 0, reviewedCount: 0, accurateCount: 0, overturnedCount: 0, accuracyRate: 0 } },
  })
  for (const width of [1440, 1040, 768, 400]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/moderation/workbench?tab=qa')
    const panel = page.locator('.dk-qa-panel')
    await expect(panel.getByText('No QA samples found', { exact: true })).toBeVisible()
    const rects = await panel.evaluate(el => {
      const bounds = (selector: string) => {
        const r = el.querySelector(selector)!.getBoundingClientRect()
        return [r.x, r.y, r.width, r.height].map(v => Math.round(v))
      }
      return { kpis: bounds('.dk-qa-kpis'), stat: bounds('.dk-stat-card'), filters: bounds('.dk-filter-bar'), controls: bounds('.dk-filter-bar__controls'), actions: bounds('.dk-filter-bar__actions'), viewport: bounds('.dk-table__viewport'), documentWidth: document.documentElement.scrollWidth }
    })
    if (rects.kpis[2]! >= 620) expect(rects.stat[2]! * 3).toBeLessThan(rects.kpis[2]!)
    else expect(rects.stat[2]! * 3).toBeGreaterThan(rects.kpis[2]!)
    const controlHeights = await panel.locator('.dk-filter-bar__controls md-filled-select, .dk-filter-bar__actions .dk-btn').evaluateAll(nodes =>
      nodes.map(el => el.getBoundingClientRect().height),
    )
    expect(Math.max(...controlHeights) - Math.min(...controlHeights)).toBeLessThanOrEqual(1)
    expect(rects.viewport[3]!).toBeLessThan(320)
    expect(rects.documentWidth).toBeLessThanOrEqual(width)
  }
})


test('wide screens keep short queue filters together and the refresh action at the end', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1920, height: 1000 })
  await page.goto('/moderation/workbench')
  const bar = page.locator('.dk-queue-filters')
  await expect(bar.getByRole('button', { name: 'Refresh', exact: true })).toBeVisible()
  const metrics = await bar.evaluate(el => {
    const controls = el.querySelector('.dk-filter-bar__controls')!.getBoundingClientRect()
    const actions = el.querySelector('.dk-filter-bar__actions')!.getBoundingClientRect()
    const sort = el.querySelectorAll('md-filled-select')[1]!
    return { group: controls.width, rightGap: el.getBoundingClientRect().right - actions.right, sortText: (sort as HTMLElement & { displayText: string }).displayText }
  })
  expect.soft(metrics.group).toBeLessThanOrEqual(800)
  expect.soft(metrics.rightGap).toBeLessThanOrEqual(20)
  expect(metrics.sortText).toBe('Priority')
})
