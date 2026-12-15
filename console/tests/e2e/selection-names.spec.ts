import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('each matrix checkbox names its role and permission', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/rbac/roles': [
      { roleId: 'reviewer', name: 'Reviewer', permissions: [] },
      { roleId: 'editor', name: 'Editor', permissions: ['videos.read'] },
    ],
    '/api/v1/admin/rbac/permissions': [
      { permissionId: 'read-video', code: 'videos.read' },
      { permissionId: 'edit-video', code: 'videos.edit' },
    ],
  })
  await page.goto('/identity/rbac')
  const matrix = page.getByRole('table')
  await expect(matrix.getByRole('checkbox')).toHaveCount(4)
  const checkbox = matrix.getByRole('checkbox', { name: 'Reviewer · videos.edit', exact: true })
  await expect(checkbox).not.toBeChecked()
  await checkbox.focus()
  await page.keyboard.press('Space')
  await expect(checkbox).toBeChecked()
  await expect(matrix.getByRole('checkbox', { name: 'Editor · videos.read', exact: true })).toBeChecked()
})

test('the batch checkbox identifies its moderation case independently of the preview radio', async ({ page }) => {
  const item = {
    caseId: 'case-17', targetType: 'video', targetId: 'vid-18', status: 'open', priorityScore: 2,
    reportCount: 1, reasonCounts: {}, snapshot: { title: 'Example upload' },
  }
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/moderation/cases': [item],
    '/api/v1/admin/moderation/cases/case-17': { case: item, reports: [], actions: [] },
  })
  await page.goto('/moderation/workbench')
  await expect(page.getByRole('radio', { name: /Example upload/ })).toBeVisible()
  const checkbox = page.getByRole('checkbox', { name: 'Case case-17 · Example upload', exact: true })
  await checkbox.focus()
  await page.keyboard.press('Space')
  await expect(checkbox).toBeChecked()
})

test('a sensitive-word switch names its word and the setting', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/moderation/sensitive-words': [
      { wordId: 'word-12', word: 'example', tier: 'mask', enabled: true },
    ],
  })
  await page.goto('/moderation/sensitive-words')
  const row = page.getByRole('row').filter({ has: page.getByText('example', { exact: true }) })
  await expect(row.getByRole('switch')).toBeVisible()
  await expect(row.getByRole('switch', { name: 'Enabled · example', exact: true })).toBeChecked()
})
