import assert from 'node:assert/strict'
import test from 'node:test'
import { getUsersPageBounds } from '../src/features/users/pagination.ts'

test('an unknown total only exposes forward navigation when the server confirms another page', () => {
  const bounds = (hasMore) => getUsersPageBounds(2, 20, { hasMore })
  assert.deepEqual(bounds(true), {
    pageCount: -1,
    hasNextPage: true,
    limited: false,
  })
  assert.equal(bounds(false).hasNextPage, false)
  assert.equal(getUsersPageBounds(1, 20).hasNextPage, false)
})

test('a known total enables the last page and keeps an empty result on page one', () => {
  assert.equal(
    getUsersPageBounds(1, 20, { total: 0, hasMore: false }).pageCount,
    1
  )
  assert.equal(
    getUsersPageBounds(1, 20, { total: 41, hasMore: true }).pageCount,
    3
  )
  assert.equal(
    getUsersPageBounds(3, 20, { total: 41, hasMore: false }).hasNextPage,
    false
  )
})

test('the final browsable page respects the backend 10,000-record window', () => {
  assert.deepEqual(
    getUsersPageBounds(333, 30, { total: 11000, hasMore: true }),
    {
      pageCount: 333,
      hasNextPage: false,
      limited: true,
    }
  )
  assert.deepEqual(getUsersPageBounds(100, 100, { hasMore: true }), {
    pageCount: -1,
    hasNextPage: false,
    limited: true,
  })
})
