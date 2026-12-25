import crypto from 'node:crypto'
import http from 'node:http'
import type { AddressInfo, Socket } from 'node:net'
import { createApp, createEvent, createRouter, toNodeListener } from 'h3'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import consoleHealthzHandler from '../routes/_console/healthz.get.ts'
import elevatePasskeyHandler from '../routes/_console/high-sec/elevate-passkey.post.ts'
import elevateHandler from '../routes/_console/high-sec/elevate.post.ts'
import lockHandler from '../routes/_console/high-sec/lock.post.ts'
import highSecProxyHandler from '../routes/_console/high-sec/proxy/[...path].ts'
import statusHandler from '../routes/_console/high-sec/status.get.ts'
import consoleReadyzHandler from '../routes/_console/readyz.get.ts'
import apiProxyHandler from '../routes/api/[...path].ts'
import robotsTxtHandler from '../routes/robots.txt.get.ts'
import {
  HIGHSEC_COOKIE_NAME,
  HighSecConfigError,
  assertSameOriginHighSec,
  buildBackendTargetUrl,
  deriveAesKey,
  proxyBackendStream,
  resetHighSecSecretStateForTest,
  resolveBackendRuntimeConfig,
  resolveHighSecSecret,
  sealHighSecCookie,
  unsealHighSecCookie,
} from '../utils/backend.ts'

interface RawHttpResult {
  status: number
  headers: http.IncomingHttpHeaders
  body: string
}

function sendRawHttpRequest(opts: {
  port: number
  method?: string
  path: string
  headers?: Record<string, string>
  body?: Buffer | string
  chunkedBuffers?: Array<Buffer | string>
}): Promise<RawHttpResult> {
  return new Promise((resolve, reject) => {
    const req = http.request(
      {
        host: '127.0.0.1',
        port: opts.port,
        method: opts.method ?? 'GET',
        path: opts.path,
        headers: opts.headers,
      },
      (res) => {
        const chunks: Buffer[] = []
        res.on('data', chunk => chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)))
        res.on('end', () => {
          resolve({
            status: res.statusCode ?? 0,
            headers: res.headers,
            body: Buffer.concat(chunks).toString('utf8'),
          })
        })
      },
    )
    req.on('error', reject)
    if (opts.chunkedBuffers) {
      req.flushHeaders()
      for (const c of opts.chunkedBuffers) {
        req.write(c)
      }
      req.end()
    } else {
      if (opts.body !== undefined) {
        req.write(opts.body)
      }
      req.end()
    }
  })
}

async function startConsoleBffTestServer() {
  const app = createApp()
  const router = createRouter()

  router.use('/api/**:path', apiProxyHandler)
  router.use('/_console/high-sec/proxy/**:path', highSecProxyHandler)
  router.post('/_console/high-sec/elevate', elevateHandler)
  router.post('/_console/high-sec/elevate-passkey', elevatePasskeyHandler)
  router.post('/_console/high-sec/lock', lockHandler)
  router.get('/_console/high-sec/status', statusHandler)
  router.get('/_console/healthz', consoleHealthzHandler)
  router.get('/_console/readyz', consoleReadyzHandler)
  router.get('/robots.txt', robotsTxtHandler)

  app.use(router)
  const server = http.createServer(toNodeListener(app))
  const sockets = new Set<Socket>()
  server.on('connection', (sock) => {
    sockets.add(sock)
    sock.on('close', () => sockets.delete(sock))
  })
  await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve))
  const port = (server.address() as AddressInfo).port

  return {
    port,
    close: async () => {
      for (const sock of sockets) sock.destroy()
      await new Promise<void>(resolve => server.close(() => resolve()))
    },
  }
}

function createMockEvent(init: {
  method?: string
  url?: string
  headers?: Record<string, string>
  remoteAddress?: string
}) {
  const rawHeaders: Record<string, string> = {}
  for (const [k, v] of Object.entries(init.headers ?? {})) {
    rawHeaders[k.toLowerCase()] = v
  }
  const req = Object.assign(
    new http.IncomingMessage({ remoteAddress: init.remoteAddress } as Socket),
    {
      method: init.method ?? 'GET',
      url: init.url ?? '/',
      headers: rawHeaders,
      socket: { remoteAddress: init.remoteAddress ?? '127.0.0.1' } as Socket,
    },
  )
  const res = new http.ServerResponse(req)
  return createEvent(req, res)
}

const originalEnv = { ...process.env }
let mockRuntimeConfig: Record<string, unknown> = {
  backendOrigin: 'https://127.0.0.1:30000',
  allowInsecureBackendTls: true,
  allowInsecureNonLoopbackTls: false,
  highSecSessionSecret: '',
  highSecTtlSeconds: 900,
}

