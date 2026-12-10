import { describe, expect, it, vi } from 'vitest'
import { useBiPresentation } from '../app/composables/useBiPresentation.ts'
import type { Reports } from '../app/composables/useOverviewQueries.ts'

vi.mock('@dokidoki/platform-i18n', () => ({
  useConsoleI18n: () => ({
    t: (key: string, params?: { change?: string }) => params?.change ? key + ' ' + params.change : key,
    locale: { value: 'en' },
    formatNumber: (n: number | undefined) => n == null ? '—' : String(n),
  }),
}))

const asOf = '2026-09-30T00:00:00Z'
const row = (cohortDay: string, cohortSize: number, d1Retained: number, d7Retained: number, d30Retained: number, computedAt?: string) => ({
  cohortDay, cohortSize, d1Retained, d7Retained, d30Retained,
  d1Rate: cohortSize ? d1Retained / cohortSize : 0,
  d7Rate: cohortSize ? d7Retained / cohortSize : 0,
  d30Rate: cohortSize ? d30Retained / cohortSize : 0, computedAt,
})

function fromRows(cohorts: Reports['retention']['cohorts']) {
  const total = cohorts.reduce((sum, c) => sum + c.cohortSize, 0)
  const rate = (n: 1 | 7 | 30) => total ? cohorts.reduce((sum, c) => sum + c[`d${n}Retained`], 0) / total : 0
  return useBiPresentation().retention({
    range: { from: '2026-08-31', to: '2026-09-30', days: 31 },
    weightedAverage: { totalCohortSize: total, d1Rate: rate(1), d7Rate: rate(7), d30Rate: rate(30) },
    cohorts,
  })
}

describe('cohort observation windows', () => {
  it('weights only cohorts that reached each UTC horizon at the time of their own snapshot', () => {
    const view = fromRows([
      row('2026-08-31', 10, 8, 4, 2, asOf),
      row('2026-09-23', 30, 15, 9, 0, asOf),
      row('2026-09-29', 60, 30, 0, 0, asOf),
      row('2026-09-30', 100, 0, 0, 0, asOf),
      row('2026-09-02', 0, 0, 0, 0, asOf),
      row('2026-09-01', 50, 17, 0, 0),
    ])
    expect(view.metrics.map(m => m.value)).toEqual(['250', '53%', '32.5%', '20%'])
    expect(view.rows[2]!.cells.map(c => c.text)).toEqual(['60', '50%', '—', '—'])
    expect(view.rows[5]!.cells.map(c => c.text)).toEqual(['50', '—', '—', '—'])
  })

  it('distinguishes a measured zero from no eligible sample', () => {
    const view = fromRows([row('2026-09-29', 2, 0, 0, 0, asOf), row('2026-08-31', 0, 0, 0, 0, asOf)])
    expect(view.metrics.map(m => m.value)).toEqual(['2', '0%', '—', '—'])
  })
})


it('reports period-total and final-snapshot comparisons with their respective values', () => {
  const latest = { dayKey: '2026-09-30', dau: 12, mau: 40, stickiness: 0.3, newUsers: 2, activeCreators: 1 }
  const point = { current: 12, previous: 10, change: 2, changeRate: 0.2 }
  const metrics = useBiPresentation().overviewMetrics({
    latest, series: [{ ...latest, dayKey: '2026-09-29', newUsers: 19 }, latest], range: { from: '2026-09-01', to: '2026-09-30', days: 30 },
    totals: { newUsers: 21, contentCreated: 0, contentConsumed: 0, interactions: 0 },
    deltas: { dau: point, mau: point, newUsers: { current: 21, previous: 26, change: -5, changeRate: -0.1923 }, interactions: point },
  })
  expect(metrics[0]).toMatchObject({ value: '12', hint: 'overview.report.snapshotDelta +2' })
  expect(metrics[2]).toMatchObject({ value: '21', hint: 'overview.report.periodDelta -5' })
})
