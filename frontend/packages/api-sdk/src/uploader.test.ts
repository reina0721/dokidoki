import { ApiError } from '@dokidoki/contracts'
import { describe, expect, it } from 'vitest'
import type { DokiDokiClient, RequestOptions } from './client.ts'
import {
  matchesAllowedMime,
  uploadMultipartFile,
  type MediaUploadPolicy,
  type MultipartUploadProgress,
} from './uploader.ts'

const SAMPLE_POLICY: MediaUploadPolicy = {
  tier: 'creator',
  defaultPartSizeBytes: 5,
  maxBatchSignParts: 2,
  streamIdleTimeoutSeconds: 45,
  purposes: {
    'video-stream': {
      purpose: 'video-stream',
      maxFileBytes: 20,
      allowedMimes: ['video/mp4', 'video/webm'],
      partSizeBytes: 5,
      dailyQuotaBytes: 1000,
    },
    'comment-image': {
      purpose: 'comment-image',
      maxFileBytes: 50,
      allowedMimes: ['image/*'],
      partSizeBytes: 10,
      dailyQuotaBytes: 500,
    },
  },
}

function createMockClient(
  handler: (path: string, method: string, body: unknown) => unknown | Promise<unknown>,
): DokiDokiClient {
  return {
    async request<T>(path: string, options: RequestOptions = {}) {
      const data = (await handler(path, options.method ?? 'GET', options.body)) as T
      return { data }
    },
    async requestData<T>(path: string, options: RequestOptions = {}) {
      return (await handler(path, options.method ?? 'GET', options.body)) as T
    },
    async requestList() {
      throw new Error('unexpected requestList')
    },
    async requestRaw() {
      throw new Error('unexpected requestRaw')
    },
    async downloadVerifiedStream() {
      throw new Error('unexpected downloadVerifiedStream')
    },
  }
}