beforeEach(() => {
  ;(globalThis as unknown as { useRuntimeConfig: () => Record<string, unknown> }).useRuntimeConfig = () =>
    mockRuntimeConfig
})

afterEach(() => {
  process.env = { ...originalEnv }
  mockRuntimeConfig = {
    backendOrigin: 'https://127.0.0.1:30000',
    allowInsecureBackendTls: true,
    allowInsecureNonLoopbackTls: false,
    highSecSessionSecret: '',
    highSecTtlSeconds: 900,
  }
  resetHighSecSecretStateForTest()
  vi.restoreAllMocks()
})

describe('Nitro BFF High-Sec secret safety & AES-256-GCM key caching', () => {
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

  it('refuses ephemeral secret when NODE_ENV=production unless DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC=1 or CLUSTER_MODE=single_node', async () => {
    delete process.env.DOKIDOKI_HIGHSEC_SECRET
    delete process.env.CLUSTER_MODE
    delete process.env.DOKIDOKI_REQUIRE_HIGHSEC_SECRET
    delete process.env.DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC
    process.env.NODE_ENV = 'production'

    expect(() => resolveHighSecSecret('')).toThrow(HighSecConfigError)
    expect(() => resolveHighSecSecret('')).toThrow(/DOKIDOKI_HIGHSEC_SECRET/)
    expect(() => unsealHighSecCookie('any-cookie', '')).toThrow(HighSecConfigError)

    // Route handler returns clean 500 JSON error when production secret is missing
    const bff = await startConsoleBffTestServer()
    try {
      const misconfigRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/high-sec/status',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      expect(misconfigRes.status).toBe(500)
      expect(JSON.parse(misconfigRes.body)).toMatchObject({
        error: { code: 'console.highsec_misconfigured' },
      })
    } finally {
      await bff.close()
    }

    resetHighSecSecretStateForTest()
    process.env.DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC = '1'
    expect(resolveHighSecSecret('').length).toBeGreaterThanOrEqual(32)

    resetHighSecSecretStateForTest()
    delete process.env.DOKIDOKI_ALLOW_EPHEMERAL_HIGHSEC
    process.env.CLUSTER_MODE = 'single_node'
    expect(resolveHighSecSecret('').length).toBeGreaterThanOrEqual(32)
  })

  it('generates a random per-process secret in dev/test mode and rejects hardcoded public strings', () => {
    delete process.env.DOKIDOKI_HIGHSEC_SECRET
    delete process.env.CLUSTER_MODE
    delete process.env.DOKIDOKI_REQUIRE_HIGHSEC_SECRET
    process.env.NODE_ENV = 'test'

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

describe('P0-1: Path-normalization traversal & token smuggling defense', () => {
  it('blocks ../../v1/me, %2e%2e, %2f, %5c, null bytes, and backslashes before smuggling High-Sec Bearer or escaping /api/', async () => {
    const upstreamHits: Array<{ url: string; auth: string | undefined }> = []
    const upstream = http.createServer((req, res) => {
      upstreamHits.push({ url: req.url || '', auth: req.headers.authorization })
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ data: { ok: true, path: req.url } }))
    })
    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port

    const secret = 'test-explicit-highsec-secret-32chars!'
    mockRuntimeConfig = {
      backendOrigin: `http://127.0.0.1:${upstreamPort}`,
      allowInsecureBackendTls: false,
      allowInsecureNonLoopbackTls: false,
      highSecSessionSecret: secret,
      highSecTtlSeconds: 900,
    }

    const sealed = sealHighSecCookie(
      {
        token: 'super-secret-elevated-bearer',
        nonce: 'nonce-abc',
        expiresAt: new Date(Date.now() + 600_000).toISOString(),
      },
      secret,
    )

    const bff = await startConsoleBffTestServer()
    try {
      const hsHeaders = {
        Host: `127.0.0.1:${bff.port}`,
        Origin: `http://127.0.0.1:${bff.port}`,
        Cookie: `${HIGHSEC_COOKIE_NAME}=${sealed}`,
        'X-DokiDoki-HighSec': '1',
        'X-DokiDoki-Elevation-Nonce': 'nonce-abc',
      }

      // Normalized dot-segment traversal out of /api/v1/admin/ -> 403 console.highsec_scope_denied
      const dotTraversalRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/high-sec/proxy/api/v1/admin/../../v1/me',
        headers: hsHeaders,
      })
      expect(dotTraversalRes.status).toBe(403)
      expect(JSON.parse(dotTraversalRes.body)).toMatchObject({
        error: { code: 'console.highsec_scope_denied' },
      })

      // Encoded traversal / backslash / null-byte payloads -> 400 proxy.invalid_path before URL construction
      const encodedOrBackslashPaths = [
        '/_console/high-sec/proxy/api/v1/admin/%2e%2e/%2e%2e/v1/me',
        '/_console/high-sec/proxy/api/v1/admin/%2E%2E/%2E%2E/v1/me',
        '/_console/high-sec/proxy/api/v1/admin/%252e%252e/v1/me',
        '/_console/high-sec/proxy/api/v1/admin/..%2f..%2fv1/me',
        '/_console/high-sec/proxy/api/v1/admin/..%5c..%5cv1/me',
        '/_console/high-sec/proxy/api/v1/admin\\..\\..\\v1\\me',
        '/_console/high-sec/proxy/api/v1/admin/users%00/../../v1/me',
      ]

      for (const badPath of encodedOrBackslashPaths) {
        const res = await sendRawHttpRequest({
          port: bff.port,
          path: badPath,
          headers: hsHeaders,
        })
        expect(res.status, `Expected ${badPath} to return 400`).toBe(400)
      }

      const apiEscapePaths = [
        '/api/v1/../../healthz',
        '/api/%2e%2e/internal',
        '/api/v1/..%2f..%2finternal',
        '/api/v1\\..\\..\\internal',
      ]

      for (const badApiPath of apiEscapePaths) {
        const res = await sendRawHttpRequest({
          port: bff.port,
          path: badApiPath,
          headers: { Host: `127.0.0.1:${bff.port}` },
        })
        expect([400, 403], `Expected ${badApiPath} to be rejected`).toContain(res.status)
      }

      // Zero traversal requests ever reached the Go backend!
      expect(upstreamHits).toHaveLength(0)

      // Direct unit checks on buildBackendTargetUrl
      expect(() =>
        buildBackendTargetUrl('/api/v1/admin/../../v1/me', `http://127.0.0.1:${upstreamPort}`, {
          allowedPathPrefix: '/api/v1/admin/',
        }),
      ).toThrow(/only \/api\/v1\/admin\/\*/)
      expect(() =>
        buildBackendTargetUrl('//evil.example.com/api/v1/admin/audit', `http://127.0.0.1:${upstreamPort}`, {
          allowedPathPrefix: '/api/v1/admin/',
        }),
      ).toThrow()
      expect(() =>
        buildBackendTargetUrl('/api/v1/admin/users\u0000', `http://127.0.0.1:${upstreamPort}`, {
          allowedPathPrefix: '/api/v1/admin/',
        }),
      ).toThrow()

      // Legitimate admin High-Sec request with URL-encoded query value (%2F) still succeeds!
      const validRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/high-sec/proxy/api/v1/admin/audit-logs?returnTo=%2Fdashboard',
        headers: hsHeaders,
      })
      expect(validRes.status).toBe(200)
      expect(upstreamHits).toHaveLength(1)
      expect(upstreamHits[0]?.url).toBe('/api/v1/admin/audit-logs?returnTo=%2Fdashboard')
      expect(upstreamHits[0]?.auth).toBe('Bearer super-secret-elevated-bearer')
    } finally {
      await bff.close()
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })
})

