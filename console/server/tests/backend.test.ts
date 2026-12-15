import crypto from 'node:crypto'
import http from 'node:http'
import type { AddressInfo } from 'node:net'
import { createEvent } from 'h3'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  deriveAesKey,
  proxyBackendStream,
  resetHighSecSecretStateForTest,
  resolveHighSecSecret,
  sealHighSecCookie,
  unsealHighSecCookie,
} from '../utils/backend.ts'

describe('Nitro BFF High-Sec secret safety & AES-256-GCM key caching', () => {
  const originalEnv = { ...process.env }

  afterEach(() => {
    process.env = { ...originalEnv }
    resetHighSecSecretStateForTest()
    vi.restoreAllMocks()
  })

  it('caches the derived scryptSync AES-256-GCM key across seal and unseal calls', () => {
    const scryptSpy = vi.spyOn(crypto, 'scryptSync')
    const secret = 'test-explicit-highsec-secret-32chars!'
    const expiresAt = new Date(Date.now() + 600_000).toISOString()

    const sealed1 = sealHighSecCookie({ token: 'tok-1', nonce: 'n-1', expiresAt }, secret)
    const sealed2 = sealHighSecCookie({ token: 'tok-2', nonce: 'n-2', expiresAt }, secret)
    const unsealed1 = unsealHighSecCookie(sealed1, secret)
    const unsealed2 = unsealHighSecCookie(sealed2, secret)

    expect(unsealed1?.token).toBe('tok-1')
    expect(unsealed2?.token).toBe('tok-2')
    expect(scryptSpy).toHaveBeenCalledTimes(1)
    expect(deriveAesKey(secret)).toBe(deriveAesKey(secret))
  })

  it('fails fast in stateless_ha cluster mode when DOKIDOKI_HIGHSEC_SECRET is unset', () => {
    delete process.env.DOKIDOKI_HIGHSEC_SECRET
    process.env.CLUSTER_MODE = 'stateless_ha'

    expect(() => resolveHighSecSecret('')).toThrow(/DOKIDOKI_HIGHSEC_SECRET/)
  })

  it('generates a random per-process secret in single-node mode and rejects hardcoded public strings', () => {
    delete process.env.DOKIDOKI_HIGHSEC_SECRET
    delete process.env.CLUSTER_MODE
    delete process.env.DOKIDOKI_REQUIRE_HIGHSEC_SECRET

    const firstBootSecret = resolveHighSecSecret('')
    expect(firstBootSecret.length).toBeGreaterThanOrEqual(32)
    expect(firstBootSecret).not.toContain('dev-only-console-high-sec-ephemeral-secret')
    expect(resolveHighSecSecret('')).toBe(firstBootSecret)

    const expiresAt = new Date(Date.now() + 600_000).toISOString()
    const forgedWithLegacyString = sealHighSecCookie(
      { token: 'forged', nonce: 'forged', expiresAt },
      'dev-only-console-high-sec-ephemeral-secret',
    )
    expect(unsealHighSecCookie(forgedWithLegacyString, '')).toBeNull()
  })
})

describe('Nitro BFF true SSE & download streaming proxy', () => {
  it('flushes SSE chunks immediately without waiting for upstream res.end() and destroys upstream on client close', async () => {
    let releaseUpstreamEnd: (() => void) | null = null
    let upstreamClosed = false
    const upstreamClosedPromise = new Promise<void>((resolve) => {
      releaseUpstreamEnd = resolve
    })

    const upstream = http.createServer((req, res) => {
      req.on('close', () => {
        if (!res.writableEnded) {
          upstreamClosed = true
          releaseUpstreamEnd?.()
        }
      })
      res.writeHead(200, {
        'content-type': 'text/event-stream; charset=utf-8',
        'cache-control': 'no-cache',
      })
      res.write('id: 1\nevent: phase\ndata: {"stage":"preflight"}\n\n')
    })

    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port

    const proxyServer = http.createServer((req, res) => {
      const event = createEvent(req, res)
      void proxyBackendStream(event, {
        targetPath: req.url || '/api/v1/admin/system-update/operations/op-1/events',
        backendOrigin: `http://127.0.0.1:${upstreamPort}`,
        forwardSetCookie: false,
      })
    })

    await new Promise<void>(resolve => proxyServer.listen(0, '127.0.0.1', resolve))
    const proxyPort = (proxyServer.address() as AddressInfo).port

    try {
      const firstChunkResult = await new Promise<{
        statusCode: number
        headers: http.IncomingHttpHeaders
        chunk: string
        destroyClient: () => void
      }>((resolve, reject) => {
        const clientReq = http.request(
          `http://127.0.0.1:${proxyPort}/api/v1/admin/system-update/operations/op-1/events`,
          {
            method: 'GET',
            headers: { Accept: 'text/event-stream' },
          },
          (clientRes) => {
            clientRes.once('data', (buf: Buffer) => {
              resolve({
                statusCode: clientRes.statusCode ?? 0,
                headers: clientRes.headers,
                chunk: buf.toString('utf8'),
                destroyClient: () => clientReq.destroy(),
              })
            })
          },
        )
        clientReq.on('error', (err) => {
          if ((err as NodeJS.ErrnoException).code !== 'ECONNRESET') {
            reject(err)
          }
        })
        clientReq.end()
      })

      // Chunk arrived BEFORE upstream ever called res.end()!
      expect(firstChunkResult.statusCode).toBe(200)
      expect(firstChunkResult.headers['content-type']).toContain('text/event-stream')
      expect(firstChunkResult.headers['x-accel-buffering']).toBe('no')
      expect(firstChunkResult.headers['cache-control']).toContain('no-store')
      expect(firstChunkResult.chunk).toContain('"stage":"preflight"')

      // Closing browser EventSource aborts upstream connection cleanly
      firstChunkResult.destroyClient()
      await upstreamClosedPromise
      expect(upstreamClosed).toBe(true)
    } finally {
      await new Promise<void>(resolve => proxyServer.close(() => resolve()))
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })
})
