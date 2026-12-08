import type { ProbeLiveness, ProbeReadiness } from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { useQuery } from '@tanstack/vue-query'
import type { Ref } from 'vue'

export interface BiOverviewPayload {
  dau?: number
  mau?: number
  newUsers?: number
  stickiness?: number
  dauMauRatio?: number
  range?: { from: string; to: string; days: number }
  deltas?: Record<string, { current: number; previous: number; change: number; changeRate: number }>
  series?: Array<Record<string, unknown>>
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

export function useBiOverviewQuery(from?: Ref<string>, to?: Ref<string>) {
  const client = useApiClient()
  return useQuery<BiOverviewPayload>({
    queryKey: ['overview', 'bi-overview', () => from?.value ?? '', () => to?.value ?? ''],
    queryFn: ({ signal }) =>
      client.requestData<BiOverviewPayload>('/api/v1/admin/bi/overview', {
        query: {
          from: from?.value || undefined,
          to: to?.value || undefined,
        },
        signal,
      }),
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
