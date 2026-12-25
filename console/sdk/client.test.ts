import { ApiError } from './http.ts'
import { HighSecCancelledError } from './errors.ts'
import { describe, expect, it, vi } from 'vitest'
import {
  clearApiDiagnostics,
  createDokiDokiClient,
  getApiDiagnostics,
  normalizeListEnvelope,
} from './index.ts'

describe('@dokidoki/api-sdk', () => {
  it('deduplicates concurrent identical GET requests via Singleflight', async () => {
    const mockFetch = vi.fn(async () => ({ data: [{ id: '1' }], meta: { page: { page: 1, pageSize: 20, total: 1, hasMore: false } } }))
    const client = createDokiDokiClient({ fetchImpl: mockFetch as any, getLocale: () => 'zh-Hans' })

    const [a, b] = await Promise.all([
      client.requestList('/api/v1/admin/users', { query: { page: 1, pageSize: 20 } }),
      client.requestList('/api/v1/admin/users', { query: { pageSize: 20, page: 1 } }),
    ])
    expect(mockFetch).toHaveBeenCalledTimes(1)
    expect(a.items).toHaveLength(1)
    expect(b.total).toBe(1)
  })

  it('normalizes both array and { items } list envelopes and handles legacy hasNext', () => {
    const a = normalizeListEnvelope<{ id: string }>({
      data: { items: [{ id: 'a1' }] },
      meta: { page: { page: 2, pageSize: 50, total: 120, hasMore: true } },
    })
    expect(a.items).toEqual([{ id: 'a1' }])
    expect(a.hasMore).toBe(true)

    const b = normalizeListEnvelope<{ id: string }>({
      data: [{ id: 'b1' }],
      meta: { page: { page: 1, pageSize: 20, total: 25, hasMore: false, hasNext: true } },
    })
    expect(b.items).toEqual([{ id: 'b1' }])
  })

  it('routes highSec requests through BFF proxy with elevation nonce and records error diagnostics', async () => {
    clearApiDiagnostics()
    const onHighSecRequired = vi.fn()
    const mockFetch = vi.fn(async (url: string, init: any) => {
      expect(url).toBe('/_console/high-sec/proxy/api/v1/admin/audit-logs')
      expect(init.headers['X-DokiDoki-Elevation-Nonce']).toBe('nonce-123')
      throw {
        status: 401,
        response: { status: 401, headers: new Headers() },
        data: { error: { code: 'auth.bearer_required', message: 'Bearer required', requestId: 'req-abc' } },
      }
    })
    const client = createDokiDokiClient({
      fetchImpl: mockFetch as any,
      getHighSecNonce: () => 'nonce-123',
      onHighSecRequired,
    })

    await expect(client.requestList('/api/v1/admin/audit-logs', { highSec: true })).rejects.toBeInstanceOf(ApiError)
    expect(onHighSecRequired).toHaveBeenCalledTimes(1)
    const diags = getApiDiagnostics()
    expect(diags[0]?.requestId).toBe('req-abc')
    expect(diags[0]?.code).toBe('auth.bearer_required')
  })

  it('invokes onAccountFrozen only for frozen/memorialized/banned/deactivating 403 codes', async () => {
    const onAccountFrozen = vi.fn()
    let nextCode = 'auth.account_memorialized'
    const mockFetch = vi.fn(async () => {
      throw {
        status: 403,
        response: { status: 403, headers: new Headers() },
        data: { error: { code: nextCode, message: 'Account frozen', requestId: 'req-frozen' } },
      }
    })
    const client = createDokiDokiClient({
      fetchImpl: mockFetch as any,
      onAccountFrozen,
    })

    await expect(client.requestData('/api/v1/me', { noDedup: true })).rejects.toBeInstanceOf(ApiError)
    expect(onAccountFrozen).toHaveBeenCalledTimes(1)
    expect(onAccountFrozen.mock.calls[0]?.[0]?.code).toBe('auth.account_memorialized')

    nextCode = 'auth.forbidden'
    await expect(client.requestData('/api/v1/me', { noDedup: true })).rejects.toBeInstanceOf(ApiError)
    expect(onAccountFrozen).toHaveBeenCalledTimes(1)
  })

  it('transparently elevates and replays a 401 High-Sec mutation once with the refreshed nonce', async () => {
    let currentNonce: string | null = 'expired-nonce'
    const calls: Array<{ url: string; nonce: string | undefined }> = []
    const mockFetch = vi.fn(async (url: string, init: any) => {
      calls.push({ url, nonce: init.headers['X-DokiDoki-Elevation-Nonce'] })
      if (calls.length === 1) {
        throw {
          status: 401,
          response: { status: 401, headers: new Headers() },
          data: { error: { code: 'auth.bearer_required', message: 'Expired', requestId: 'req-exp' } },
        }
      }
      return { data: { reachable: true, latencyMs: 3 } }
    })
    const elevateHighSec = vi.fn(async (ctx) => {
      expect(ctx.force).toBe(true)
      expect(ctx.failedNonce).toBe('expired-nonce')
      currentNonce = 'fresh-nonce'
      return true
    })

    const client = createDokiDokiClient({
      fetchImpl: mockFetch as any,
      getHighSecNonce: () => currentNonce,
      elevateHighSec,
    })

    const result = await client.requestData<{ reachable: boolean }>('/api/v1/admin/runtime-config/stores/probe', {
      method: 'POST',
      highSec: true,
      body: { driver: 'sqlite', path: '/data/audit.db' },
    })
    expect(result).toEqual({ reachable: true, latencyMs: 3 })
    expect(elevateHighSec).toHaveBeenCalledTimes(1)
    expect(calls).toEqual([
      { url: '/_console/high-sec/proxy/api/v1/admin/runtime-config/stores/probe', nonce: 'expired-nonce' },
      { url: '/_console/high-sec/proxy/api/v1/admin/runtime-config/stores/probe', nonce: 'fresh-nonce' },
    ])
  })

  it('throws HighSecCancelledError when operator cancels elevation and stops after 1 replay on persistent 401', async () => {
    const mockFetch = vi.fn(async () => {
      throw {
        status: 401,
        response: { status: 401, headers: new Headers() },
        data: { error: { code: 'auth.bearer_required', message: 'Still rejected', requestId: 'req-loop' } },
      }
    })

    // 1. Cancelled elevation -> throws HighSecCancelledError without replaying
    const cancelClient = createDokiDokiClient({
      fetchImpl: mockFetch as any,
      getHighSecNonce: () => 'old-nonce',
      elevateHighSec: async () => false,
    })
    await expect(
      cancelClient.requestData('/api/v1/admin/runtime-config/stores/audit_local', {
        method: 'PUT',
        highSec: true,
        body: {},
      }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)
    expect(mockFetch).toHaveBeenCalledTimes(1)

    // 2. Persistent 401 after successful elevation -> replays at most once (no infinite loop)
    mockFetch.mockClear()
    const elevateSpy = vi.fn(async () => true)
    const loopGuardClient = createDokiDokiClient({
      fetchImpl: mockFetch as any,
      getHighSecNonce: () => 'new-nonce',
      elevateHighSec: elevateSpy,
    })
    await expect(
      loopGuardClient.requestData('/api/v1/admin/runtime-config/stores/audit_local', {
        method: 'PUT',
        highSec: true,
        body: {},
      }),
    ).rejects.toBeInstanceOf(ApiError)
    expect(elevateSpy).toHaveBeenCalledTimes(1)
    expect(mockFetch).toHaveBeenCalledTimes(2)
  })
})
