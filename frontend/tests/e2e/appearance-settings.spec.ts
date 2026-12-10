import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function openAppearance(page: Page) {
  await page.getByRole('button', { name: 'Appearance', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Appearance', exact: true })).toBeVisible()
  return page.locator('md-dialog[open]')
}

test('account appearance saves only edited settings and restores the custom color after reload', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = { locale: 'en', themeType: 'light' }
  const patches: unknown[] = []
  await page.route('**/api/v1/me/settings', route => {
    if (route.request().method() === 'PATCH') {
      const patch = route.request().postDataJSON()
      patches.push(patch)
      Object.assign(settings, patch)
    }
    return route.fulfill({ json: { data: settings } })
  })
  await page.goto('/')
  const dialog = await openAppearance(page)
  const field = dialog.getByRole('textbox', { name: 'Custom color' })
  await field.fill('#197650')
  await dialog.getByRole('button', { name: 'Apply color' }).click()
  await expect.poll(() => patches).toEqual([{ themeColorCustom: '#197650' }])
  const primary = () => page.locator('html').evaluate(el =>
    getComputedStyle(el).getPropertyValue('--md-sys-color-primary').trim())
  const chosen = await primary()
  const sidebar = page.locator('.dk-sidebar')
  const before = await sidebar.evaluate(el => getComputedStyle(el).backgroundColor)
  await dialog.getByRole('switch', { name: 'Colorful sidebar' }).click()
  await expect.poll(() => patches[1]).toEqual({ coloredSidebar: true })
  await expect(sidebar).not.toHaveCSS('background-color', before)
  await page.reload()
  await openAppearance(page)
  await expect(field).toHaveValue('#197650')
  await expect(dialog.getByRole('switch', { name: 'Colorful sidebar' })).toBeChecked()
  expect(await primary()).toBe(chosen)

  const palette = dialog.locator('md-filled-select')
  await palette.click()
  await palette.getByRole('option', { name: 'Sky blue', exact: true }).click()
  await expect.poll(() => patches[2]).toEqual({ themeColor: '#3b82f6', themeColorCustom: '' })
  await expect(field).toHaveValue('#3b82f6')
  await dialog.getByRole('radio', { name: 'Dark', exact: true }).click()
  await expect.poll(() => patches[3]).toEqual({ themeType: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await dialog.getByRole('radio', { name: 'Follow system' }).click()
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
})

test('a rejected appearance change restores the confirmed setting and reports the failure', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.route('**/api/v1/me/settings', route => route.request().method() === 'PATCH'
    ? route.fulfill({ status: 422, json: { error: { code: 'test.rejected', message: 'Save rejected' } } })
    : route.fulfill({ json: { data: { locale: 'en', flatAppearanceMode: false } } }))
  await page.goto('/')
  const dialog = await openAppearance(page)
  const flat = dialog.getByRole('switch', { name: 'Flat surfaces' })
  await flat.click()
  await expect(flat).not.toBeChecked()
  await expect(page.locator('html')).toHaveAttribute('data-flat', 'false')
  await expect(dialog.getByRole('alert')).toBeVisible()
})

test('system theme responds live and anonymous settings survive refresh', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  const toggle = page.locator('.dk-login-topbar md-icon-button:defined').first()
  await expect(toggle).toBeVisible()
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await page.reload()
  await expect(toggle).toBeVisible()
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})
