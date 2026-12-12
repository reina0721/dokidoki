import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const wiki = { tagId: 11, canonicalTagId: 11, displayName: 'Music', names: [], parents: [], children: [], synonyms: [], usageCount: 0, subscriberCount: 8, featuredCount: 0 }
test('tag merge previews both IDs and sends a single confirmed request', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/tags/11/wiki': wiki })
  const writes: unknown[] = []
  await page.route('**/admin/tags/11/merge', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: { sourceTagId: 11, canonicalTagId: 22, repointedAliasCount: 2, movedSubscribers: 8 } } })
  })
  await page.goto('/video/tags?tagId=11')
  const target = page.getByRole('spinbutton', { name: 'Canonical Target Tag ID' })
  await target.fill('22')
  await target.press('Enter')
  const dialog = page.locator('.dk-dialog[data-state="open"]')
  await expect(dialog).toContainText('#11')
  await expect(dialog).toContainText('#22')
  expect(writes).toEqual([])
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Merge Alias' }).click()
  await dialog.getByRole('button', { name: 'Merge Alias' }).click()
  await expect.poll(() => writes).toEqual([{ targetTagId: 22 }])
  await expect(page.getByText(/repointed 2 aliases, moved 8 subscribers/i)).toBeVisible()
})

test('danmaku-only patrol opens the correct queue and confirms the site-wide migration limit', async ({ page }) => {
  await mockConsole(page, 'authenticated', { '/api/v1/me/permissions': { roles: ['moderator'], permissions: ['admin.danmaku.moderate'] } })
  const writes: unknown[] = []
  await page.route('**/admin/danmaku/migrate-parts', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: { matchedCount: 12, modifiedCount: 12, remainingCount: 0 } } })
  })
  await page.goto('/video/patrol?tab=comments')
  await expect(page.getByRole('tab', { name: 'Danmaku Patrol' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: 'Comments Patrol' })).toHaveCount(0)
  await page.getByRole('tab', { name: 'Part Migration' }).click()
  const limit = page.getByRole('spinbutton', { name: 'Batch Limit' })
  await limit.fill('23')
  await limit.press('Enter')
  const dialog = page.locator('.dk-dialog[data-state="open"]')
  await expect(dialog).toContainText('23')
  expect(writes).toEqual([])
  await dialog.getByRole('button', { name: 'Run Migration Batch' }).click()
  await expect.poll(() => writes).toEqual([{ limit: 23 }])
  await expect(page.locator('.dk-stat-card').filter({ hasText: 'Modified This Batch' }).locator('.dk-stat-card__value')).toHaveText('12')
})

test('queue navigation does not change the selected video while a dialog is open', async ({ page }) => {
  const video = { status: 'pending', author: { uid: 7, username: 'Creator' }, tagIds: [], duration: 60, watchedCount: 0, parts: [], collaborators: [], sourceUrls: [] }
  await mockConsole(page, 'authenticated', { '/api/v1/admin/videos/pending': [
    { ...video, title: 'First submission', videoUuid: '01900000-0000-7000-8000-000000000001' },
    { ...video, title: 'Second submission', videoUuid: '01900000-0000-7000-8000-000000000002' },
  ] })
  await page.goto('/video/pending')
  const selected = page.locator('.dk-queue-row--active')
  await expect(selected).toContainText('First submission')
  await page.getByRole('button', { name: 'Appearance', exact: true }).click()
  const dialog = page.locator('.dk-dialog[data-state="open"]')
  await expect(dialog).toBeVisible()
  await dialog.locator('.dk-dialog__heading').evaluate(el => el.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true, composed: true })))
  await expect(selected).toContainText('First submission')
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await page.getByRole('heading', { level: 1 }).click()
  await page.keyboard.press('j')
  await expect(selected).toContainText('Second submission')
})

test('the dashboard distinguishes an unknown pending-video total from an empty first page', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  let response: unknown = { data: [] }
  await page.route('**/admin/videos/pending**', route => route.fulfill({ json: response }))
  await page.goto('/')
  const card = page.locator('.dk-stat-card').filter({ hasText: 'Pending Videos' })
  await expect(card).toContainText('Unable to load pending video count')
  await expect(card.locator('.dk-stat-card__value')).toHaveText('—')
  response = { data: [], meta: { page: { page: 1, pageSize: 1, hasMore: false } } }
  await page.reload()
  await expect(card.locator('.dk-stat-card__value')).toHaveText('0')
})

test('rejection confirms the selected submission and retains the creator-facing reason', async ({ page }) => {
  const uuid = '01900000-0000-7000-8000-000000000011'
  await mockConsole(page, 'authenticated', { '/api/v1/admin/videos/pending': [{
    videoUuid: uuid, title: 'Cooking class', status: 'pending', author: { uid: 11, username: 'Cook' },
    duration: 60, watchedCount: 0, tagIds: [], parts: [],
  }] })
  const writes: unknown[] = []
  await page.route('**/admin/videos/' + uuid + '/reject', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: {} } })
  })
  await page.goto('/video/pending')
  const reason = page.getByRole('textbox', { name: /Rejection Reason/ })
  await reason.fill('Missing audio track')
  await page.getByRole('button', { name: 'Reject Submission' }).click()
  const dialog = page.locator('.dk-dialog[data-state="open"]')
  await expect(dialog).toContainText(uuid)
  await expect(dialog).toContainText('Cooking class')
  await expect(dialog).toContainText('Missing audio track')
  expect(writes).toEqual([])
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(reason).toHaveValue('Missing audio track')
  await page.getByRole('button', { name: 'Reject Submission' }).click()
  await dialog.getByRole('button', { name: 'Reject Submission' }).click()
  await expect.poll(() => writes).toEqual([{ reason: 'Missing audio track' }])
})
