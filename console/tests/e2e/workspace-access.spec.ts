import { expect, test } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

test('a direct URL keeps the shell and never queries a workspace the operator cannot enter', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/me/permissions': { roles: [], permissions: [] } })
  const requests: string[] = []
  page.on('request', request => {
    const path = new URL(request.url()).pathname
    if (path === '/api/v1/admin/users') requests.push(path)
  })
  await page.goto('/identity/users/?q=private')
  await expect(page.locator('main h1')).toBeVisible()
  await expect(page.locator('.dk-sidebar nav a[href="/identity/users"]')).toHaveCount(0)
  expect(requests).toEqual([])
  await expect(page.locator('main')).toContainText('Access restricted')
  for (const [language, message] of [
    ['zh-Hans', '访问受限'], ['zh-Hant', '存取受限'], ['ja', 'アクセスが制限されています'], ['ko', '접근이 제한되어 있습니다'], ['en', 'Access restricted'],
  ] as const) {
    await selectConsoleLocale(page, language)
    await expect(page.locator('main')).toContainText(message)
  }
  expect(requests).toEqual([])
  await page.getByRole('button', { name: 'Go to Overview Dashboard' }).click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.locator('main')).not.toContainText('Access restricted')
  expect(requests).toEqual([])
})

test('a single permission accepted by the navigation also opens the workspace directly', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/me/permissions': { roles: [], permissions: ['admin.users.read'] } })
  const users = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/admin/users')
  await page.goto('/identity/users')
  await users
  await expect(page.locator('.dk-sidebar nav a[aria-current="page"]')).toHaveAttribute('href', '/identity/users')
  await expect(page.locator('main')).not.toContainText('Access restricted')
})
