import type { components } from '@/lib/contract.gen'

const maxOffsetWindow = 10_000

export function getUsersPageBounds(
  page: number,
  pageSize: number,
  meta?: components['schemas']['PageMeta']
) {
  const lastBrowsablePage = Math.floor(maxOffsetWindow / pageSize)
  const total = meta?.total
  const pageCount =
    total === undefined
      ? -1
      : Math.min(lastBrowsablePage, Math.max(1, Math.ceil(total / pageSize)))
  const withinTotal = pageCount === -1 || page < pageCount
  return {
    pageCount,
    hasNextPage:
      page < lastBrowsablePage &&
      withinTotal &&
      (meta?.hasMore ?? (total !== undefined && page < pageCount)),
    limited:
      (total !== undefined && total > lastBrowsablePage * pageSize) ||
      (page >= lastBrowsablePage && meta?.hasMore === true),
  }
}
