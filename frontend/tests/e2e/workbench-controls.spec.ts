import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('tab indicator fills the segment, follows keyboard selection and respects reduced motion', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/pending')
  const tabs = page.getByRole('tablist').first()
  const first = tabs.getByRole('tab').first()
  const indicator = first.locator('.indicator')
  await expect(indicator).toBeVisible()
  const height = await first.evaluate(el => el.getBoundingClientRect().height)
  await expect(indicator).toHaveCSS('height', height + 'px')
  await first.focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  const second = tabs.getByRole('tab').nth(1)
  await expect(second).toHaveAttribute('aria-selected', 'true')
  await expect(second.locator('.indicator')).toHaveCSS('opacity', '1')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('Enter')
  await expect(indicator).toHaveCSS('transform', 'none')
})

test('page search can be cleared with the keyboard and returns focus to the field', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/pending')
  const bar = page.locator('.dk-filter-bar').first()
  const search = bar.getByRole('searchbox')
  await search.fill('sample title')
  const clear = bar.getByRole('button', { name: /^Clear/ })
  await clear.focus()
  await page.keyboard.press('Enter')
  await expect(search).toHaveValue('')
  await expect(search).toBeFocused()
  await expect(clear).toHaveCount(0)
})

test('segmented tabs and toolbar buttons preserve stroke icons without a baseline divider', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/pending')
  const tabs = page.getByRole('tablist').first()
  for (const icon of [tabs.locator('svg[slot=icon]').first(), page.locator('.dk-filter-bar .dk-btn svg').first()]) {
    await expect(icon).toHaveCSS('fill', 'none')
    await expect(icon).not.toHaveCSS('stroke', 'none')
  }
  await expect(tabs.locator('md-divider')).toBeHidden()
})