describe('P0-2: Zero-buffering streamed request bodies, 64 KiB JSON cap, and upstream non-JSON 502 guard', () => {
  it('streams multi-chunk request bodies directly to upstream before client calls req.end() and propagates client aborts', async () => {
    let resolveFirstUpstreamChunk!: (chunk: string) => void
    const firstUpstreamChunkPromise = new Promise<string>((resolve) => {
      resolveFirstUpstreamChunk = resolve
    })

    let resolveAbortedOnUpstream!: () => void
    const abortedOnUpstreamPromise = new Promise<void>((resolve) => {
      resolveAbortedOnUpstream = resolve
    })

    let resolveSecondReqFirstChunk!: () => void
    const secondReqFirstChunkPromise = new Promise<void>((resolve) => {
      resolveSecondReqFirstChunk = resolve
    })

    const receivedChunks: string[] = []
    const upstream = http.createServer((req, res) => {
      if (req.url?.startsWith('/api/v1/media/abort-upload')) {
        req.on('data', () => {
          resolveSecondReqFirstChunk()
        })
        req.on('close', () => {
          if (!req.complete) {
            resolveAbortedOnUpstream()
          }
        })
        return
      }

      req.on('data', (buf: Buffer) => {
        const text = buf.toString('utf8')
        receivedChunks.push(text)
        if (receivedChunks.length === 1) {
          resolveFirstUpstreamChunk(text)
        }
      })
      req.on('end', () => {
        res.writeHead(200, { 'content-type': 'application/json' })
        res.end(
          JSON.stringify({
            transferEncoding: req.headers['transfer-encoding'] ?? null,
            joined: receivedChunks.join(''),
          }),
        )
      })
    })
    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port
    mockRuntimeConfig.backendOrigin = `http://127.0.0.1:${upstreamPort}`

    const bff = await startConsoleBffTestServer()
    try {
      const responsePromise = new Promise<RawHttpResult>((resolve, reject) => {
        const clientReq = http.request(
          {
            host: '127.0.0.1',
            port: bff.port,
            method: 'POST',
            path: '/api/v1/media/upload-chunk',
            headers: {
              Host: `127.0.0.1:${bff.port}`,
              Origin: `http://127.0.0.1:${bff.port}`,
              'Content-Type': 'application/octet-stream',
            },
          },
          (res) => {
            const chunks: Buffer[] = []
            res.on('data', c => chunks.push(Buffer.isBuffer(c) ? c : Buffer.from(c)))
            res.on('end', () =>
              resolve({
                status: res.statusCode ?? 0,
                headers: res.headers,
                body: Buffer.concat(chunks).toString('utf8'),
              }),
            )
          },
        )
        clientReq.on('error', reject)
        clientReq.flushHeaders()
        clientReq.write('chunk-one|')

        // Wait until upstream ACTUALLY receives chunk-one before ever sending chunk-two!
        const timer = setTimeout(() => {
          clientReq.destroy(new Error('BFF buffered entire body instead of streaming chunks'))
        }, 1500)

        firstUpstreamChunkPromise
          .then((first) => {
            clearTimeout(timer)
            expect(first).toBe('chunk-one|')
            clientReq.write('chunk-two')
            clientReq.end()
          })
          .catch(reject)
      })

      const res = await responsePromise
      expect(res.status).toBe(200)
      const parsed = JSON.parse(res.body) as { joined: string; transferEncoding: string | null }
      expect(parsed.joined).toBe('chunk-one|chunk-two')
      expect(parsed.transferEncoding).toBe('chunked')

      // Verify mid-upload client abort destroys upstream request immediately
      const abortingClientReq = http.request({
        host: '127.0.0.1',
        port: bff.port,
        method: 'POST',
        path: '/api/v1/media/abort-upload',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          'Content-Type': 'application/octet-stream',
        },
      })
      abortingClientReq.on('error', () => {
        // expected ECONNRESET upon intentional abort
      })
      abortingClientReq.flushHeaders()
      abortingClientReq.write('partial-chunk-before-abort')
      await secondReqFirstChunkPromise
      abortingClientReq.destroy()
      await abortedOnUpstreamPromise
    } finally {
      await bff.close()
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })

  it('enforces 64 KiB body cap (413) for both Content-Length and chunked bodies and returns structured 502 on non-JSON upstream', async () => {
    let upstreamMode: 'html' | 'empty' | 'ok' = 'html'
    let upstreamHitCount = 0
    const upstream = http.createServer((_req, res) => {
      upstreamHitCount++
      if (upstreamMode === 'html') {
        res.writeHead(200, { 'content-type': 'text/html' })
        res.end('<html><body>Upstream Maintenance</body></html>')
        return
      }
      if (upstreamMode === 'empty') {
        res.writeHead(200, { 'content-type': 'application/json' })
        res.end('')
        return
      }
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ data: { bearerToken: 'elevated-jwt-token', ttlSeconds: 600 } }))
    })
    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port
    mockRuntimeConfig.backendOrigin = `http://127.0.0.1:${upstreamPort}`
    mockRuntimeConfig.highSecSessionSecret = 'test-explicit-highsec-secret-32chars!'

    const bff = await startConsoleBffTestServer()
    try {
      const baseHeaders = {
        Host: `127.0.0.1:${bff.port}`,
        Origin: `http://127.0.0.1:${bff.port}`,
        'Content-Type': 'application/json',
      }

      // 1a. Oversized > 64 KiB payload with Content-Length -> 413 without hitting upstream
      const oversized = JSON.stringify({ password: 'x'.repeat(70 * 1024) })
      const tooLargeElevate = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate',
        headers: baseHeaders,
        body: oversized,
      })
      expect(tooLargeElevate.status).toBe(413)
      expect(JSON.parse(tooLargeElevate.body)).toMatchObject({
        error: { code: 'request.payload_too_large' },
      })

      // 1b. Oversized > 64 KiB chunked payload WITHOUT Content-Length -> 413 without hitting upstream
      const tooLargeChunkedPasskey = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate-passkey',
        headers: baseHeaders,
        chunkedBuffers: ['{"pad":"', 'y'.repeat(40 * 1024), 'z'.repeat(30 * 1024), '"}'],
      })
      expect(tooLargeChunkedPasskey.status).toBe(413)
      expect(upstreamHitCount).toBe(0)

      // 2. HTML 200 upstream response -> clean 502 JSON instead of unhandled SyntaxError 500
      upstreamMode = 'html'
      const htmlRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate',
        headers: baseHeaders,
        body: JSON.stringify({ password: 'secret' }),
      })
      expect(htmlRes.status).toBe(502)
      expect(JSON.parse(htmlRes.body)).toMatchObject({
        error: { code: 'proxy.upstream_invalid_json' },
      })

      // 3. Empty 200 upstream response on elevate-passkey -> clean 502 JSON
      upstreamMode = 'empty'
      const emptyRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate-passkey',
        headers: baseHeaders,
        body: JSON.stringify({ challengeId: 'c1', credential: {} }),
      })
      expect(emptyRes.status).toBe(502)
      expect(JSON.parse(emptyRes.body)).toMatchObject({
        error: { code: 'proxy.upstream_invalid_json' },
      })

      // 4. Valid < 64 KiB JSON payload succeeds and seals cookie without exposing raw Bearer token
      upstreamMode = 'ok'
      const okRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate',
        headers: baseHeaders,
        body: JSON.stringify({ password: 'secret' }),
      })
      expect(okRes.status).toBe(200)
      expect(okRes.body).not.toContain('elevated-jwt-token')
      expect(JSON.parse(okRes.body)).toMatchObject({
        elevated: true,
        ttlSeconds: 600,
        nonce: expect.any(String),
      })
      expect(String(okRes.headers['set-cookie'] ?? '')).toContain(`${HIGHSEC_COOKIE_NAME}=`)
    } finally {
      await bff.close()
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })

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

      expect(firstChunkResult.statusCode).toBe(200)
      expect(firstChunkResult.headers['content-type']).toContain('text/event-stream')
      expect(firstChunkResult.headers['x-accel-buffering']).toBe('no')
      expect(firstChunkResult.headers['cache-control']).toContain('no-store')
      expect(firstChunkResult.chunk).toContain('"stage":"preflight"')

      firstChunkResult.destroyClient()
      await upstreamClosedPromise
      expect(upstreamClosed).toBe(true)
    } finally {
      await new Promise<void>(resolve => proxyServer.close(() => resolve()))
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })
})