describe('Quota-aware concurrent multipart uploader', () => {
  it('matches exact and wildcard MIME allowlists cleanly', () => {
    expect(matchesAllowedMime('image/webp; charset=binary', ['image/*'])).toBe(true)
    expect(matchesAllowedMime('video/mp4', ['image/*'])).toBe(false)
    expect(matchesAllowedMime('video/mp4', ['video/mp4'])).toBe(true)
  })

  it('rejects oversized files or invalid MIMEs before initializing multipart upload', async () => {
    let networkCalls = 0
    const client = createMockClient((path) => {
      networkCalls++
      if (path === '/api/v1/media/upload-policy') return SAMPLE_POLICY
      throw new Error(`unexpected API call: ${path}`)
    })

    const tooBig = new Blob([new Uint8Array(25)], { type: 'video/mp4' })
    await expect(
      uploadMultipartFile(client, { file: tooBig, purpose: 'video-stream' }),
    ).rejects.toMatchObject({ status: 413, code: 'media.file_too_large' })
    expect(networkCalls).toBe(1)

    const badMime = new Blob([new Uint8Array(10)], { type: 'application/pdf' })
    await expect(
      uploadMultipartFile(client, {
        file: badMime,
        purpose: 'video-stream',
        policy: SAMPLE_POLICY,
      }),
    ).rejects.toMatchObject({ status: 422, code: 'media.unsupported_mime' })
    expect(networkCalls).toBe(1)
  })

  it('signs parts in batches, retries transient 503s, and finalizes upload', async () => {
    const batchRequests: number[][] = []
    let completedBody: unknown = null

    const client = createMockClient((path, method, body) => {
      if (path === '/api/v1/media/upload-policy') return SAMPLE_POLICY
      if (path === '/api/v1/media/multipart-uploads' && method === 'POST') {
        return {
          uploadId: 'up-123',
          assetKey: 'videos/up-123.mp4',
          purpose: 'video-stream',
          partSizeBytes: 5,
          maxBatchSignParts: 2,
          expiresAt: '2026-12-14T23:59:59Z',
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-123/parts/batch' && method === 'POST') {
        const nums = (body as { partNumbers: number[] }).partNumbers
        batchRequests.push(nums)
        return {
          items: nums.map(n => ({
            partNumber: n,
            uploadUrl: `https://storage.local/part/${n}`,
            method: 'PUT',
            expiresAt: '2026-12-14T23:59:59Z',
          })),
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-123/complete' && method === 'POST') {
        completedBody = body
        return {
          uploadId: 'up-123',
          assetKey: 'videos/up-123.mp4',
          etag: '"final-etag"',
          sizeBytes: 17,
        }
      }
      throw new Error(`unexpected ${method} ${path}`)
    })

    let part2Attempts = 0
    const mockFetch: typeof fetch = async (input) => {
      const url = String(input)
      if (url.endsWith('/2') && part2Attempts === 0) {
        part2Attempts++
        return new Response('busy', { status: 503 })
      }
      const partNo = url.split('/').pop()
      return new Response('', {
        status: 200,
        headers: { ETag: `"etag-${partNo}"` },
      })
    }

    const progressEvents: MultipartUploadProgress[] = []
    const file = new Blob(['0123456789abcdef!'], { type: 'video/mp4' }) // 17 bytes -> 4 parts of 5,5,5,2
    const result = await uploadMultipartFile(client, {
      file,
      purpose: 'video-stream',
      concurrency: 3,
      retryBaseDelayMs: 1,
      partFetchImpl: mockFetch,
      onProgress: p => progressEvents.push(p),
    })

    expect(batchRequests).toEqual([[1, 2], [3, 4]])
    expect(part2Attempts).toBe(1)
    expect(result.etag).toBe('"final-etag"')
    expect(completedBody).toEqual({
      parts: [
        { partNumber: 1, etag: '"etag-1"' },
        { partNumber: 2, etag: '"etag-2"' },
        { partNumber: 3, etag: '"etag-3"' },
        { partNumber: 4, etag: '"etag-4"' },
      ],
    })
    expect(progressEvents.at(-1)).toMatchObject({
      uploadedBytes: 17,
      totalBytes: 17,
      completedParts: 4,
      totalParts: 4,
      percent: 100,
    })
  })

  it('aborts and sends DELETE cleanup when cancelled mid-upload', async () => {
    let deleteCalled = false
    const ac = new AbortController()

    const client = createMockClient((path, method) => {
      if (path === '/api/v1/media/multipart-uploads' && method === 'POST') {
        return {
          uploadId: 'up-abort',
          assetKey: 'img/up-abort.webp',
          purpose: 'comment-image',
          partSizeBytes: 5,
          maxBatchSignParts: 10,
          expiresAt: '2026-12-14T23:59:59Z',
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-abort/parts/batch') {
        return {
          items: [
            { partNumber: 1, uploadUrl: 'https://storage.local/part/1', method: 'PUT', expiresAt: '2026-12-14T23:59:59Z' },
            { partNumber: 2, uploadUrl: 'https://storage.local/part/2', method: 'PUT', expiresAt: '2026-12-14T23:59:59Z' },
          ],
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-abort' && method === 'DELETE') {
        deleteCalled = true
        return undefined
      }
      throw new ApiError({ status: 500, code: 'unexpected', message: `${method} ${path}` })
    })

    const mockFetch: typeof fetch = async () => {
      ac.abort(new DOMException('Cancelled by user', 'AbortError'))
      throw ac.signal.reason
    }

    const file = new Blob(['0123456789'], { type: 'image/webp' })
    await expect(
      uploadMultipartFile(client, {
        file,
        purpose: 'comment-image',
        policy: SAMPLE_POLICY,
        signal: ac.signal,
        partFetchImpl: mockFetch,
      }),
    ).rejects.toThrow()

    expect(deleteCalled).toBe(true)
  })

  it('seamlessly falls back to same-origin relayUrl on CORS TypeError or unexposed ETag header', async () => {
    const requestedUrls: string[] = []
    const client = createMockClient((path, method, body) => {
      if (path === '/api/v1/media/upload-policy') {
        return { ...SAMPLE_POLICY, uploadTransportMode: 'auto' as const }
      }
      if (path === '/api/v1/media/multipart-uploads' && method === 'POST') {
        return {
          uploadId: 'up-relay',
          assetKey: 'videos/up-relay.mp4',
          purpose: 'video-stream',
          partSizeBytes: 5,
          maxBatchSignParts: 5,
          expiresAt: '2026-12-14T23:59:59Z',
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-relay/parts/batch' && method === 'POST') {
        const nums = (body as { partNumbers: number[] }).partNumbers
        return {
          items: nums.map(n => ({
            partNumber: n,
            uploadUrl: `http://nat1.materiallib.com:9000/dokidoki/part/${n}`,
            relayUrl: `/api/v1/media/direct/relay-token-${n}`,
            transportMode: 'auto',
            method: 'PUT',
            expiresAt: '2026-12-14T23:59:59Z',
          })),
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-relay/complete' && method === 'POST') {
        return {
          uploadId: 'up-relay',
          assetKey: 'videos/up-relay.mp4',
          etag: '"relay-final"',
          sizeBytes: 12,
        }
      }
      throw new Error(`unexpected ${method} ${path}`)
    })

    const mockFetch: typeof fetch = async (input) => {
      const url = String(input)
      requestedUrls.push(url)
      if (url.startsWith('http://nat1.materiallib.com:9000/')) {
        if (url.endsWith('/1')) {
          // Simulate browser CORS / Mixed-Content network failure
          throw new TypeError('Failed to fetch')
        }
        // Simulate 200 OK where CORS omitted Access-Control-Expose-Headers: ETag
        return new Response('', { status: 200 })
      }
      const partNo = url.split('-').pop()
      return new Response(JSON.stringify({ data: { etag: `"relay-etag-${partNo}"` } }), {
        status: 200,
        headers: { 'Content-Type': 'application/json', ETag: `"relay-etag-${partNo}"` },
      })
    }

    const file = new Blob(['0123456789ab'], { type: 'video/mp4' }) // 12 bytes -> 3 parts
    const res = await uploadMultipartFile(client, {
      file,
      purpose: 'video-stream',
      concurrency: 1,
      partFetchImpl: mockFetch,
    })

    expect(res.etag).toBe('"relay-final"')
    // Part 1 failed direct -> switched sticky to relay; parts 2 and 3 went straight to relay!
    expect(requestedUrls).toEqual([
      'http://nat1.materiallib.com:9000/dokidoki/part/1',
      '/api/v1/media/direct/relay-token-1',
      '/api/v1/media/direct/relay-token-2',
      '/api/v1/media/direct/relay-token-3',
    ])
  })

  it('falls back to relayUrl when direct PUT succeeds without exposing ETag header over CORS', async () => {
    const requestedUrls: string[] = []
    const client = createMockClient((path, method, body) => {
      if (path === '/api/v1/media/upload-policy') return SAMPLE_POLICY
      if (path === '/api/v1/media/multipart-uploads' && method === 'POST') {
        return {
          uploadId: 'up-noetag',
          assetKey: 'img/up-noetag.webp',
          purpose: 'comment-image',
          partSizeBytes: 10,
          maxBatchSignParts: 5,
          expiresAt: '2026-12-14T23:59:59Z',
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-noetag/parts/batch' && method === 'POST') {
        const nums = (body as { partNumbers: number[] }).partNumbers
        return {
          items: nums.map(n => ({
            partNumber: n,
            uploadUrl: `https://rustfs.example.com/dokidoki/part/${n}`,
            relayUrl: `/api/v1/media/direct/noetag-relay-${n}`,
            method: 'PUT',
            expiresAt: '2026-12-14T23:59:59Z',
          })),
        }
      }
      if (path === '/api/v1/media/multipart-uploads/up-noetag/complete' && method === 'POST') {
        return {
          uploadId: 'up-noetag',
          assetKey: 'img/up-noetag.webp',
          etag: '"ok-etag"',
          sizeBytes: 6,
        }
      }
      throw new Error(`unexpected ${method} ${path}`)
    })

    const mockFetch: typeof fetch = async (input) => {
      const url = String(input)
      requestedUrls.push(url)
      if (url.startsWith('https://rustfs.example.com/')) {
        // 200 OK without ETag header exposed
        return new Response('', { status: 200 })
      }
      return new Response('', {
        status: 200,
        headers: { ETag: '"relay-recovered-etag"' },
      })
    }

    const res = await uploadMultipartFile(client, {
      file: new Blob(['abcdef'], { type: 'image/webp' }),
      purpose: 'comment-image',
      partFetchImpl: mockFetch,
    })

    expect(res.etag).toBe('"ok-etag"')
    expect(requestedUrls).toEqual([
      'https://rustfs.example.com/dokidoki/part/1',
      '/api/v1/media/direct/noetag-relay-1',
    ])
  })
})
