import { describe, expect, it } from 'vitest'
import {
  MAX_RESILIENT_JSON_BYTES,
  StorageBinaryForbiddenError,
  StoragePayloadTooLargeError,
  createWebHostPorts,
  createWebNavigationPort,
  createWebStoragePort,
  type UploadResumeStub,
} from '../index.ts'

describe('host-ports web adapters', () => {
  it('enforces the 64 KiB JSON cap and physically blocks Blob/File/ArrayBuffer values', async () => {
    const storage = createWebStoragePort('dokidoki:test:')

    const validStub: UploadResumeStub = {
      uploadId: 'up_01',
      uploadUrl: 'https://example.invalid/tus/up_01',
      expiresAt: '2026-12-22T00:00:00Z',
      fileName: 'anime-ep01-4k.mp4',
      fileSize: 4_294_967_296,
      lastModified: 1796644800000,
      head64kSha256: 'a'.repeat(64),
      tail64kSha256: 'b'.repeat(64),
      lastKnownOffset: 1_048_576,
    }
    await storage.setJSON('upload:stub:01', validStub)
    expect(await storage.getJSON<UploadResumeStub>('upload:stub:01')).toEqual(validStub)

    // Oversized JSON (> 64 KiB) rejected
    await expect(
      storage.setJSON('draft:huge', { text: 'x'.repeat(MAX_RESILIENT_JSON_BYTES + 128) }),
    ).rejects.toBeInstanceOf(StoragePayloadTooLargeError)

    // Raw binary objects rejected even when tiny
    await expect(
      storage.setJSON('upload:raw-blob', { file: new Blob(['hello']) }),
    ).rejects.toBeInstanceOf(StorageBinaryForbiddenError)
    await expect(
      storage.setJSON('upload:raw-buffer', { bytes: new Uint8Array([1, 2, 3]) }),
    ).rejects.toBeInstanceOf(StorageBinaryForbiddenError)
  })

  it('tracks popstate & native back gesture bypass windows for ViewTransition safety', () => {
    const nav = createWebNavigationPort()
    expect(nav.shouldBypassViewTransition()).toBe(false)

    nav.markPopStateNavigation(500)
    expect(nav.shouldBypassViewTransition()).toBe(true)

    const cleanup = nav.installHistoryPopObserver()
    window.dispatchEvent(new PopStateEvent('popstate'))
    expect(nav.shouldBypassViewTransition()).toBe(true)
    cleanup()
  })

  it('provides web default cookie delivery and exclusive refresh lock serialization', async () => {
    const ports = createWebHostPorts({ tokenDelivery: 'cookie' })
    expect(ports.auth.platform).toBe('web')
    expect(ports.auth.tokenDelivery).toBe('cookie')
    expect(ports.auth.getPlatformHeader()).toBeUndefined()

    const order: string[] = []
    await Promise.all([
      ports.auth.withExclusiveRefreshLock(async () => {
        order.push('a-start')
        await new Promise(resolve => setTimeout(resolve, 25))
        order.push('a-end')
      }),
      ports.auth.withExclusiveRefreshLock(async () => {
        order.push('b-start')
        order.push('b-end')
      }),
    ])
    expect(order).toEqual(['a-start', 'a-end', 'b-start', 'b-end'])
  })
})
