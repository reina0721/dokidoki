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

test('tab stage transitions execute bidirectional out-in directionality with zero frame overlap', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated')
  await page.goto('/community/content')

  const stage = page.locator('.dk-community-page .dk-stage').first()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'initial')
  await expect(stage.locator('> .dk-stage__frame')).toHaveCount(1)

  await page.getByRole('tab', { name: 'Articles', exact: true }).click()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'forward')
  await expect(stage.locator('> .dk-stage__frame')).toHaveCount(1)

  await page.getByRole('tab', { name: 'Moments', exact: true }).click()
  await expect(stage).toHaveAttribute('data-dk-stage-dir', 'backward')
  await expect(stage.locator('> .dk-stage__frame')).toHaveCount(1)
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

test('refreshing an already-resolved empty table (total: 0) keeps EmptyState stable with zero fake skeleton overlap', async ({ page }) => {
  let holdRefresh = false
  let releaseRefresh!: () => void
  const refreshGate = new Promise<void>(resolve => { releaseRefresh = resolve })

  await page.setViewportSize({ width: 1360, height: 820 })
  await mockConsole(page, 'authenticated')
  await page.route('**/api/v1/admin/wiki/entries**', async route => {
    if (holdRefresh) await refreshGate
    await route.fulfill({
      json: {
        data: [],
        meta: { page: { page: 1, pageSize: 20, total: 0, hasMore: false } },
      },
    })
  })

  await page.goto('/community/content?tab=wiki')
  await expect(page.locator('.dk-table .dk-empty')).toBeVisible()
  await expect(page.locator('.dk-table__footer')).toContainText('0')

  holdRefresh = true
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  try {
    await expect(page.locator('.dk-table__viewport > .dk-linear-progress')).toBeVisible()
    await expect(page.locator('.dk-table .dk-empty')).toBeVisible()
    await expect(page.locator('.dk-table__skeleton-row')).toHaveCount(0)
    await expect(page.locator('.dk-table__header')).toHaveCount(0)
  } finally {
    releaseRefresh()
  }
  await expect(page.locator('.dk-table__viewport > .dk-linear-progress')).toHaveCount(0)
})

test('reduced motion zeroes durations on route transitions, stage transitions, and skeletons', async ({ page }) => {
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
    await expect(workPage).toHaveCSS('transition-duration', '0s')
    await expect(skeleton).toHaveCSS('animation-duration', '0s')
    await expect(skeleton).toHaveCSS('background-image', 'none')
  } finally {
    release()
  }
})

test('DkStateTransition exits infinite-shimmer skeletons via CSS transition timing without waiting 1450ms', async ({ page }) => {
  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/bi/overview': {
      range: { from: '2026-12-07', to: '2026-12-13' },
      latest: { dayKey: '2026-12-13', dau: 28450, mau: 196200, newUsers: 680, activeCreators: 1240, stickiness: 0.145 },
      totals: { newUsers: 4120 },
      series: [{ dayKey: '2026-12-13', dau: 28450, mau: 196200, newUsers: 680, activeCreators: 1240, stickiness: 0.145 }],
    },
  })
  const started = Date.now()
  await page.goto('/')
  await expect(page.locator('.dk-stat-card__num').filter({ hasText: '28,450' })).toBeVisible({ timeout: 900 })
  expect(Date.now() - started).toBeLessThan(1200)
})
