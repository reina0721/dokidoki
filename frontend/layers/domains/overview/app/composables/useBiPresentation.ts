import { useConsoleI18n } from '@dokidoki/platform-i18n'
import type { Reports } from './useOverviewQueries.ts'

export interface Metric { label: string; value: string; icon: string; hint?: string }
export type Cell = { text: string; intensity?: number; note?: string }
export interface ReportView {
  metrics: Metric[]
  headers: string[]
  rows: { day: string; cells: Cell[] }[]
  trend?: { label: string; points: { day: string; value: number }[] }
  breakdowns?: { label: string; items: { label: string; value: number }[] }[]
  range?: { from: string; to: string }
  note?: string
}

const cell = (text: string): Cell => ({ text })
const horizons = [1, 7, 30] as const
type Horizon = (typeof horizons)[number]
type Cohort = Reports['retention']['cohorts'][number]

function observation(row: Cohort, horizon: Horizon) {
  const start = Date.parse(row.cohortDay + 'T00:00:00Z')
  const snapshot = Date.parse(row.computedAt ?? '')
  if (!Number.isFinite(start) || !Number.isFinite(snapshot)) return 'unknown'
  return snapshot >= start + horizon * 86_400_000 ? 'observed' : 'pending'
}

export function useBiPresentation() {
  const { t, locale, formatNumber: n } = useConsoleI18n()
  const label = (key: string) => t('overview.report.' + key)
  const pct = (v?: number) => v == null ? '—' : new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(v)

  const numberCell = (v: number) => cell(n(v))
  const metric = (key: string, value: string, icon: string, hint?: string): Metric => ({ label: label(key), value, icon, hint })
  const trend = <T extends { dayKey: string }>(key: string, rows: T[], y: (row: T) => number) =>
    ({ label: label(key), points: rows.map(row => ({ day: row.dayKey, value: y(row) })) })

  function overviewMetrics(data?: Reports['overview'] | null): Metric[] {
    const series = data?.series ?? []
    const snap = series.length ? data : undefined
    const diff = (key: 'dau' | 'mau' | 'newUsers') => {
      const d = snap?.deltas?.[key]
      return d ? t(key === 'newUsers' ? 'overview.report.periodDelta' : 'overview.report.snapshotDelta', { change: (d.change > 0 ? '+' : '') + n(d.change) }) : undefined
    }
    return [
      ['dau', n(snap?.latest?.dau), 'users', diff('dau')],
      ['mau', n(snap?.latest?.mau), 'activity', diff('mau')],
      ['newUsers', n(snap?.totals?.newUsers), 'user-check', diff('newUsers')],
      ['stickiness', pct(snap?.latest?.mau ? snap.latest.stickiness : undefined), 'trending-up', snap?.latest?.dayKey],
    ].map(([key, value, icon, hint]) => ({ label: t('overview.kpi.' + key), value: value!, icon: icon!, hint }))
  }

  function overview(data?: Reports['overview'] | null): ReportView {
    const series = data?.series ?? []
    const snap = series.length ? data : undefined
    const metrics = overviewMetrics(data)
    return {
      range: data?.range, metrics,
      trend: trend('dailyActive', series, s => s.dau),
      headers: [t('overview.kpi.dau'), t('overview.kpi.mau'), label('newToday'), label('creators'), t('overview.kpi.stickiness')],
      rows: series.map(s => ({ day: s.dayKey, cells: [s.dau, s.mau, s.newUsers, s.activeCreators].map(numberCell).concat(cell(pct(s.mau ? s.stickiness : undefined))) })),
      note: snap ? t('overview.report.asOf', { date: snap.latest.dayKey }) : undefined,
    }
  }

  function retention(data?: Reports['retention'] | null): ReportView {
    const rows = data?.cohorts ?? []
    const population = rows.reduce((sum, row) => sum + row.cohortSize, 0)
    return {
      range: data?.range,
      metrics: [metric('cohortSize', n(rows.length ? population : undefined), 'users'), ...horizons.map(d => {
        let eligible = 0
        let retained = 0
        for (const row of rows) {
          if (row.cohortSize <= 0 || observation(row, d) !== 'observed') continue
          eligible += row.cohortSize
          retained += row[`d${d}Retained`]
        }
        return {
          label: 'D' + d, value: pct(eligible ? retained / eligible : undefined), icon: 'activity',
          hint: rows.length ? t('overview.report.eligible', { count: n(eligible) }) : undefined,
        }
      })],
      headers: [label('cohortSize'), 'D1', 'D7', 'D30'],
      note: label('cohortNote'),
      rows: rows.map(s => ({
        day: s.cohortDay, cells: [numberCell(s.cohortSize), ...horizons.map(d => {
          const state = observation(s, d)
          if (state !== 'observed') return { text: '—', note: label(state === 'unknown' ? 'unknownObservation' : 'pending') }
          if (!s.cohortSize) return { text: '—' }
          const retained = s[`d${d}Retained`]
          const rate = retained / s.cohortSize
          return { text: pct(rate), intensity: rate, note: n(retained) + ' / ' + n(s.cohortSize) }
        })],
      })),
    }
  }

  function content(data?: Reports['content-flow'] | null): ReportView {
    const series = data?.series ?? []
    const s = series.length ? data?.totals : undefined
    return {
      range: data?.range,
      metrics: [metric('created', n(s?.createdTotal), 'film'), metric('consumed', n(s?.consumedTotal), 'eye'),
        metric('interactions', n(s?.interactions), 'activity'), metric('avgCreators', n(s?.avgDailyActiveCreators), 'users')],
      breakdowns: s ? [{ label: label('byGenre'), items: Object.entries(s.createdByGenre).map(([name, value]) => ({ label: name, value })).toSorted((a, b) => b.value - a.value) },
        { label: label('bySurface'), items: [{ label: label('views'), value: s.consumedViews }, { label: label('plays'), value: s.consumedPlays }, { label: label('reads'), value: s.consumedReads }] }] : [],
      headers: ['created', 'views', 'plays', 'reads', 'interactions', 'creators'].map(label),
      rows: series.map(v => ({ day: v.dayKey, cells: [v.createdTotal, v.consumedViews, v.consumedPlays, v.consumedReads, v.interactions, v.activeCreators].map(numberCell) })),
    }
  }

  function moderation(data?: Reports['moderation-sla'] | null): ReportView {
    const series = data?.series ?? []
    const s = series.length ? data?.summary : undefined
    return {
      range: data?.range,
      metrics: [metric('backlog', n(s?.latestBacklog), 'layers'), metric('resolved', n(s?.totalResolved), 'check-circle'),
        metric('resolutionSec', n(s?.totalResolved ? s.avgSlaSeconds : undefined), 'clock'), metric('breachRate', pct(s?.totalResolved ? s.breachRate : undefined), 'alert-triangle')],
      trend: trend('backlog', series, row => row.backlog),
      headers: ['backlog', 'resolved', 'resolutionSec', 'breached', 'breachRate'].map(label),
      rows: series.map(v => ({ day: v.dayKey, cells: [numberCell(v.backlog), numberCell(v.resolved), cell(n(v.resolved ? v.avgSlaSeconds : undefined)), numberCell(v.breachedSla), cell(pct(v.resolved ? v.breachRate : undefined))] })),
      note: data?.slaTargetSeconds == null ? undefined : t('overview.report.slaTarget', { seconds: n(data.slaTargetSeconds) }),
    }
  }

  function revenue(data?: Reports['revenue'] | null): ReportView {
    const series = data?.series ?? []
    const s = series.length ? data?.summary : undefined
    const velocity = (rate?: number, issued?: number) => issued ? n(rate) + '×' : '—'
    return {
      range: data?.range,
      metrics: [metric('gross', n(s?.grossCents), 'coins'), metric('issued', n(s?.coinIssued), 'coins'),
        metric('spent', n(s?.coinSpent), 'coins'), metric('net', n(s?.netCoinDelta), 'activity')],
      trend: trend('gross', series, row => row.grossCents),
      headers: ['gross', 'issued', 'spent', 'net', 'velocity'].map(label),
      rows: series.map(v => ({ day: v.dayKey, cells: [v.grossCents, v.coinIssued, v.coinSpent, v.netCoinDelta].map(numberCell).concat(cell(velocity(v.coinVelocity, v.coinIssued))) })),
      note: s ? t('overview.report.velocityNote', { rate: velocity(s.coinVelocity, s.coinIssued) }) : undefined,
    }
  }
  return { overviewMetrics, overview, retention, content, moderation, revenue }
}
