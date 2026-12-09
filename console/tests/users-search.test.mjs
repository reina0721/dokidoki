import assert from 'node:assert/strict'
import test from 'node:test'
import { canReadUsers } from '../src/features/users/permissions.ts'
import { usersSearchSchema } from '../src/features/users/search.ts'

test('user directory accepts exact and global grants, without prefix expansion', () => {
  assert.equal(canReadUsers(['admin.users.read']), true)
  assert.equal(canReadUsers(['*']), true)
  assert.equal(canReadUsers(['admin.users.*']), false)
  assert.equal(canReadUsers(['admin.bi.read']), false)
  assert.equal(canReadUsers([]), false)
})

test('UID queries preserve the exact positive int64 identifier', () => {
  for (const uid of ['1', '9007199254740993', '9223372036854775807']) {
    assert.equal(usersSearchSchema.parse({ uid }).uid, uid)
  }
  assert.equal(usersSearchSchema.parse({ uid: 42 }).uid, '42')
})

test('UID queries reject malformed, out-of-range and rounded identifiers', () => {
  for (const uid of [
    '0',
    '-2',
    '1.2',
    '1e3',
    '001',
    '9223372036854775808',
    9007199254740992,
  ]) {
    assert.equal(
      usersSearchSchema.safeParse({ uid }).success,
      false,
      String(uid)
    )
  }
})

test('the first load and a complete server-side filter set are accepted', () => {
  assert.deepEqual(usersSearchSchema.parse({}), {})
  const filters = {
    page: 2,
    pageSize: 50,
    pendingOnly: true,
    sortBy: 'updatedAt',
    sortOrder: 'desc',
  }
  assert.deepEqual(usersSearchSchema.parse(filters), filters)
})

test('unsupported sort, filter and paging values are rejected', () => {
  for (const filters of [
    { page: 0 },
    { page: 1.5 },
    { page: 10001 },
    { pageSize: 0 },
    { pageSize: 101 },
    { sortBy: 'username' },
    { sortOrder: 'latest' },
    { pendingOnly: 'false' },
  ]) {
    assert.equal(
      usersSearchSchema.safeParse(filters).success,
      false,
      JSON.stringify(filters)
    )
  }
})
