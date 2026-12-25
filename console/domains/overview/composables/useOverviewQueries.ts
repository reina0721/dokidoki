import type { ProbeLiveness, ProbeReadiness } from '~/sdk'
import { usePermission } from '~/platform/auth'
import { useApiClient, type ApiComponents } from '~/platform/data'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, type Ref } from 'vue'
import { readAccessDenied, validRange } from './biReportState.ts'
import { biRead } from '../access.ts'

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

export type SubsystemStatusSummary = Schema['SiteOperationsStatusSummary']

export function useSubsystemStatusQuery() {
  const client = useApiClient()
  return useQuery<SubsystemStatusSummary | null>({
    queryKey: ['overview', 'subsystem-status'],
    staleTime: 15_000,
    queryFn: ({ signal }) =>
      client
        .requestData<SubsystemStatusSummary>('/api/v1/status', { signal })
        .catch(() => null),
  })
}

export interface PendingInboxItem {
  id: string
  labelKey: string
  to: string
  icon: string
  count: number
  urgent: boolean
}

export function usePendingActionInboxQuery() {
  const client = useApiClient()
  const { can } = usePermission()

  return useQuery<PendingInboxItem[]>({
    queryKey: ['overview', 'pending-inbox'],
    staleTime: 20_000,
    queryFn: async ({ signal }) => {
      const specs: Array<{
        id: string
        labelKey: string
        to: string
        icon: string
        perm: { allOf?: string[]; anyOf?: string[] }
        fetchCount: () => Promise<number>
      }> = [
        {
          id: 'videos',
          labelKey: 'overview.inbox.pendingVideos',
          to: '/video/pending',
          icon: 'video',
          perm: { allOf: ['admin.videos.moderate'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/videos/pending', { query: { page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'moderation',
          labelKey: 'overview.inbox.openModerationCases',
          to: '/moderation/workbench',
          icon: 'shield-check',
          perm: { allOf: ['admin.moderation.cases.review'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/moderation/cases', { query: { status: 'open', page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'appeals',
          labelKey: 'overview.inbox.pendingAppeals',
          to: '/moderation/appeals-jury',
          icon: 'scale',
          perm: { allOf: ['admin.moderation.appeals.review'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/appeals', { query: { status: 'pending', page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'tickets',
          labelKey: 'overview.inbox.openTickets',
          to: '/site/operations?tab=tickets',
          icon: 'message-square',
          perm: { allOf: ['admin.support.manage'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/support-tickets', { query: { status: 'open', page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'campaigns',
          labelKey: 'overview.inbox.pendingCampaigns',
          to: '/commerce/promotions',
          icon: 'zap',
          perm: { allOf: ['admin.commerce.promotions.write'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/promotions/campaigns', { query: { status: 'pending_review', page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'copyright',
          labelKey: 'overview.inbox.pendingCopyright',
          to: '/moderation/copyright',
          icon: 'file-text',
          perm: { anyOf: ['admin.copyright.moderate', 'admin.videos.moderate'] },
          fetchCount: () =>
            client
              .requestList('/api/v1/admin/copyright/claims', { query: { status: 'pending', page: 1, pageSize: 1 }, signal })
              .then(r => r.total)
              .catch(() => 0),
        },
        {
          id: 'sreJobs',
          labelKey: 'overview.inbox.failedJobs',
          to: '/site/operations?tab=cli',
          icon: 'alert-triangle',
          perm: { allOf: ['admin.operations.manage'] },
          fetchCount: () =>
            client
              .requestData<Schema['SiteSystemJobsListData']>('/api/v1/admin/system/jobs', {
                query: { state: 'manual', page: 1, pageSize: 1 },
                signal,
              })
              .then(r =>
                (r.queues ?? []).reduce((acc, q) => acc + (q.failed ?? 0) + (q.manual ?? 0), 0),
              )
              .catch(() => 0),
        },
      ]

      const allowed = specs.filter(s => can(s.perm))
      const results = await Promise.all(
        allowed.map(async (spec) => {
          const count = await spec.fetchCount()
          return {
            id: spec.id,
            labelKey: spec.labelKey,
            to: spec.to,
            icon: spec.icon,
            count,
            urgent: count > 0,
          }
        }),
      )
      return results.toSorted((a, b) => b.count - a.count)
    },
  })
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
          query: { upstream: '1' },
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
