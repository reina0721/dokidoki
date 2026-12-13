import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

function profile(uid: number) {
  return {
    uid, accountId: 'account-' + uid, username: 'operator-' + uid, nickname: 'Customer success and localization reviewer ' + uid,
    roles: ['regional-moderation-reviewer', 'community-support-coordinator', 'member'],
    pendingReview: true, updatedAt: '2026-11-19T12:00:00Z',
  }
}
async function users(page: Page, pending?: () => Promise<void>) {
  await mockConsole(page, 'authenticated')
  await page.route('**/api/v1/admin/users?**', async route => {
    const query = new URL(route.request().url()).searchParams
    const n = Number(query.get('page') || '1'), size = Number(query.get('pageSize') || '20')
    if (n === 2) await pending?.()
    await route.fulfill({ json: {
      data: Array.from({ length: size }, (_, i) => profile((n - 1) * size + i + 1)),
      meta: { page: { page: n, pageSize: size, total: size * 3, hasMore: n < 3 } },
    } })
  })
}

test('long role labels stay within their cells and variable rows never overlap at either scroll edge', async ({ page }) => {
  await page.setViewportSize({ width: 820, height: 900 })
  await users(page)
  await page.goto('/identity/users?pageSize=100')
  const table = page.getByRole('table')
  await expect(table.getByRole('button', { name: 'Inspect 1', exact: true })).toBeAttached()
  for (const edge of ['start', 'end'] as const) {
    if (edge === 'end') {
      await table.evaluate(el => { el.scrollTop = el.scrollHeight; el.scrollLeft = el.scrollWidth })
      await expect(table.getByRole('button', { name: 'Inspect 100', exact: true })).toBeAttached()
    }
    const measured = await table.evaluate(el => {
      const rows = [...el.querySelectorAll<HTMLElement>('[role=rowgroup] [role=row]')]
      const headers = [...el.querySelectorAll('[role=columnheader]')].map(h => h.getBoundingClientRect())
      const error = rows.flatMap(row => {
        const rect = row.getBoundingClientRect()
        return [...row.querySelectorAll(':scope > [role=cell]')].flatMap((cell, i) => {
          const c = cell.getBoundingClientRect()
          const content = [...cell.querySelectorAll('.dk-badge')].map(x => x.getBoundingClientRect())
          const outside = content.some(b => b.left < c.left - 1 || b.right > c.right + 1 || b.top < rect.top - 1 || b.bottom > rect.bottom + 1)
          return outside || Math.abs(headers[i]!.left - c.left) > 1 ? [row.getAttribute('aria-rowindex') + '/' + i] : []
        })
      })
      return { rowCount: rows.length, error }
    })
    expect(measured.rowCount).toBeLessThan(100)
    expect(measured.error).toEqual([])
  }
})

test('page changes clear stale row actions, preserve the selected column and start at the first new row', async ({ page }) => {
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.setViewportSize({ width: 820, height: 900 })
  await users(page, () => gate)
  await page.goto('/identity/users?pageSize=100')
  const table = page.getByRole('table')
  await expect(table.getByRole('button', { name: 'Inspect 1', exact: true })).toBeAttached()
  await table.evaluate(el => { el.scrollTop = el.scrollHeight; el.scrollLeft = el.scrollWidth })
  const x = await table.evaluate(el => el.scrollLeft)
  expect(x).toBeGreaterThan(0)
  await expect(table.getByRole('button', { name: 'Inspect 100', exact: true })).toBeAttached()
  const request = page.waitForRequest(req => new URL(req.url()).searchParams.get('page') === '2')
  const next = page.getByRole('button', { name: 'Next page', exact: true })
  await next.click()
  await request
  try {
    await expect(page.locator('.dk-table')).toHaveAttribute('aria-busy', 'true')
    await expect(page.locator('.dk-table__header .dk-linear-progress')).toBeVisible()
    await expect(table.locator('[role=rowgroup]')).toHaveAttribute('inert', '')
    await expect(table.locator('[role=rowgroup]')).toHaveClass(/dk-table__body--stale/)
    await expect(next).toBeDisabled()
  } finally { release() }
  await expect(table.locator('[role=rowgroup]')).not.toHaveAttribute('inert')
  await expect(table.getByRole('button', { name: 'Inspect 101', exact: true })).toBeAttached()
  await expect.poll(() => table.evaluate(el => el.scrollTop)).toBe(0)
  await expect.poll(() => table.evaluate(el => el.scrollLeft)).toBe(x)
  const inspect = table.getByRole('button', { name: 'Inspect 101', exact: true })
  await inspect.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(url => url.searchParams.get('uid') === '101')
})

for (const state of ['empty', 'failed'] as const) {
  test(state + ' copyright lists have no offscreen headers or empty horizontal scrollbar', async ({ page }) => {
    await page.setViewportSize({ width: 713, height: 820 })
    await mockConsole(page, 'authenticated')
    if (state === 'failed') await page.route('**/api/v1/admin/copyright/claims**', route =>
      route.fulfill({ status: 503, json: { error: { code: 'service.unavailable' } } }))
    await page.goto('/moderation/copyright')
    const viewport = page.locator('.dk-table__viewport')
    await expect(viewport.locator('.dk-empty')).toBeVisible()
    if (state === 'failed') await expect(viewport.getByRole('button', { name: 'Retry' })).toBeEnabled()
    expect(await viewport.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
    await expect(viewport.getByRole('columnheader')).toHaveCount(0)
  })
}
