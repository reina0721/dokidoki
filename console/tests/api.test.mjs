import assert from 'node:assert/strict'
import test from 'node:test'
import {
  ApiError,
  apiData,
  apiEnvelope,
  requestErrorMessage,
} from '../src/lib/api.ts'

test('a list request preserves the data envelope and its pagination', async (t) => {
  const result = {
    data: [{ uid: 42 }],
    meta: { page: { page: 1, hasMore: false, total: 1 } },
  }
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/api/v1/admin/users')
    assert.equal(options.credentials, 'same-origin')
    assert.equal(options.cache, 'no-store')
    assert.equal(options.headers.get('accept-language'), 'zh-Hans')
    return Response.json(result)
  })
  assert.deepEqual(await apiEnvelope('/api/v1/admin/users'), result)
  assert.deepEqual(await apiData('/api/v1/admin/users'), result.data)
})

test('permission errors preserve the server status, code and localized message', async (t) => {
  const error = { code: 'auth.forbidden', message: '无权访问' }
  t.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error }, { status: 403 })
  )
  await assert.rejects(apiEnvelope('/api/v1/admin/users'), (cause) => {
    assert.ok(cause instanceof ApiError)
    assert.equal(cause.status, 403)
    assert.equal(cause.code, error.code)
    assert.equal(requestErrorMessage(cause), error.message)
    return true
  })
})

test('a successful HTTP response containing a proxy HTML page is rejected', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => new Response('<html></html>'))
  await assert.rejects(apiData('/api/v1/admin/users'), ApiError)
})

test('an offline request reports a connection failure', async (t) => {
  const offline = new TypeError('Failed to fetch')
  t.mock.method(globalThis, 'fetch', async () => {
    throw offline
  })
  await assert.rejects(apiData('/api/v1/admin/users'), (cause) => {
    assert.equal(cause, offline)
    assert.match(requestErrorMessage(cause), /无法连接后端/)
    return true
  })
})
