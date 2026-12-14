import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('an unavailable video queue cannot be mistaken for a cleared queue', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.route('**/admin/videos/pending**', route => route.fulfill({ status: 503, json: { error: { code: 'unavailable' } } }))
  await page.goto('/video/pending')
  await expect(page.getByRole('alert').filter({ hasText: 'Could not load records' })).toBeVisible({ timeout: 20000 })
})

test('an article-only moderator opens directly on the permitted queue', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: [], permissions: ['admin.articles.moderate'] },
  })
  await page.goto('/community/content?tab=moments')
  await expect(page.getByRole('tab', { name: 'Articles' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: 'Moments' })).toHaveCount(0)
})

test('annual report generation identifies an all-account run before enqueueing', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const writes: string[] = []
  page.on('request', req => { if (req.method() === 'POST' && req.url().includes('/annual-reports/')) writes.push(req.url()) })
  await page.goto('/community/culture?tab=economy')
  const trigger = page.getByRole('button', { name: 'Enqueue Generation Job' })
  await trigger.click()
  const dialog = page.getByRole('alertdialog')
  await expect(dialog).toBeVisible()
  await expect(page.getByText(/· All accounts$/)).toBeVisible()
  expect(writes).toHaveLength(0)
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(dialog).toBeHidden()
  expect(writes).toHaveLength(0)
})

test('blank custom duration cannot submit a permanent restriction', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/users/108': { accountId: 'target-account', uid: 108, username: 'member108', roles: ['user'] },
  })
  await page.goto('/moderation/appeals-jury?tab=governance&uid=108')
  const apply = page.getByRole('button', { name: 'Apply Restriction', exact: true })
  const governance = page.getByRole('tab', { name: 'User Governance' })
  if (await governance.getAttribute('aria-selected') !== 'true') await governance.click()
  const duration = page.getByRole('combobox', { name: 'Duration', exact: true })
  await duration.click()
  await page.getByRole('option', { name: 'Custom (seconds)' }).click()
  await page.getByRole('textbox', { name: 'Reason', exact: true }).first().fill('Policy review')
  await expect(apply).toBeDisabled()
  await page.getByRole('spinbutton', { name: 'Custom Duration (seconds)' }).fill('90')
  await expect(apply).toBeEnabled()
  await apply.click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  await expect(page.getByText(/UID #108.*90.*Policy review/)).toBeVisible()
})

test('narrow data tables keep column headers and cells aligned while scrolling', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/moderation/sensitive-words': [{ wordId: 'word-12', word: 'example', tier: 'mask', enabled: true }],
  })
  await page.setViewportSize({ width: 820, height: 900 })
  await page.goto('/moderation/sensitive-words')
  const viewport = page.locator('.dk-table__viewport')
  await expect(viewport.getByRole('switch')).toBeVisible()
  const result = await viewport.evaluate(el => {
    el.scrollLeft = el.scrollWidth
    const headers = [...el.querySelectorAll('[role=columnheader]')].map(x=>x.getBoundingClientRect())
    const cells = [...el.querySelectorAll('[role=rowgroup] [role=cell]')].map(x=>x.getBoundingClientRect())
    return { scroll: el.scrollLeft, sticky: getComputedStyle(el.querySelector('.dk-table__header')!).position,
      delta: headers.map((bound,i) => Math.max(Math.abs(bound.left-cells[i]!.left), Math.abs(bound.right-cells[i]!.right))) }
  })
  expect(result.scroll).toBeGreaterThan(0)
  expect(result.sticky).toBe('sticky')
  expect(Math.max(...result.delta)).toBeLessThanOrEqual(1)
})

test('table filtering preserves other route parameters', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/moderation/sensitive-words?tab=lexicon&context=workbench')
  const search = page.locator('main [data-dk-search] input')
  await search.fill('example')
  await expect(page).toHaveURL(url => url.searchParams.get('q') === 'example')
  const url = new URL(page.url())
  expect(url.searchParams.get('tab')).toBe('lexicon')
  expect(url.searchParams.get('context')).toBe('workbench')
})
