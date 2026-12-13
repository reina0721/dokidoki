import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('sticky topbar elevates cleanly on scroll and honors flat appearance mode', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 420 })
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  await expect(page.locator('.dk-overview-panels')).toBeVisible()
  const topbar = page.locator('.dk-topbar')
  await expect(topbar).not.toHaveAttribute('data-scrolled', 'true')

  await page.evaluate(() => window.scrollTo(0, 140))
  await expect(topbar).toHaveAttribute('data-scrolled', 'true')
  await expect(topbar).not.toHaveCSS('box-shadow', 'none')

  await page.evaluate(() => {
    document.documentElement.dataset.flat = 'true'
  })
  await expect(topbar).toHaveCSS('box-shadow', 'none')

  await page.evaluate(() => window.scrollTo(0, 0))
  await expect(topbar).not.toHaveAttribute('data-scrolled', 'true')
})

test('tab stage transitions track forward and backward spatial direction while mounting immediately', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated')
  await page.goto('/community/content')

  const stage = page.locator('.dk-community-page .dk-stage').first()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'initial')

  await page.getByRole('tab', { name: 'Articles', exact: true }).click()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'forward')

  await page.getByRole('tab', { name: 'Moments', exact: true }).click()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'backward')
})

test('cold table load aligns column skeletons and warm refresh glides header progress without collapsing rows', async ({ page }) => {
  let releaseInitial!: () => void
  const initialGate = new Promise<void>(resolve => { releaseInitial = resolve })
  let releaseRefresh!: () => void
  let holdRefresh = false
  const refreshGate = new Promise<void>(resolve => { releaseRefresh = resolve })

  await page.setViewportSize({ width: 1280, height: 840 })
  await mockConsole(page, 'authenticated')
  await page.route('**/api/v1/admin/users?**', async route => {
    await initialGate
    if (holdRefresh) await refreshGate
    await route.fulfill({
      json: {
        data: [
          {
            uid: 1,
            accountId: 'acc-1',
            username: 'creator-1',
            nickname: 'Creator One',
            roles: ['member'],
            pendingReview: false,
            updatedAt: '2026-12-01T00:00:00Z',
          },
        ],
        meta: { page: { page: 1, pageSize: 20, total: 1, hasMore: false } },
      },
    })
  })

  await page.goto('/identity/users')
  try {
    const skeletonRows = page.locator('.dk-table__skeleton-row')
    await expect(skeletonRows).toHaveCount(6)
    const headersCount = await page.locator('.dk-table__header [role="columnheader"]').count()
    await expect(skeletonRows.first().locator('.dk-table__td')).toHaveCount(headersCount)
  } finally {
    releaseInitial()
  }

  await expect(page.getByText('@creator-1')).toBeVisible()
  holdRefresh = true
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  try {
    await expect(page.locator('.dk-table__header .dk-linear-progress')).toBeVisible()
    await expect(page.getByText('@creator-1')).toBeVisible()
    await expect(page.locator('.dk-table__skeleton-row')).toHaveCount(0)
  } finally {
    releaseRefresh()
  }
  await expect(page.locator('.dk-table__header .dk-linear-progress')).toHaveCount(0)
})

test('reduced motion zeroes durations on page arrival, stage transitions, and skeletons', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await mockConsole(page, 'authenticated')
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/admin/users?**', async route => {
    await gate
    await route.fulfill({ json: { data: [], meta: { page: { page: 1, pageSize: 20, total: 0, hasMore: false } } } })
  })

  await page.goto('/')
  await expect(page.locator('html')).not.toHaveAttribute('data-dk-navigated', 'true')
  await page.getByRole('link', { name: 'Users & Profiles', exact: true }).click()
  try {
    await expect(page.locator('html')).toHaveAttribute('data-dk-navigated', 'true')
    const workPage = page.locator('.dk-work-page')
    const skeleton = page.locator('.dk-skeleton').first()
    await expect(workPage).toHaveCSS('animation-duration', '0s')
    await expect(skeleton).toHaveCSS('animation-duration', '0s')
    await expect(skeleton).toHaveCSS('background-image', 'none')
  } finally {
    release()
  }
})