describe('P0-3: Reverse-proxy X-Forwarded-* trust boundary & tightened CSRF', () => {
  it('honors X-Forwarded-Host behind trusted proxies, rejects spoofing from untrusted peers, and tightens mutating CSRF', () => {
    // 1. Trusted RFC1918 reverse proxy -> honors first hop of X-Forwarded-Host
    const trustedProxyOk = createMockEvent({
      method: 'POST',
      remoteAddress: '172.18.0.2',
      headers: {
        host: 'console-internal:3100',
        'x-forwarded-host': 'console.dokidoki.example, console-internal:3100',
        'x-forwarded-proto': 'https',
        origin: 'https://console.dokidoki.example',
      },
    })
    expect(assertSameOriginHighSec(trustedProxyOk)).toBeNull()

    // IPv4-mapped IPv6 RFC1918 peer (::ffff:10.0.1.8) is also recognized as trusted
    const ipv4MappedTrusted = createMockEvent({
      method: 'POST',
      remoteAddress: '::ffff:10.0.1.8',
      headers: {
        host: 'console-internal:3100',
        'x-forwarded-host': 'console.dokidoki.example:443',
        origin: 'https://console.dokidoki.example',
      },
    })
    expect(assertSameOriginHighSec(ipv4MappedTrusted)).toBeNull()

    // Trusted proxy with mismatched Origin -> rejected
    const trustedProxyBadOrigin = createMockEvent({
      method: 'POST',
      remoteAddress: '172.18.0.2',
      headers: {
        host: 'console-internal:3100',
        'x-forwarded-host': 'console.dokidoki.example',
        origin: 'https://evil.example',
      },
    })
    expect(assertSameOriginHighSec(trustedProxyBadOrigin)).toMatch(/Origin mismatch/)

    // 2. Untrusted public peer spoofing X-Forwarded-Host -> rejected!
    const untrustedSpoof = createMockEvent({
      method: 'POST',
      remoteAddress: '203.0.113.77',
      headers: {
        host: 'console.dokidoki.example',
        'x-forwarded-host': 'evil.example',
        origin: 'https://evil.example',
      },
    })
    expect(assertSameOriginHighSec(untrustedSpoof)).toMatch(/Origin mismatch/)

    // 3. Explicit DOKIDOKI_TRUSTED_PROXIES makes configured proxy trusted
    process.env.DOKIDOKI_TRUSTED_PROXIES = '203.0.113.10/32'
    const customTrusted = createMockEvent({
      method: 'POST',
      remoteAddress: '203.0.113.10',
      headers: {
        host: '127.0.0.1:3100',
        'x-forwarded-host': 'admin.custom.example',
        origin: 'https://admin.custom.example',
      },
    })
    expect(assertSameOriginHighSec(customTrusted)).toBeNull()
    delete process.env.DOKIDOKI_TRUSTED_PROXIES

    // 4. Mutating POST with sec-fetch-site: none and NO Origin -> rejected!
    const secFetchNonePost = createMockEvent({
      method: 'POST',
      remoteAddress: '127.0.0.1',
      headers: {
        host: '127.0.0.1:3100',
        'sec-fetch-site': 'none',
      },
    })
    expect(assertSameOriginHighSec(secFetchNonePost)).not.toBeNull()

    // Mutating POST with sec-fetch-site: none WITH matching Origin -> allowed!
    const secFetchNoneWithMatchingOrigin = createMockEvent({
      method: 'POST',
      remoteAddress: '127.0.0.1',
      headers: {
        host: '127.0.0.1:3100',
        'sec-fetch-site': 'none',
        origin: 'http://127.0.0.1:3100',
      },
    })
    expect(assertSameOriginHighSec(secFetchNoneWithMatchingOrigin)).toBeNull()

    // Mutating POST with neither Origin nor Sec-Fetch-Site -> rejected!
    const barePost = createMockEvent({
      method: 'POST',
      remoteAddress: '127.0.0.1',
      headers: {
        host: '127.0.0.1:3100',
      },
    })
    expect(assertSameOriginHighSec(barePost)).not.toBeNull()

    // Mutating POST with Sec-Fetch-Site: same-origin -> allowed!
    const sameOriginFetchSitePost = createMockEvent({
      method: 'POST',
      remoteAddress: '127.0.0.1',
      headers: {
        host: '127.0.0.1:3100',
        'sec-fetch-site': 'same-origin',
      },
    })
    expect(assertSameOriginHighSec(sameOriginFetchSitePost)).toBeNull()
  })

  it('forwards X-Forwarded-Proto/Host/For from trusted proxy, discards spoofed X-Forwarded-* from untrusted peers, and blocks CSRF on lock.post.ts', async () => {
    let lastUpstreamHeaders: http.IncomingHttpHeaders = {}
    const upstream = http.createServer((req, res) => {
      lastUpstreamHeaders = req.headers
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ data: { ok: true } }))
    })
    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port
    mockRuntimeConfig.backendOrigin = `http://127.0.0.1:${upstreamPort}`

    const bff = await startConsoleBffTestServer()
    try {
      // 1. Trusted proxy (127.0.0.1 by default): forwards X-Forwarded-Proto, X-Forwarded-Host, and appends X-Forwarded-For
      const trustedRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/api/v1/auth/session',
        headers: {
          Host: 'console-internal:3100',
          'X-Forwarded-For': '198.51.100.42',
          'X-Forwarded-Host': 'admin.dokidoki.example',
          'X-Forwarded-Proto': 'https',
        },
      })
      expect(trustedRes.status).toBe(200)
      expect(lastUpstreamHeaders['x-forwarded-for']).toBe('198.51.100.42, 127.0.0.1')
      expect(lastUpstreamHeaders['x-forwarded-host']).toBe('admin.dokidoki.example')
      expect(lastUpstreamHeaders['x-forwarded-proto']).toBe('https')

      // 2. Untrusted peer (set DOKIDOKI_TRUSTED_PROXIES=10.250.0.1/32 so 127.0.0.1 is treated as untrusted client!)
      process.env.DOKIDOKI_TRUSTED_PROXIES = '10.250.0.1/32'
      const untrustedRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/api/v1/auth/session',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          'X-Forwarded-For': '1.2.3.4',
          'X-Forwarded-Host': 'spoofed.evil.example',
          'X-Forwarded-Proto': 'https',
        },
      })
      expect(untrustedRes.status).toBe(200)
      expect(lastUpstreamHeaders['x-forwarded-for']).toBe('127.0.0.1')
      expect(lastUpstreamHeaders['x-forwarded-host']).toBe(`127.0.0.1:${bff.port}`)
      expect(lastUpstreamHeaders['x-forwarded-proto']).toBe('http')
      delete process.env.DOKIDOKI_TRUSTED_PROXIES

      // 3. lock.post.ts blocks cross-site POST (and Sec-Fetch-Site: none without Origin) without clearing cookie
      const csrfLock = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/lock',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: 'https://attacker.example',
          'Sec-Fetch-Site': 'cross-site',
        },
      })
      expect(csrfLock.status).toBe(403)
      expect(csrfLock.headers['set-cookie']).toBeUndefined()

      const noneLock = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/lock',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          'Sec-Fetch-Site': 'none',
        },
      })
      expect(noneLock.status).toBe(403)
      expect(noneLock.headers['set-cookie']).toBeUndefined()

      // Same-origin POST to lock.post.ts succeeds and clears cookie
      const validLock = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/lock',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          'Sec-Fetch-Site': 'same-origin',
        },
      })
      expect(validLock.status).toBe(200)
      expect(String(validLock.headers['set-cookie'] ?? '')).toContain(`${HIGHSEC_COOKIE_NAME}=`)
    } finally {
      await bff.close()
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })
})

