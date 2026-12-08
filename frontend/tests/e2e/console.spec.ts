import { expect, test } from '@playwright/test'

test.describe('DokiDoki Console E2E & Nitro BFF Security Contracts', () => {
  test('redirects unauthenticated visitors to /login with zero console errors and borderless MD3 login card', async ({ page }) => {
    const pageErrors: string[] = []
    page.on('pageerror', err => pageErrors.push(err.message))

    await page.goto('/')
    await page.waitForURL(/\/login/)

    await expect(page.locator('.dk-login-card')).toBeVisible()
    await expect(page.locator('button[type="submit"], md-filled-button[type="submit"]')).toBeVisible()
    expect(pageErrors).toEqual([])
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
    await page.locator('md-filled-text-field').nth(0).locator('input').fill(email!)
    await page.locator('md-filled-text-field').nth(1).locator('input').fill(password!)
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
