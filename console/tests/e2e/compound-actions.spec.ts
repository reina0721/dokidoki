import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('overview KPI links support keyboard navigation and new tabs', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const card = page.getByRole('link', { name: /Daily Active Users/ })
  await expect(card).toHaveAttribute('href', '/overview/analytics')
  const popupOpened = page.context().waitForEvent('page')
  await card.click({ modifiers: ['ControlOrMeta'] })
  const popup = await popupOpened
  await expect(popup).toHaveURL(/\/overview\/analytics$/)
  await popup.close()
  await expect(page).toHaveURL(/\/$/)
  await card.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/overview\/analytics$/)
})

test('tag row actions select the named tag with Space and expose the current selection', async ({ page }) => {
  const tags = [{ tagId: 21, displayName: 'Animation' }, { tagId: 22, displayName: 'Cinema' }]
  const api: Record<string, unknown> = { '/api/v1/tags': tags }
  for (const tag of tags) {
    const path = '/api/v1/tags/' + tag.tagId
    api[path] = tag
    api[path + '/wiki'] = { ...tag, names: [], parents: [], children: [], synonyms: [] }
  }
  await mockConsole(page, 'authenticated', api)
  await page.goto('/video/tags')
  const list = page.locator('.dk-tag-list')
  const selected = list.getByRole('button', { name: /Cinema/ })
  await selected.focus()
  await page.keyboard.press('Space')
  await expect(selected).toHaveAttribute('aria-pressed', 'true')
  await expect(list.getByRole('button', { name: /Animation/ })).toHaveAttribute('aria-pressed', 'false')
})

test('virtual table preserves the focused primary action when scrolled out of view', async ({ page }) => {
  const users = Array.from({ length: 80 }, (_, i) => ({
    accountId: 'account-' + (i + 1), uid: i + 1, username: 'user-' + (i + 1), roles: ['user'],
  }))
  await mockConsole(page, 'authenticated', { '/api/v1/admin/users': users })
  await page.goto('/identity/users')
  const table = page.getByRole('table')
  const inspect = table.getByRole('button', { name: 'Inspect 1', exact: true })
  await inspect.focus()
  await table.evaluate(el => { el.scrollTop = el.scrollHeight })
  await expect(table.getByRole('button', { name: 'Inspect 80', exact: true })).toBeAttached()
  await expect(inspect).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('.dk-user-drawer')).toBeVisible()
  await expect(page).toHaveURL(/uid=1(?:&|$)/)
})

test('a video upload row keeps its copy action independent of its primary navigation', async ({ page }) => {
  const video = { videoUuid: 'fixture-video', title: 'Fixture upload' }
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/users': [{ accountId: 'test-admin', username: 'fixture', uid: 42 }],
    '/api/v1/videos': [video],
  })
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: async (value: string) => { document.body.dataset.copied = value } },
    })
  })
  await page.goto('/identity/users?uid=42')
  // Cross-domain drawer contributions mount lazily behind their own tab instead of under every tab.
  await page.locator('.dk-user-drawer').getByRole('tab', { name: 'Extensions & Governance', exact: true }).click()
  const row = page.locator('.dk-user-uploads__list')
  const copy = row.getByRole('button', { name: 'UUID', exact: true })
  await copy.focus()
  await page.keyboard.press('Space')
  await expect(page.locator('body')).toHaveAttribute('data-copied', video.videoUuid)
  await expect(page).toHaveURL(/\/identity\/users\?uid=42$/)
  await row.getByRole('button', { name: video.title, exact: true }).focus()
  await page.keyboard.press('Enter')
  // Published uploads open in the patrol view; the pending queue only holds unreviewed videos.
  await expect(page).toHaveURL(/\/video\/patrol\?q=fixture-video$/)
})