describe('P0-4 & P1-5: Runtime DOKIDOKI_BACKEND_ORIGIN override, fast /_console/healthz, and /robots.txt', () => {
  it('dynamically honors runtime process.env.DOKIDOKI_BACKEND_ORIGIN & DOKIDOKI_BACKEND_INSECURE_TLS over baked build-time runtimeConfig', async () => {
    const liveUpstream = http.createServer((_req, res) => {
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ data: { source: 'runtime-env-override' } }))
    })
    await new Promise<void>(resolve => liveUpstream.listen(0, '127.0.0.1', resolve))
    const livePort = (liveUpstream.address() as AddressInfo).port

    // Simulate stale build-time baked runtimeConfig pointing to dead port 1
    mockRuntimeConfig.backendOrigin = 'https://127.0.0.1:1'
    mockRuntimeConfig.allowInsecureNonLoopbackTls = false
    process.env.DOKIDOKI_BACKEND_ORIGIN = `http://127.0.0.1:${livePort}`
    process.env.DOKIDOKI_BACKEND_INSECURE_TLS = '1'

    const resolvedCfg = resolveBackendRuntimeConfig()
    expect(resolvedCfg.backendOrigin).toBe(`http://127.0.0.1:${livePort}`)
    expect(resolvedCfg.allowInsecureNonLoopbackTls).toBe(true)

    const bff = await startConsoleBffTestServer()
    try {
      const res = await sendRawHttpRequest({
        port: bff.port,
        path: '/api/v1/auth/setup/status',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      expect(res.status).toBe(200)
      expect(JSON.parse(res.body)).toEqual({ data: { source: 'runtime-env-override' } })
    } finally {
      await bff.close()
      await new Promise<void>(resolve => liveUpstream.close(() => resolve()))
    }
  })

  it('responds immediately on /_console/healthz when upstream hangs, caps ?upstream=1 & /_console/readyz probe timeout, and serves /robots.txt', async () => {
    const sockets = new Set<Socket>()
    // Blackhole upstream server that accepts TCP connections and NEVER replies
    const hangingUpstream = http.createServer((_req, _res) => {
      // intentionally hang forever
    })
    hangingUpstream.on('connection', (sock) => {
      sockets.add(sock)
      sock.on('close', () => sockets.delete(sock))
    })
    await new Promise<void>(resolve => hangingUpstream.listen(0, '127.0.0.1', resolve))
    const hangingPort = (hangingUpstream.address() as AddressInfo).port
    mockRuntimeConfig.backendOrigin = `http://127.0.0.1:${hangingPort}`

    const bff = await startConsoleBffTestServer()
    try {
      // 1. Default liveness probe MUST respond immediately (< 300ms) even while upstream hangs
      const startLiveness = Date.now()
      const livenessRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/healthz',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      const livenessMs = Date.now() - startLiveness
      expect(livenessRes.status).toBe(200)
      expect(livenessMs).toBeLessThan(500)
      expect(JSON.parse(livenessRes.body)).toEqual({ status: 'ok' })

      // 2. Optional ?upstream=1 check MUST fail fast within ~2500ms (never hanging 30s)
      const startUpstreamProbe = Date.now()
      const upstreamProbeRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/healthz?upstream=1',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      const upstreamProbeMs = Date.now() - startUpstreamProbe
      expect(upstreamProbeMs).toBeLessThan(4000)
      expect(JSON.parse(upstreamProbeRes.body)).toMatchObject({
        status: 'degraded',
        backendReachable: false,
      })

      // 3. /_console/readyz returns 503 unavailable within ~2500ms when upstream hangs
      const startReadyz = Date.now()
      const readyzRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/readyz',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      expect(readyzRes.status).toBe(503)
      expect(Date.now() - startReadyz).toBeLessThan(4000)
      expect(JSON.parse(readyzRes.body)).toMatchObject({
        status: 'unavailable',
        backendReachable: false,
      })

      // 4. /robots.txt returns crawler Disallow: / with text/plain; charset=utf-8
      const robotsRes = await sendRawHttpRequest({
        port: bff.port,
        path: '/robots.txt',
        headers: { Host: `127.0.0.1:${bff.port}` },
      })
      expect(robotsRes.status).toBe(200)
      expect(robotsRes.headers['content-type']).toBe('text/plain; charset=utf-8')
      expect(robotsRes.body).toBe('User-agent: *\nDisallow: /\n')
    } finally {
      await bff.close()
      for (const sock of sockets) sock.destroy()
      await new Promise<void>(resolve => hangingUpstream.close(() => resolve()))
    }
  })
})

