import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const root = '/api/v1/admin/bi/'
const range = { from: '2026-10-01', to: '2026-10-03', days: 3 }
const latest = { dayKey: range.to, dau: 42, mau: 120, newUsers: 2, stickiness: 0.35, activeCreators: 6 }
const delta = { current: 42, previous: 40, change: 2, changeRate: 0.05 }
const overview = {
  range, latest, series: [{ ...latest, dayKey: range.from, newUsers: 5 }, latest],
  totals: { newUsers: 7, interactions: 39, contentCreated: 15, contentConsumed: 52 },
  deltas: { dau: delta, mau: delta, newUsers: delta, interactions: delta },
}
const flow = { activeCreators: 3, createdTotal: 15, createdByGenre: { article: 11, video: 4 }, consumedViews: 23, consumedReads: 17, consumedPlays: 12, consumedTotal: 52, interactions: 39 }
const moderation = { backlog: 23, resolved: 19, avgSlaSeconds: 84, breachedSla: 3, breachRate: 0.1579 }
const revenue = { grossCents: 9347, coinIssued: 287, coinSpent: 312, netCoinDelta: -25, coinVelocity: 1.0871 }
const reports = {
  [root + 'overview']: overview,
  [root + 'retention']: { range, cohorts: [{ cohortDay: range.from, cohortSize: 80, d1Retained: 40, d7Retained: 20, d30Retained: 8, d1Rate: 0.5, d7Rate: 0.25, d30Rate: 0.1, computedAt: '2026-11-11T00:00:00Z' }], weightedAverage: { totalCohortSize: 80, d1Rate: 0.5, d7Rate: 0.25, d30Rate: 0.1 } },
  [root + 'content-flow']: { range, totals: { ...flow, avgDailyActiveCreators: 3 }, series: [{ dayKey: range.from, ...flow }] },
  [root + 'moderation-sla']: { range, slaTargetSeconds: 3600, summary: { latestBacklog: 23, totalResolved: 19, avgSlaSeconds: 84, totalBreached: 3, breachRate: 0.1579 }, series: [{ dayKey: range.from, ...moderation }] },
  [root + 'revenue']: { range, summary: revenue, series: [{ dayKey: range.from, ...revenue }] },
}

test('BI and dashboard use measured snapshots and period totals; each report has readable data', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  await page.goto('/overview/analytics')
  const main = page.getByRole('main')
  for (const [metric, value] of [['Daily Active Users', '42'], ['Monthly Active Users', '120'], ['New Accounts', '7'], ['DAU / MAU Stickiness', '35%']] as const) {
    await expect(main.locator('.dk-stat-card').filter({ hasText: metric }).locator('.dk-stat-card__value')).toHaveText(value)
  }
  await expect(main.getByRole('img', { name: 'Daily active users' })).toBeVisible()
  for (const [tab, distinctive] of [['Cohort Retention', '50%'], ['Content Flow', 'article'], ['Moderation SLA', '84'], ['Revenue & Coins', '-25']] as const) {
    await main.getByRole('tab', { name: tab, exact: true }).click()
    await expect(main.getByRole('table')).toBeVisible()
    await expect(main.getByText(distinctive, { exact: true }).first()).toBeVisible()
  }
  await expect(main.locator('pre')).toHaveCount(0)
  await page.goto('/')
  await expect(page.locator('.dk-stat-card').filter({ has: page.getByRole('link', { name: /Daily Active Users/ }) }).locator('.dk-stat-card__value')).toHaveText('42')
})

test('missing snapshots are distinct from measured zeros', async ({ page }) => {
  await mockConsole(page, 'authenticated', { [root + 'overview']: { ...overview, series: [], latest: { ...latest, dayKey: '', dau: 0, mau: 0 }, totals: { newUsers: 0 } } })
  await page.goto('/overview/analytics')
  await expect(page.getByText('No snapshots in this period', { exact: true })).toBeVisible()
  await expect(page.locator('.dk-stat-card__value').first()).toHaveText('—')
  await page.route('**/bi/overview**', route => route.fulfill({ json: { data: { ...overview, latest: { ...latest, dau: 0, stickiness: 0 } } } }))
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(page.locator('.dk-stat-card__value').first()).toHaveText('0')
})

