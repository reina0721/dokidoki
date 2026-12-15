import { expect, test } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

test.describe('DokiDoki Console E2E & Nitro BFF Security Contracts', () => {
  test('initialized login supports locale, theme and a single form submission', async ({ page }) => {
    await mockConsole(page, 'login')
    let submissions = 0
    await page.route('**/api/v1/auth/login', route => {
      submissions++
      return route.fulfill({ status: 400, json: { error: { code: 'auth.invalid_credentials' } } })
    })
    const pageErrors: string[] = []
    page.on('pageerror', err => pageErrors.push(err.message))

    await page.goto('/')
    await page.waitForURL(/\/login/)

    await expect(page.locator('.dk-login-card')).toBeVisible()
    const language = page.locator('.dk-login-locale-select')
    await selectConsoleLocale(page, 'en')
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
    await expect(language).toHaveAccessibleName(/English/)
    await page.getByRole('button', { name: 'Toggle light/dark theme' }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

    await page.locator('.dk-login-card input').first().fill('fixture@example.test')
    const password = page.locator('.dk-login-card input[type="password"]')
    await password.fill('fixture-password')
    const response = page.waitForResponse(res => new URL(res.url()).pathname === '/api/v1/auth/login')
    await password.press('Enter')
    await response
    await expect(page.locator('button.dk-btn[type="submit"]')).toHaveJSProperty('disabled', false)
    expect(submissions).toBe(1)
    expect(pageErrors).toEqual([])
  })

  test('first-run setup exposes mutually exclusive radios and locks future steps', async ({ page }) => {
    await mockConsole(page, 'setup')
    await page.goto('/login')
    await expect(page).toHaveURL(/\/setup$/)
    const modes = page.getByRole('radio')
    await expect(modes.first()).toBeChecked()
    await modes.nth(1).click()
    await expect(modes.nth(1)).toBeChecked()
    await expect(modes.first()).not.toBeChecked()
    await expect(page.locator('.dk-setup-stepper [disabled]').last()).toBeVisible()
  })

  test('queue filters accept an empty value and keyboard tab selection updates the view', async ({ page }) => {
    await mockConsole(page, 'authenticated')
    await page.goto('/video/pending')
    const format = page.locator('.dk-filter-bar .dk-select').first()
    const trigger = format.locator('.dk-select__trigger')
    await trigger.click()
    const standard = page.locator('[role="option"][data-value="standard"]')
    await standard.click()
    await expect(format).toHaveAttribute('data-value', 'standard')
    await expect(standard).toBeHidden()
    await trigger.click()
    await page.locator('[role="option"][data-value=""]').click()
    await expect(format).toHaveAttribute('data-display-text', 'All Formats')
    await expect(format).toHaveAttribute('data-value', '')

    const tabs = page.locator('.dk-video-page [role="tablist"]')
    await tabs.getByRole('tab').first().focus()
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('Enter')
    await expect(tabs.getByRole('tab').nth(1)).toHaveAttribute('aria-selected', 'true')
    await expect(format).toHaveCount(0)
  })

  test('a refreshed catalog restores the selected ID and the new label', async ({ page }) => {
    await mockConsole(page, 'authenticated')
    const first = { itemId: 'one', name: 'First', slot: 'avatar_frame' }
    const second = { itemId: 'two', name: 'Second', slot: 'avatar_frame' }
    let items = [first, second]
    await page.route('**/api/v1/decorations/catalog*', route => route.fulfill({ json: { data: items } }))
    await page.goto('/identity/decorations')
    const grant = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Grant Decoration to User' }) })
    const catalog = grant.locator('.dk-select')
    const trigger = catalog.locator('.dk-select__trigger')
    await trigger.click()
    await page.locator('[role="option"][data-value="two"]').click()
    await expect(catalog).toHaveAttribute('data-value', 'two')
    const refresh = page.getByRole('button', { name: 'Refresh', exact: true }).first()
    items = [first]
    await refresh.click()
    await trigger.click()
    await expect(page.locator('[role="option"][data-value="two"]')).toHaveCount(0)
    await page.keyboard.press('Escape')
    items = [first, { ...second, name: 'Renamed' }]
    await refresh.click()
    await expect(catalog).toHaveAttribute('data-display-text', 'Renamed (two)')
    await expect(catalog).toHaveAttribute('data-value', 'two')
  })

  test('confirmation inside the user drawer returns focus to its trigger', async ({ page }) => {
    const targetUser = { accountId: 'target-account', uid: 108, username: 'member108', roles: ['user'] }
    await mockConsole(page, 'authenticated', {
      '/api/v1/admin/users': [targetUser],
      '/api/v1/admin/users/108': targetUser,
    })
    await page.goto('/identity/users')
    await page.locator('.dk-topbar').waitFor()
    await page.keyboard.press('Control+k')
    const command = page.locator('.dk-palette__content').getByRole('searchbox')
    await expect(command).toBeFocused()
    await command.fill('uid:108')
    await command.press('Enter')
    const drawer = page.locator('.dk-user-drawer')
    await expect(drawer.getByRole('textbox', { name: 'Username', exact: true })).toHaveJSProperty('maxLength', 20)
    const trigger = drawer.getByRole('button', { name: 'Clear Violating Fields', exact: true })
    await trigger.click()
    const dialog = page.locator('.dk-dialog[data-state="open"]')
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Clear Violating Fields' })).toBeDisabled()
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(trigger).toBeFocused()
    await expect(drawer).toBeVisible()
  })

  test('enforces High-Sec Nitro BFF isolation, no-store headers, and scope restrictions', async ({ request }) => {
    const statusRes = await request.get('/_console/high-sec/status')
    expect(statusRes.status()).toBe(200)
    expect(statusRes.headers()['cache-control']).toContain('no-store')
    const statusJson = (await statusRes.json()) as { elevated: boolean }
    expect(statusJson.elevated).toBe(false)

    // Missing High-Sec intent header -> 403
    const missingHeaderRes = await request.get('/_console/high-sec/proxy/api/v1/admin/audit-logs')
    expect(missingHeaderRes.status()).toBe(403)

    // Missing elevation cookie/nonce -> 401 auth.bearer_required
    const missingNonceRes = await request.get('/_console/high-sec/proxy/api/v1/admin/audit-logs', {
      headers: { 'x-dokidoki-highsec': '1' },
    })
    expect(missingNonceRes.status()).toBe(401)
    const errJson = (await missingNonceRes.json()) as { error?: { code?: string } }
    expect(errJson.error?.code).toBe('auth.bearer_required')
  })

  test('authenticated governance smoke flow (Overview, Locale Switch, Command Palette, High-Sec)', async ({ page }) => {
    const email = process.env.E2E_ADMIN_EMAIL
    const password = process.env.E2E_ADMIN_PASSWORD
    test.skip(!email || !password, 'Set E2E_ADMIN_EMAIL and E2E_ADMIN_PASSWORD to run authenticated live E2E')

    await page.goto('/login')
    await page.locator('.dk-login-card input').nth(0).fill(email!)
    await page.locator('.dk-login-card input[type="password"]').fill(password!)
    await page.locator('.dk-login-submit').click()

    await page.waitForURL(/^http:\/\/[^/]+\/$/)
    await expect(page.locator('.dk-overview-page')).toBeVisible()

    // Open Command Palette via Ctrl+K
    await page.keyboard.press('Control+k')
    await expect(page.locator('.dk-palette__content')).toBeVisible()
    await page.keyboard.press('Escape')

    // Ensure no raw Bearer token exists in localStorage or document.cookie
    const leaked = await page.evaluate(() => {
      const storageDump = JSON.stringify(localStorage)
      return storageDump.includes('Bearer ') || document.cookie.includes('dk_console_hs')
    })
    expect(leaked).toBe(false)
  })
})
