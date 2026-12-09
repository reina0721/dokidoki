import { expect, test } from '@playwright/test'

test('原版对照保留 UID 筛选，键盘翻页设置在接口返回后保留焦点', async ({
  page,
}) => {
  const admin = { accountId: '00000000-0000-4000-8000-000000000001', uid: 1 }
  const users = [
    { ...admin, username: 'admin' },
    {
      accountId: '00000000-0000-4000-8000-000000000042',
      uid: 42,
      username: 'operator42',
    },
  ]
  await page.route('**/api/v1/auth/session', (route) =>
    route.fulfill({
      json: {
        data: { ...admin, authenticated: true, sessionId: 'browser-session' },
      },
    })
  )
  await page.route('**/api/v1/me/permissions', (route) =>
    route.fulfill({
      json: {
        data: { ...admin, roles: [], permissions: ['admin.users.read'] },
      },
    })
  )

  const changedSize = Promise.withResolvers<void>()
  await page.route('**/api/v1/admin/users?*', async (route) => {
    const params = new URL(route.request().url()).searchParams
    const pageSize = Number(params.get('pageSize'))
    if (pageSize === 10) await changedSize.promise
    const data = users.filter(
      (user) => !params.has('uid') || String(user.uid) === params.get('uid')
    )
    await route.fulfill({
      json: {
        data,
        meta: {
          page: { page: 1, pageSize, total: data.length, hasMore: false },
        },
      },
    })
  })

  await page.goto('/users')
  const table = page.getByRole('table', { name: '用户资料' })
  await expect(table.getByText('admin', { exact: true })).toBeVisible()
  const uid = page.getByRole('textbox', { name: '用户 UID' })
  await uid.fill('42')
  await uid.press('Enter')
  await expect(table.getByText('operator42')).toBeVisible()
  await expect(table.getByText('admin', { exact: true })).toHaveCount(0)
  const filteredUrl = page.url()

  const originalTab = page.waitForEvent('popup')
  await page.getByRole('link', { name: '对照原版' }).click()
  const original = await originalTab
  await expect(original).toHaveURL(/\/examples\/users\/?$/)
  await expect(
    original.getByRole('heading', { name: 'User List', exact: true })
  ).toBeVisible()
  await original.close()
  await expect(page).toHaveURL(filteredUrl)
  await expect(uid).toHaveValue('42')

  const size = page.getByRole('combobox', { name: '每页条数' })
  const nextRequest = page.waitForRequest((request) => {
    const { pathname, searchParams } = new URL(request.url())
    return (
      request.method() === 'GET' &&
      pathname === '/api/v1/admin/users' &&
      searchParams.get('uid') === '42' &&
      searchParams.get('page') === '1' &&
      searchParams.get('pageSize') === '10'
    )
  })
  try {
    await size.press('Enter')
    await expect(
      page.getByRole('option', { name: '20', exact: true })
    ).toBeFocused()
    await page.keyboard.press('Home')
    await expect(
      page.getByRole('option', { name: '10', exact: true })
    ).toBeFocused()
    await page.keyboard.press('Enter')
    await nextRequest
    await expect(page.getByText('正在读取用户目录…')).toBeVisible()
    await expect(size).toBeFocused()
  } finally {
    changedSize.resolve()
  }
  await expect(table.getByText('operator42')).toBeVisible()
  await expect(size).toHaveText('10')
  await expect(size).toBeFocused()
})
