import type { ProbeLiveness, ProbeReadiness } from '@dokidoki/contracts'
import { usePermission } from '@dokidoki/platform-auth'
import { useApiClient, type ApiComponents } from '@dokidoki/platform-data'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, type Ref } from 'vue'
import { readAccessDenied, validRange } from './biReportState.ts'
import { biRead } from '../../access.ts'

type Schema = ApiComponents['schemas']
export interface Reports {
  overview: Schema['SiteAnalyticsOverviewPayload']
  retention: Schema['SiteAnalyticsRetentionPayload']
  'content-flow': Schema['SiteAnalyticsContentFlowPayload']
  'moderation-sla': Schema['SiteAnalyticsModerationSLAPayload']
  revenue: Schema['SiteAnalyticsRevenuePayload']
}
export type ReportKey = keyof Reports
export type BiOverviewPayload = Reports['overview']
export type EventItem = Schema['SiteAnalyticsIngestEventItem']
export type RollupResult = Schema['SiteAnalyticsTriggerRollupPayload']
export type IngestResult = Schema['SiteAnalyticsIngestEventsPayload']

export function useBiReport<K extends ReportKey>(key: K, from?: Ref<string>, to?: Ref<string>, active?: Ref<string>, maxDays?: Ref<number>) {
  const client = useApiClient()
  const { can } = usePermission()
  const cache = useQueryClient()
  return useQuery<Reports[K] | null>({
    queryKey: computed(() => ['overview', 'bi', key, from?.value ?? '', to?.value ?? '']),
    enabled: () => can(biRead) && (!active || active.value === key)
      && (!from || !to || validRange(from.value, to.value, maxDays?.value)),
    queryFn: async ({ signal, queryKey }) => {
      try {
        return await client.requestData<Reports[K]>('/api/v1/admin/bi/' + key, {
          query: { from: queryKey[3] || undefined, to: queryKey[4] || undefined }, signal,
        })
      } catch (error) {
        // The same read permission protects all five reports and the dashboard metrics.
        if (readAccessDenied(error)) cache.setQueriesData({ queryKey: ['overview', 'bi'] }, () => null)
        throw error
      }
    },
    retry: false,
  })
}

export function useBiOverviewQuery() {
  return useBiReport('overview')
}

export interface ProbeSnapshot {
  healthzOk: boolean
  healthzMs: number
  readyzOk: boolean
  readyzStatus: string
  readyzMs: number
  bffOk: boolean
  checkedAt: string
}

export function useServiceProbesQuery() {
  const client = useApiClient()
  return useQuery<ProbeSnapshot>({
    queryKey: ['overview', 'service-probes'],
    staleTime: 10_000,
    queryFn: async ({ signal }) => {
      const t0 = performance.now()
      const healthzPromise = client
        .requestRaw<ProbeLiveness>('/healthz', { signal, noDedup: true })
        .then(res => ({ ok: res?.status === 'ok', ms: Math.round(performance.now() - t0) }))
        .catch(() => ({ ok: false, ms: Math.round(performance.now() - t0) }))

      const t1 = performance.now()
      const readyzPromise = client
        .requestRaw<ProbeReadiness>('/readyz', { signal, noDedup: true })
        .then(res => ({
          ok: res?.status === 'ready',
          status: res?.status ?? 'unavailable',
          ms: Math.round(performance.now() - t1),
        }))
        .catch(() => ({ ok: false, status: 'unavailable', ms: Math.round(performance.now() - t1) }))

      const bffPromise = client
        .requestRaw<{ status?: string; backendReachable?: boolean }>('/_console/healthz', {
          signal,
          noDedup: true,
        })
        .then(res => Boolean(res?.status === 'ok' && res?.backendReachable))
        .catch(() => false)

      const [hz, rz, bffOk] = await Promise.all([healthzPromise, readyzPromise, bffPromise])
      return {
        healthzOk: hz.ok,
        healthzMs: hz.ms,
        readyzOk: rz.ok,
        readyzStatus: rz.status,
        readyzMs: rz.ms,
        bffOk,
        checkedAt: new Date().toISOString(),
      }
    },
  })
}
