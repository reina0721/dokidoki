import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('global shortcuts respect the open maintenance editor and still work on the page', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/overview/analytics')
  await page.getByRole('button', { name: 'Maintenance', exact: true }).click()
  const editor = page.getByRole('textbox', { name: 'Events JSON Array' })
  await editor.fill('local draft')
  for (const key of ['Control+k', 'Control+Shift+d']) {
    await editor.press(key)
    await expect(page.getByRole('dialog')).toHaveCount(1)
    await expect(editor).toBeFocused()
    await expect(editor).toHaveValue('local draft')
  }
  await editor.press('Escape')
  await expect(editor).toBeHidden()
  await page.keyboard.press('Control+k')
  await expect(page.getByRole('searchbox', { name: 'Search commands' })).toBeFocused()
  await page.keyboard.press('Control+k')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('mobile navigation opens on the current link and selecting it dismisses the panel', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 780 })
  await mockConsole(page, 'authenticated')
  await page.goto('/site/operations')
  const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
  const nav = page.locator('aside nav')
  const current = nav.getByRole('link', { name: 'Site Operations', exact: true })
  await toggle.click()
  await expect(current).toBeFocused()
  await current.press('Enter')
  await expect(nav).toBeHidden()
  await expect(toggle).toBeFocused()
  await toggle.click()
  await nav.locator('[data-nav-group="workspace"]').getByRole('button').click()
  await nav.getByRole('link', { name: 'BI Analytics' }).click()
  await expect(page).toHaveURL(/\/overview\/analytics$/)
  await expect(nav).toBeHidden()
  await expect(toggle).toBeFocused()
})
