import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('danmaku inspection validates the part and time window before querying', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const reads: URL[] = []
  await page.route('**/videos/*/danmaku**', route => {
    reads.push(new URL(route.request().url()))
    return route.fulfill({ json: { data: [] } })
  })
  await page.goto('/video/patrol?tab=danmaku')
  const ref = page.getByRole('searchbox', { name: 'Video Reference' })
  const part = page.getByRole('spinbutton', { name: 'Part ID' })
  const from = page.getByRole('spinbutton', { name: 'From (s)' })
  const to = page.getByRole('spinbutton', { name: 'To (s)' })
  const load = page.getByRole('button', { name: 'Load', exact: true })
  await ref.fill('DK123')
  await part.fill('10001')
  await ref.press('Enter')
  await expect(load).toBeDisabled()
  await part.fill('2.5')
  await expect(load).toBeDisabled()
  await part.fill('3')
  await from.fill('12')
  await to.fill('4')
  await to.press('Enter')
  await expect(load).toBeDisabled()
  expect(reads).toEqual([])
  await to.fill('15')
  await to.press('Enter')
  await expect.poll(() => reads.length).toBe(1)
  expect(reads[0]!.pathname).toBe('/api/v1/videos/DK123/danmaku')
  expect(reads[0]!.searchParams.get('partId')).toBe('3')
  expect(reads[0]!.searchParams.get('fromSeconds')).toBe('12')
  expect(reads[0]!.searchParams.get('toSeconds')).toBe('15')
})

test('appeal-only reviewers can inspect the appeal without losing it to an unavailable user governance tab', async ({ page }) => {
  const appeal = { appealId: 'appeal-fixture', penaltyId: 'penalty-fixture', uid: 51, status: 'pending', statement: 'Fixture appeal', evidenceAssetKeys: [], createdAt: 1767225600000 }
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/permissions': { roles: ['reviewer'], permissions: ['admin.moderation.appeals.review'] },
    '/api/v1/admin/appeals': [appeal],
  })
  await page.goto('/moderation/appeals-jury')
  await page.getByRole('row').filter({ hasText: 'appeal-fixture' }).getByRole('button').last().click()
  await expect(page.getByRole('dialog').getByText('uid:51', { exact: true })).toBeVisible()
  await expect(page.getByText('Manage User Governance', { exact: true })).toHaveCount(0)
})

test('an article decision requires the matching full body and a failed preview can be retried', async ({ page }) => {
  const article = { articleId: 'article-fixture', title: 'Review this article', summary: 'Preview summary only', authorUid: 42, tags: [], tagIds: [], status: 'pending', ageRating: 'all', currentRevision: 2, createdAt: '2026-01-01T00:00:00Z', wordCount: 400, youthPoolApproved: false }
  await mockConsole(page, 'authenticated', { '/api/v1/admin/articles/pending': [article] })
  let bodyReady = false
  let releaseBody!: () => void
  const pendingBody = new Promise<void>(resolve => { releaseBody = resolve })
  const approvals: unknown[] = []
  await page.route('**/admin/articles/article-fixture/approve', route => {
    approvals.push(route.request().postDataJSON())
    return route.fulfill({ json: { data: { ...article, status: 'published' } } })
  })
  await page.route('**/admin/articles/pending/article-fixture', async route => {
    if (!bodyReady) return route.fulfill({ status: 404, json: { error: { code: 'articles.not_found' } } })
    await pendingBody
    return route.fulfill({ json: { data: { ...article, format: 'ast', markdown: '', sanitizedHtml: '<p>Complete article evidence</p>' } } })
  })
  await page.goto('/community/content?tab=articles')
  await page.getByRole('row').filter({ hasText: 'Review this article' }).getByRole('button', { name: 'Review', exact: true }).click()
  const approve = page.getByRole('button', { name: 'Approve', exact: true })
  await expect(approve).toBeDisabled()
  const alert = page.getByRole('alert').filter({ has: page.getByRole('button') })
  await expect(alert).toBeVisible()
  bodyReady = true
  await alert.getByRole('button').click()
  await expect(approve).toBeDisabled()
  expect(approvals).toEqual([])
  releaseBody()
  await expect(page.getByText('Complete article evidence')).toBeVisible()
  await expect(approve).toBeEnabled()
  await approve.click()
  await expect.poll(() => approvals).toEqual([{ youthPoolApproved: false }])
})