test('a read-only analyst can retry a failed report without access to maintenance', async ({ page }) => {
  await mockConsole(page, 'authenticated', { ...reports, '/api/v1/me/permissions': { roles: ['analyst'], permissions: ['admin.bi.read'] } })
  let fails = true
  await page.route('**/bi/overview**', route => fails
    ? route.fulfill({ status: 503, json: { error: { code: 'analytics.service_unavailable' } } })
    : route.fulfill({ json: { data: overview } }))
  await page.goto('/overview/analytics')
  await expect(page.getByText('Report unavailable', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Maintenance' })).toHaveCount(0)
  fails = false
  await page.getByRole('button', { name: 'Retry', exact: true }).click()
  await expect(page.locator('.dk-stat-card__value').first()).toHaveText('42')
})


test('maintenance confirms the exact rollup range before writing', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  const writes: unknown[] = []
  await page.route('**/bi/rollup', async route => {
    writes.push(route.request().postDataJSON())
    await route.fulfill({ json: { data: { daysComputed: 14, cohortsUpdated: 0 } } })
  })
  let bounds: { from: string | null; to: string | null } | undefined
  page.on('request', req => {
    const url = new URL(req.url())
    if (url.pathname === root + 'overview') bounds = { from: url.searchParams.get('from'), to: url.searchParams.get('to') }
  })
  await page.goto('/overview/analytics')
  await expect(page.getByRole('button', { name: 'Run BI Rollup' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Maintenance' }).click()
  await page.getByRole('button', { name: 'Run BI Rollup' }).click()
  const confirm = page.locator('md-dialog[open]')
  await expect(confirm).toBeVisible()
  await confirm.getByRole('button', { name: 'Cancel' }).click()
  expect(writes).toHaveLength(0)
  await page.getByRole('button', { name: 'Run BI Rollup' }).click()
  await confirm.getByRole('button', { name: 'Recompute Now' }).click()
  await expect.poll(() => writes).toEqual([bounds])
  await expect(confirm).toHaveCount(0)
})

test('loading a report is distinct from an empty response', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  let release!: () => void
  const wait = new Promise<void>(resolve => { release = resolve })
  await page.route('**/bi/retention**', async route => {
    await wait
    await route.fulfill({ json: { data: reports[root + 'retention'] } })
  })
  await page.goto('/overview/analytics')
  await page.getByRole('tab', { name: 'Cohort Retention', exact: true }).click()
  try {
    await expect(page.getByText('Loading report…')).toBeVisible()
    await expect(page.getByText('No snapshots in this period')).toHaveCount(0)
  } finally { release() }
  await expect(page.getByRole('table')).toBeVisible()
})

for (const mode of ['light', 'dark']) {
  test('measured BI cards and daily data fit at desktop and sidebar widths in ' + mode, async ({ page }) => {
    await mockConsole(page, 'authenticated', { ...reports, '/api/v1/me/settings': { locale: 'en', themeType: mode } })
    await page.goto('/overview/analytics')
    await expect(page.locator('html')).toHaveAttribute('data-theme', mode)
    await expect(page.getByRole('table')).toBeVisible()
    for (const width of [1440, 1024, 820]) {
      await page.setViewportSize({ width, height: 900 })
      const metrics = page.locator('.bi-metrics')
      await expect.poll(() => metrics.evaluate(el => {
        const rects = [...el.querySelectorAll('.dk-stat-card')].map(c => ({
          card: c.getBoundingClientRect(), value: c.querySelector('.dk-stat-card__value')!.getBoundingClientRect(),
        }))
        return Math.max(...rects.flatMap(a => rects.filter(b => Math.abs(a.card.top - b.card.top) < 1)
          .map(b => Math.abs(a.value.top - b.value.top))))
      })).toBeLessThanOrEqual(1)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(1)
      expect(await page.locator('.bi-toolbar').evaluate(el => {
        const buttons = [...el.querySelectorAll('button, md-filled-tonal-button')].filter(x => x.checkVisibility())
        return buttons.every(x => x.getBoundingClientRect().right <= window.innerWidth + 1)
      })).toBe(true)
    }
  })
}

test('BI imports validate the event schema and never submit example events', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  const writes: unknown[] = []
  await page.route('**/bi/events', route => {
    writes.push(route.request().postDataJSON())
    return route.fulfill({ status: 201, json: { data: { accepted: 1 } } })
  })
  await page.goto('/overview/analytics')
  await page.getByRole('button', { name: 'Maintenance' }).click()
  const field = page.getByRole('textbox', { name: 'Events JSON Array' })
  await expect(field).toHaveValue('')
  const submit = page.getByRole('button', { name: 'Ingest Batch' })
  await expect(submit).toBeDisabled()
  await field.fill('[{"category":"activity","metric":"active","isCreator":"false"}]')
  await expect(submit).toBeDisabled()
  expect(writes).toEqual([])
  const events = [{ category: 'activity', metric: 'active', isCreator: false, value: 1 }]
  await field.fill(JSON.stringify(events))
  await submit.click()
  await expect.poll(() => writes).toEqual([{ events }])
  await expect(field).toHaveValue('')
})

test('a policy-rejected period shows its inclusive limit and can recover without privileged config access', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  const periods: Array<{ from: string; to: string }> = []
  await page.route('**/bi/overview**', async route => {
    const query = new URL(route.request().url()).searchParams
    const from = query.get('from')!, to = query.get('to')!
    periods.push({ from, to })
    const days = (Date.parse(to) - Date.parse(from)) / 86400000 + 1
    await route.fulfill(days > 7
      ? { status: 422, json: { error: { code: 'analytics.range_too_large', params: { maxDays: 7 } } } }
      : { json: { data: { ...overview, range: { from, to, days } } } })
  })
  await page.goto('/overview/analytics')
  await expect(page.getByText('This server allows up to 7 days per report.')).toBeVisible()
  await page.getByRole('button', { name: 'Maintenance' }).click()
  await expect(page.getByRole('button', { name: 'Run BI Rollup' })).toBeDisabled()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Use last 7 days of this period' }).click()
  await expect(page.locator('.dk-stat-card__value').first()).toHaveText('42')
  expect(periods).toHaveLength(2)
  expect(periods[1]!.to).toBe(periods[0]!.to)
  expect(Date.parse(periods[1]!.to) - Date.parse(periods[1]!.from)).toBe(6 * 86400000)
})

test('a failed refresh distinguishes cached values from lost read access', async ({ page }) => {
  await mockConsole(page, 'authenticated', reports)
  let status = 200
  await page.route('**/bi/overview**', route => route.fulfill(status === 200
    ? { json: { data: overview } }
    : { status, json: { error: { code: status === 403 ? 'auth.forbidden' : 'analytics.service_unavailable' } } }))
  await page.goto('/overview/analytics')
  const main = page.getByRole('main')
  await expect(main.locator('.dk-stat-card__value').first()).toHaveText('42')
  status = 503
  await main.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(main.getByText('Showing the last successful report')).toBeVisible()
  await expect(main.getByRole('table')).toBeVisible()
  status = 403
  await main.getByRole('button', { name: 'Retry', exact: true }).click()
  await expect(main.getByText('Analytics read permission required')).toBeVisible()
  await expect(main.getByRole('table')).toHaveCount(0)
  await expect(main.locator('.dk-stat-card')).toHaveCount(0)
  await expect(main.getByRole('button', { name: 'Maintenance' })).toHaveCount(0)
})

