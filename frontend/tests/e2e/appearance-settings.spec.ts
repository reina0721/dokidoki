import { expect, test, type Page } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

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

test('authenticated topbar locale change persists to /api/v1/me/settings and survives reload', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = { locale: 'en', themeType: 'light', timezone: 'UTC' }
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
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await selectConsoleLocale(page, 'zh-Hans')
  await expect.poll(() => patches).toEqual([{ locale: 'zh-Hans' }])
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('.dk-select-tool').first()).toContainText('简体中文')
})

test('pre-login locale and theme carry across sign-in and remain warm after sign-out', async ({ page }) => {
  let authed = false
  const createdAt = '2026-12-13T00:00:00.000Z'
  const settings: Record<string, unknown> = {
    locale: 'en',
    timezone: 'UTC',
    themeType: 'system',
    updatedAt: createdAt,
  }
  const patches: unknown[] = []
  const user = { accountId: 'operator-1', uid: 7, username: 'admin', nickname: 'Root Admin', createdAt }

  await page.context().route('**/api/v1/**', route => {
    const path = new URL(route.request().url()).pathname
    const method = route.request().method()
    if (path === '/api/v1/auth/setup/status') return route.fulfill({ json: { data: { initialized: true } } })
    if (path === '/api/v1/auth/session') return route.fulfill({ json: { data: { authenticated: authed, ...user } } })
    if (path === '/api/v1/auth/login' && method === 'POST') {
      authed = true
      return route.fulfill({ json: { data: { authenticated: true } } })
    }
    if (path === '/api/v1/auth/logout' && method === 'POST') {
      authed = false
      return route.fulfill({ json: { data: { ok: true } } })
    }
    if (path === '/api/v1/me') return route.fulfill({ json: { data: { profile: user, settings } } })
    if (path === '/api/v1/me/permissions') return route.fulfill({ json: { data: { ...user, roles: ['admin'], permissions: ['*'] } } })
    if (path === '/api/v1/me/settings') {
      if (method === 'PATCH') {
        const patch = route.request().postDataJSON()
        patches.push(patch)
        Object.assign(settings, patch, { updatedAt: '2026-12-13T00:01:00.000Z' })
      }
      return route.fulfill({ json: { data: settings } })
    }
    return route.fulfill({ json: { data: [] } })
  })

  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  await selectConsoleLocale(page, 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await page.locator('.dk-login-topbar md-icon-button:defined').first().click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

  await page.locator('md-filled-text-field:defined input').first().fill('admin')
  await page.locator('md-filled-text-field:defined input[type="password"]').fill('password123')
  await page.locator('.dk-login-submit').click()

  await page.waitForURL(/^http:\/\/[^/]+\/$/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect.poll(() => patches.length).toBeGreaterThan(0)
  expect(settings.locale).toBe('zh-Hans')
  expect(settings.themeType).toBe('dark')

  // Sign out returns to /login while preserving warm language and dark mode.
  await page.locator('.dk-sidebar__operator md-icon-button:defined').click()
  await page.waitForURL(/\/login/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('regional preferences tab and desktop sidebar collapse persist across reloads', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = {
    locale: 'en',
    themeType: 'light',
    timezone: 'UTC',
    unitSystem: 'metric',
    dataSaverMode: false,
  }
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
  await dialog.getByRole('tab', { name: 'Region & data', exact: true }).click()

  const tzSelect = dialog.locator('md-filled-select').nth(1)
  await tzSelect.click()
  await tzSelect.getByRole('option', { name: 'Asia/Tokyo', exact: true }).click()
  await expect.poll(() => patches[0]).toEqual({ timezone: 'Asia/Tokyo' })

  await dialog.getByRole('radio', { name: 'Imperial', exact: true }).click()
  await expect.poll(() => patches[1]).toEqual({ unitSystem: 'imperial' })

  await dialog.getByRole('switch', { name: 'Data saver previews', exact: true }).click()
  await expect.poll(() => patches[2]).toEqual({ dataSaverMode: true })

  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)

  // Collapse desktop sidebar and verify persistence across full page reload.
  await page.getByRole('button', { name: 'Toggle navigation sidebar', exact: true }).click()
  await expect(page.locator('.dk-shell')).toHaveClass(/dk-shell--collapsed/)
  await expect(page.locator('html')).toHaveAttribute('data-sidebar-collapsed', 'true')

  await page.reload()
  await expect(page.locator('.dk-shell')).toHaveClass(/dk-shell--collapsed/)
  await expect(page.locator('html')).toHaveAttribute('data-sidebar-collapsed', 'true')

  const reopened = await openAppearance(page)
  await reopened.getByRole('tab', { name: 'Region & data', exact: true }).click()
  await expect(reopened.getByRole('radio', { name: 'Imperial', exact: true })).toBeChecked()
  await expect(reopened.getByRole('switch', { name: 'Data saver previews', exact: true })).toBeChecked()

  // Reset back to defaults restores metric units and disables data saver.
  await reopened.getByRole('button', { name: 'Reset to defaults', exact: true }).click()
  await expect(reopened.getByRole('radio', { name: 'Metric', exact: true })).toBeChecked()
  await expect(reopened.getByRole('switch', { name: 'Data saver previews', exact: true })).not.toBeChecked()
})

test('login page theme button cycles through system, light, and dark modes', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  const toggle = page.locator('.dk-login-topbar md-icon-button:defined').first()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')

  // system (light) -> dark -> light -> system
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await toggle.click()
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})
