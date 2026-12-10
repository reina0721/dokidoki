import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const group = (page: Page, id: string) => page.locator(`aside nav [data-nav-group="${id}"]`)
const heading = (page: Page, id: string) => group(page, id).getByRole('button')

test('desktop opens just the current group and disclosing another never changes the current URL', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/overview/analytics?tab=retention&context=sidebar')
  await expect(page.locator('main h1')).toBeVisible()
  const nav = page.locator('aside nav')
  await expect(nav.getByRole('link', { name: 'BI Analytics' })).toBeVisible()
  expect(await nav.getByRole('link').count()).toBe(2)
  const overview = heading(page, 'workspace'), community = heading(page, 'community')
  await expect(overview).toHaveAttribute('aria-expanded', 'true')
  await expect(overview).toHaveAttribute('data-current-group', 'true')
  const original = page.url()
  await community.focus()
  await page.keyboard.press('Space')
  await expect(community).toHaveAttribute('aria-expanded', 'true')
  await expect(overview).toHaveAttribute('aria-expanded', 'false')
  await expect(overview).toHaveAttribute('data-current-group', 'true')
  await expect(group(page, 'community').getByRole('link')).toHaveCount(5)
  expect(page.url()).toBe(original)
  await page.keyboard.press('Enter')
  await expect(community).toHaveAttribute('aria-expanded', 'false')
  await expect(nav.getByRole('link')).toHaveCount(0)
  await community.click()
  await group(page, 'community').locator('a[href="/community/structure"]').click()
  await expect(page).toHaveURL(/\/community\/structure$/)
  await expect(community).toHaveAttribute('data-current-group', 'true')
  await page.goBack()
  await expect(page).toHaveURL(original)
  await expect(overview).toHaveAttribute('aria-expanded', 'true')
  await expect(nav.locator('a[aria-current="page"]:visible')).toHaveAttribute('href', '/overview/analytics')
})

test('the rail exposes six groups and opens native links without moving the workspace', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 820, height: 900 })
  await page.goto('/moderation/workbench?tab=qa')
  await expect(page.locator('main h1')).toBeVisible()
  const nav = page.locator('aside nav')
  expect(await nav.getByRole('link').count()).toBe(0)
  await expect(nav.getByRole('button')).toHaveCount(6)
  const current = heading(page, 'content')
  await expect(current).toHaveAttribute('data-current-group', 'true')
  const panel = page.getByRole('dialog', { name: 'Content & Moderation', exact: true })
  const before = (await page.locator('main').boundingBox())!
  await current.focus()
  await page.keyboard.press('Enter')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('link')).toHaveCount(8)
  await expect(panel.locator('a[aria-current="page"]')).toHaveAttribute('href', '/moderation/workbench')
  await expect(panel.locator('a[aria-current="page"]')).toBeFocused()
  expect(await page.locator('main').boundingBox()).toEqual(before)
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  await expect(current).toBeFocused()
  await current.click()
  await panel.locator('a[href="/video/tags"]').click()
  await expect(panel).toBeHidden()
  await expect(page).toHaveURL(/\/video\/tags$/)
  await expect(current).toHaveAttribute('data-current-group', 'true')
})

for (const width of [820, 1440]) {
  test('a single allowed destination links directly and empty groups stay absent at ' + width, async ({ page }) => {
    await mockConsole(page, 'authenticated', {
      '/api/v1/me/permissions': { roles: [], permissions: ['admin.users.read'] },
    })
    await page.setViewportSize({ width, height: 880 })
    const requests: string[] = []
    page.on('request', req => {
      if (new URL(req.url()).pathname === '/api/v1/admin/moderation/qa-samples') requests.push(req.url())
    })
    await page.goto('/moderation/workbench?tab=qa')
    await expect(page.locator('main')).toContainText('Access restricted')
    const nav = page.locator('aside nav')
    await expect(nav.locator('[data-nav-group]')).toHaveCount(2)
    await expect(nav.getByRole('button')).toHaveCount(0)
    const user = nav.getByRole('link', { name: 'Users & Profiles', exact: true })
    await expect(user).toHaveAttribute('href', '/identity/users')
    await user.click()
    await expect(page).toHaveURL(/\/identity\/users$/)
    await expect(user).toHaveAttribute('aria-current', 'page')
    expect(requests).toEqual([])
  })
}

test('a QA-only deep link opens its authorized pane and never fetches the review queue', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: [], permissions: ['admin.moderation.qa.manage'] },
  })
  const reads: string[] = []
  page.on('request', req => {
    if (new URL(req.url()).pathname === '/api/v1/admin/moderation/cases') reads.push(req.url())
  })
  await page.goto('/moderation/workbench?tab=queue&context=auditor')
  await expect(page.getByRole('tab', { name: 'QA Sampling' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: /Review Queue/ })).toHaveCount(0)
  await expect(group(page, 'content').getByRole('link')).toHaveAttribute('aria-current', 'page')
  expect(reads).toEqual([])
})

test('the rail fits long destination labels and keeps its flyout separate from global command search', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 710, height: 480 })
  await page.goto('/overview/analytics')
  const community = heading(page, 'community')
  await community.click()
  const panel = page.getByRole('dialog', { name: 'Community & Culture' })
  await expect(panel).toBeVisible()
  const bounds = await panel.evaluate(el => {
    const r = el.getBoundingClientRect()
    const links = [...el.querySelectorAll<HTMLAnchorElement>('a')]
    const clipped = links.filter(a => {
      const label = a.querySelector('.dk-nav-item__label') || a
      const box = a.getBoundingClientRect(), range = document.createRange()
      range.selectNodeContents(label)
      return [...range.getClientRects()].some(line => line.right > box.right + 1 || line.left < box.left - 1)
    }).map(a => a.textContent)
    return { clipped, longest: Math.max(...links.map(a => a.textContent!.trim().length)),
      overflows: r.left < 0 || r.top < 0 || r.right > document.documentElement.clientWidth + 1 || r.bottom > innerHeight + 1 }
  })
  expect(bounds.longest).toBeGreaterThan(20)
  expect(bounds.clipped).toEqual([])
  expect(bounds.overflows).toBe(false)
  await page.keyboard.press('Control+k')
  await expect(panel).toBeVisible()
  await expect(page.getByRole('searchbox', { name: 'Search commands' })).toBeHidden()
  await page.keyboard.press('Escape')
  await expect(community).toBeFocused()
  await page.keyboard.press('Control+k')
  const search = page.getByRole('searchbox', { name: 'Search commands' })
  await expect(search).toBeFocused()
  await search.fill('workbench')
  await search.press('Enter')
  await expect(page).toHaveURL(/\/moderation\/workbench/)
  await expect(heading(page, 'content')).toHaveAttribute('data-current-group', 'true')
})
