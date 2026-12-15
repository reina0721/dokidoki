import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('slash focuses patrol lookup and Enter submits the typed video reference', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/patrol')
  const lookup = page.locator('main').getByRole('searchbox', { name: 'Video Reference' }).or(page.locator('main').getByRole('textbox', { name: 'Video Reference' }))
  await expect(lookup).toBeVisible()
  await page.keyboard.press('/')
  await expect(lookup).toBeFocused()
  await page.keyboard.type('/')
  await expect(lookup).toHaveValue('/')
  await lookup.fill('1234')
  const request = page.waitForRequest(req => new URL(req.url()).pathname === '/api/v1/videos/1234/comments')
  await lookup.press('Enter')
  expect((await request).method()).toBe('GET')
})

test('overview metrics share a numeric baseline across cards with and without hints', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 950 })
  await page.goto('/')
  const grid = page.locator('[data-slot-point="overview.kpi.cards@1"]')
  await expect(grid.locator('.dk-slot-skeleton')).toHaveCount(0)
  await expect(grid.locator('.dk-stat-card__hint').first()).toBeVisible()
  const cards = await grid.locator('.dk-stat-card').evaluateAll(nodes => nodes.map(el => ({
    top: el.getBoundingClientRect().top,
    value: el.querySelector('.dk-stat-card__value')!.getBoundingClientRect().top,
  })))
  const row = cards.filter(c => Math.abs(c.top - cards[0]!.top) < 1)
  expect(row.length).toBeGreaterThan(1)
  expect(Math.max(...row.map(c => c.value)) - Math.min(...row.map(c => c.value))).toBeLessThanOrEqual(1)
})

test('the work surface fills a tall viewport and the top bar stays outside its content', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 1150 })
  await page.goto('/')
  const canvas = page.locator('.dk-inset-canvas')
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect.poll(() => canvas.evaluate(el => el.getBoundingClientRect().bottom)).toBeGreaterThanOrEqual(1150)
  await expect(canvas.locator('.dk-topbar')).toHaveCount(0)
  const [sidebarBg, canvasBg, cardBg] = await Promise.all([
    page.locator('.dk-sidebar').evaluate(el => getComputedStyle(el).backgroundColor),
    page.locator('.dk-inset-canvas').evaluate(el => getComputedStyle(el).backgroundColor),
    page.locator('.dk-stat-card').first().evaluate(el => getComputedStyle(el).backgroundColor),
  ])
  expect(sidebarBg).not.toBe(canvasBg)
  expect(cardBg).not.toBe(canvasBg)
})

test('phone navigation leaves the entire viewport available for the work surface', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto('/')
  const nav = page.locator('.dk-sidebar')
  const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
  await expect(toggle).toBeVisible()
  await expect(nav).toBeHidden()
  await expect.poll(() => page.locator('.dk-topbar').evaluate(el => el.scrollWidth)).toBeLessThanOrEqual(360)
  await toggle.click()
  await expect(nav.getByRole('link', { name: 'Overview Dashboard' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(nav).toBeHidden()
  await expect(toggle).toBeFocused()
})