describe('High-Sec session fingerprint isolation and multi-tab nonce safety', () => {
  it('binds dk_console_hs to dokidoki_session fingerprint, revokes on account switch, and preserves sibling-tab cookies on stale nonce', async () => {
    let upstreamAuthSeen: string | undefined
    const upstream = http.createServer((req, res) => {
      if (req.url === '/api/v1/auth/elevate') {
        res.writeHead(201, { 'content-type': 'application/json' })
        res.end(JSON.stringify({ data: { bearerToken: 'admin-a-elevated-token', ttlSeconds: 900 } }))
        return
      }
      upstreamAuthSeen = req.headers.authorization
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ data: { reachable: true, latencyMs: 1 } }))
    })
    await new Promise<void>(resolve => upstream.listen(0, '127.0.0.1', resolve))
    const upstreamPort = (upstream.address() as AddressInfo).port
    mockRuntimeConfig = {
      backendOrigin: `http://127.0.0.1:${upstreamPort}`,
      allowInsecureBackendTls: false,
      allowInsecureNonLoopbackTls: false,
      highSecSessionSecret: 'test-explicit-highsec-secret-32chars!',
      highSecTtlSeconds: 900,
    }

    const bff = await startConsoleBffTestServer()
    try {
      // 1. Admin A elevates while holding dokidoki_session=sess-admin-A
      const elevateRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/elevate',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          'Content-Type': 'application/json',
          Cookie: 'dokidoki_session=sess-admin-A; dk_console_prefs=dark',
        },
        body: JSON.stringify({ password: 'secret' }),
      })
      expect(elevateRes.status).toBe(200)
      const { nonce } = JSON.parse(elevateRes.body) as { elevated: boolean; nonce: string }
      const rawSetCookie = Array.isArray(elevateRes.headers['set-cookie'])
        ? elevateRes.headers['set-cookie'][0]!
        : String(elevateRes.headers['set-cookie'] ?? '')
      const hsCookiePair = rawSetCookie.split(';')[0]!
      expect(hsCookiePair).toContain(`${HIGHSEC_COOKIE_NAME}=`)

      // 2. Same session with changed preference cookie still passes /status and /proxy
      const statusSameSession = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/high-sec/status',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Cookie: `dokidoki_session=sess-admin-A; dk_console_prefs=light; ${hsCookiePair}`,
        },
      })
      expect(statusSameSession.status).toBe(200)
      expect(JSON.parse(statusSameSession.body)).toMatchObject({ elevated: true, nonce })

      // 3. Stale sibling-tab nonce with valid session returns 401 WITHOUT clearing dk_console_hs cookie
      const staleNonceRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/proxy/api/v1/admin/runtime-config/stores/probe',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          Cookie: `dokidoki_session=sess-admin-A; ${hsCookiePair}`,
          'X-DokiDoki-HighSec': '1',
          'X-DokiDoki-Elevation-Nonce': 'stale-tab-nonce',
        },
      })
      expect(staleNonceRes.status).toBe(401)
      expect(staleNonceRes.headers['set-cookie']).toBeUndefined()

      // 4. Valid nonce immediately afterward still succeeds because stale sibling request did NOT destroy cookie
      const validProxyRes = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/proxy/api/v1/admin/runtime-config/stores/probe',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          Cookie: `dokidoki_session=sess-admin-A; ${hsCookiePair}`,
          'X-DokiDoki-HighSec': '1',
          'X-DokiDoki-Elevation-Nonce': nonce,
        },
      })
      expect(validProxyRes.status).toBe(200)
      expect(upstreamAuthSeen).toBe('Bearer admin-a-elevated-token')

      // 5. Switched account (dokidoki_session=sess-admin-B) MUST be rejected and clear dk_console_hs
      const statusSwitchedAccount = await sendRawHttpRequest({
        port: bff.port,
        path: '/_console/high-sec/status',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Cookie: `dokidoki_session=sess-admin-B; ${hsCookiePair}`,
        },
      })
      expect(statusSwitchedAccount.status).toBe(200)
      expect(JSON.parse(statusSwitchedAccount.body)).toEqual({ elevated: false })
      expect(String(statusSwitchedAccount.headers['set-cookie'] ?? '')).toContain('Max-Age=0')

      const proxySwitchedAccount = await sendRawHttpRequest({
        port: bff.port,
        method: 'POST',
        path: '/_console/high-sec/proxy/api/v1/admin/runtime-config/stores/probe',
        headers: {
          Host: `127.0.0.1:${bff.port}`,
          Origin: `http://127.0.0.1:${bff.port}`,
          Cookie: `dokidoki_session=sess-admin-B; ${hsCookiePair}`,
          'X-DokiDoki-HighSec': '1',
          'X-DokiDoki-Elevation-Nonce': nonce,
        },
      })
      expect(proxySwitchedAccount.status).toBe(401)
      expect(String(proxySwitchedAccount.headers['set-cookie'] ?? '')).toContain('Max-Age=0')
    } finally {
      await bff.close()
      await new Promise<void>(resolve => upstream.close(() => resolve()))
    }
  })
})
