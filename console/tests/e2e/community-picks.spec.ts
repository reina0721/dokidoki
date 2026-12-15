import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('curators edit weekly picks as rows and preserve the item DTO', async ({ page }) => {
  const issue = { issueNumber: 42, title: 'Editor selection', status: 'draft', updatedAt: 1,
    items: [{ kind: 'article', targetId: 'art-17', editorialBlurb: 'Original blurb', badge: 'Feature', sortOrder: 7 }] }
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: ['curator'], permissions: ['admin.discovery.curate'] },
    '/api/v1/discovery/weekly-picks': [issue],
  })
  const writes: unknown[] = []
  await page.route('**/api/v1/admin/discovery/weekly-picks/42', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: issue } })
  })
  await page.goto('/community/structure?tab=discovery')
  const issueRow = page.getByRole('row').filter({ hasText: issue.title })
  await issueRow.getByRole('button', { name: 'Edit', exact: true }).click()
  const items = page.getByRole('region', { name: 'Curated items' })
  await expect(items).toBeVisible()
  await expect(items.getByRole('textbox', { name: 'Target ID', exact: true })).toHaveValue('art-17')
  const save = page.getByRole('button', { name: 'Save', exact: true })
  await items.getByRole('button', { name: 'Add item' }).click()
  await expect(save).toBeDisabled()
  const added = items.getByRole('group', { name: 'Item 2', exact: true })
  await added.getByRole('textbox', { name: 'Target ID' }).fill('vid-22')
  await added.getByRole('textbox', { name: 'Editorial note' }).fill(' Second choice ')
  await items.getByRole('button', { name: 'Add item' }).click()
  await items.getByRole('group', { name: 'Item 3', exact: true }).getByRole('button', { name: 'Remove item' }).click()
  await save.click()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0]).toMatchObject({ items: [
    { kind: 'article', targetId: 'art-17', editorialBlurb: 'Original blurb', badge: 'Feature', sortOrder: 7 },
    { kind: 'video', targetId: 'vid-22', editorialBlurb: 'Second choice', sortOrder: 8 },
  ] })
})