test('a failed case detail can be retried without losing the selected case', async ({ page }) => {
  const item = { caseId: 'case-17', targetType: 'video', targetId: 'vid-18', status: 'open', priorityScore: 2, reportCount: 1, reasonCounts: {}, snapshot: { title: 'Evidence on retry' } }
  await mockConsole(page, 'authenticated', { '/api/v1/admin/moderation/cases': [item] })
  let recovered = false
  await page.route('**/admin/moderation/cases/case-17', route => recovered
    ? route.fulfill({ json: { data: { case: item, reports: [], actions: [] } } })
    : route.fulfill({ status: 404, json: { error: { code: 'moderation.case_not_found' } } }))
  await page.goto('/moderation/workbench?caseId=case-17')
  const error = page.getByRole('alert').filter({ has: page.getByRole('button') })
  await expect(error).toBeVisible()
  recovered = true
  await error.getByRole('button').click()
  await expect(page.getByRole('heading', { name: 'Evidence on retry' })).toBeVisible()
})

test('QA-only reviewers keep sample review actions and see unavailable metrics until the audit request succeeds', async ({ page }) => {
  const sample = { sampleId: 'sample-fixture', caseId: 'case-17', status: 'pending', targetType: 'video', targetId: 'video-fixture', originalDecision: 'dismiss', drawnAt: 1767225600000 }
  await mockConsole(page, 'authenticated', { '/api/v1/me/permissions': { roles: ['reviewer'], permissions: ['admin.moderation.qa.manage'] } })
  let recovered = false
  await page.route('**/admin/moderation/qa-samples?**', route => recovered
    ? route.fulfill({ json: { data: { items: [sample], stats: { totalSamples: 1, reviewedCount: 0, accurateCount: 0, overturnedCount: 0, accuracyRate: 0 } } } })
    : route.fulfill({ status: 403, json: { error: { code: 'forbidden' } } }))
  await page.goto('/moderation/workbench?tab=qa')
  const error = page.getByRole('alert').filter({ has: page.getByRole('button') })
  await expect(error).toBeVisible()
  const metrics = page.locator('.dk-qa-kpis .dk-stat-card__value')
  await expect(metrics.first()).toHaveText('—')
  recovered = true
  await error.getByRole('button').click()
  const row = page.getByRole('row').filter({ hasText: 'sample-fixture' })
  await expect(row).toBeVisible()
  await expect(row.getByText('Open Case', { exact: true })).toHaveCount(0)
  await expect(row.getByRole('button')).toHaveCount(1)
  await expect(metrics.first()).toHaveText('1')
  await expect(metrics.last()).toHaveText('—')
})

test('governance keeps the exact UID and clears the previous person’s sanction drafts', async ({ page }) => {
  const appeal = { appealId: 'appeal-cross', penaltyId: 'penalty-1', uid: 51, status: 'pending', statement: 'Fixture appeal', evidenceAssetKeys: [], createdAt: 1767225600000 }
  await mockConsole(page, 'authenticated', { '/api/v1/admin/appeals': [appeal] })
  const lookups: string[] = []
  await page.route('**/admin/users/*/capability-restrictions**', route => {
    expect(route.request().method()).toBe('GET')
    lookups.push(new URL(route.request().url()).pathname)
    return route.fulfill({ json: { data: [] } })
  })
  await page.goto('/moderation/appeals-jury')
  await page.getByRole('row').filter({ hasText: 'appeal-cross' }).getByRole('button').last().click()
  await page.getByText('Manage User Governance', { exact: true }).click()
  const uid = page.getByRole('spinbutton', { name: 'Target User UID' })
  const load = page.getByRole('button', { name: 'Load User', exact: true })
  await expect(uid).toHaveValue('51')
  await expect.poll(() => lookups).toEqual(['/api/v1/admin/users/51/capability-restrictions'])
  const reasons = page.getByRole('textbox', { name: 'Reason', exact: true })
  await reasons.first().fill('Only applies to UID 51')
  await reasons.last().fill('Credit decision for UID 51')
  await uid.fill('53.9')
  await uid.press('Enter')
  await expect.soft(load).toBeDisabled({ timeout: 2000 })
  await expect.soft(page.getByRole('button', { name: 'Apply Restriction', exact: true })).toHaveCount(0, { timeout: 2000 })
  await uid.fill('52')
  await load.click()
  await expect.poll(() => lookups).toEqual(['/api/v1/admin/users/51/capability-restrictions', '/api/v1/admin/users/52/capability-restrictions'])
  await expect.soft(reasons.first()).toHaveValue('', { timeout: 2000 })
  await expect(reasons.last()).toHaveValue('')
})
