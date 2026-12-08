import type { NormalizedPage } from '@dokidoki/contracts'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import type { ComputedRef, MaybeRefOrGetter } from 'vue'
import { toValue } from 'vue'
import { useApiClient } from './useApiClient.ts'

export function usePagedQuery<T>(options: {
  queryKey: ComputedRef<readonly unknown[]> | (() => readonly unknown[])
  path: MaybeRefOrGetter<string>
  query?: MaybeRefOrGetter<Record<string, unknown>>
  highSec?: MaybeRefOrGetter<boolean>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  const client = useApiClient()

  return useQuery<NormalizedPage<T>>({
    queryKey: options.queryKey,
    enabled: () => (options.enabled === undefined ? true : Boolean(toValue(options.enabled))),
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      client.requestList<T>(toValue(options.path), {
        query: toValue(options.query),
        highSec: toValue(options.highSec),
        signal,
      }),
  })
}
