import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AuthSessionPort, BearerTokenSnapshot } from '@dokidoki/host-ports'
import {
  MAX_DYNAMIC_AUTH_CHANNELS,
  RealtimeConnectionPool,
  createCommunityClient,
  createProgressiveRealtimeCoordinator,
  type WebSocketLike,
} from './index.ts'

class FakeSocket implements WebSocketLike {
  readyState = 0
  onopen: ((ev?: unknown) => void) | null = null
  onmessage: ((ev: { data: string }) => void) | null = null
  onclose: ((ev: { code?: number; reason?: string }) => void) | null = null
  onerror: ((ev?: unknown) => void) | null = null
  readonly sent: string[] = []
  closedWith: { code?: number; reason?: string } | null = null

  constructor(readonly url: string) {}

  open(): void {
    this.readyState = 1
    this.onopen?.()
  }

  send(data: string): void {
    this.sent.push(data)
  }

  close(code?: number, reason?: string): void {
    this.readyState = 3
    this.closedWith = { code, reason }
    this.onclose?.({ code, reason })
  }

  receive(frame: unknown): void {
    this.onmessage?.({ data: JSON.stringify(frame) })
  }
}

describe('contracts-sdk dual-mode refresh anti-replay protection', () => {
  it('never replays a consumed refreshToken when two concurrent tabs hit 401 simultaneously', async () => {
    // Shared backing token store simulating two browser/native contexts sharing one mutex
    let persisted: BearerTokenSnapshot | null = {
      accessToken: 'acc_v1',
      refreshToken: 'ref_v1',
      expiresAt: '2026-12-21T20:00:00Z',
      generation: 1,
    }
    let mutexQueue: Promise<unknown> = Promise.resolve()
    const makeContextAuthPort = (): AuthSessionPort => ({
      platform: 'android',
      tokenDelivery: 'bearer',
      getPlatformHeader: () => 'android',
      readBearerSnapshot: async () => persisted,
      writeBearerSnapshot: async next => {
        persisted = next
      },
      withExclusiveRefreshLock<T>(task: () => Promise<T>): Promise<T> {
        const next = mutexQueue.then(task, task)
        mutexQueue = next.then(() => undefined, () => undefined)
        return next
      },
    })

    const refreshCalls: string[] = []
    const fetchMock: typeof fetch = async (input, init) => {
      const url = String(input)
      if (url.endsWith('/api/v1/auth/refresh')) {
        const parsed = JSON.parse(String(init?.body)) as { refreshToken: string }
        refreshCalls.push(parsed.refreshToken)
        // Simulate server latency
        await new Promise(resolve => setTimeout(resolve, 20))
        if (parsed.refreshToken !== 'ref_v1') {
          return new Response(
            JSON.stringify({ error: { code: 'accounts.invalid_refresh_token', message: 'Replayed!' } }),
            { status: 401, headers: { 'content-type': 'application/json' } },
          )
        }
        return new Response(
          JSON.stringify({
            data: {
              accessToken: 'acc_v2',
              refreshToken: 'ref_v2',
              expiresAt: '2026-12-21T21:00:00Z',
            },
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        )
      }

      const authHeader = (init?.headers as Record<string, string>)?.Authorization
      if (authHeader === 'Bearer acc_v2') {
        return new Response(JSON.stringify({ data: { ok: true } }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        })
      }
      return new Response(
        JSON.stringify({ error: { code: 'auth.unauthenticated', message: 'Expired' } }),
        { status: 401, headers: { 'content-type': 'application/json' } },
      )
    }

    // Two completely separate client instances (e.g., Tab A & Tab B / Worker)
    const clientA = createCommunityClient({ authPort: makeContextAuthPort(), fetchImpl: fetchMock })
    const clientB = createCommunityClient({ authPort: makeContextAuthPort(), fetchImpl: fetchMock })

    const [resA, resB] = await Promise.all([
      clientA.requestData<{ ok: boolean }>('/api/v1/me/profile'),
      clientB.requestData<{ ok: boolean }>('/api/v1/me/settings'),
    ])

    expect(resA).toEqual({ ok: true })
    expect(resB).toEqual({ ok: true })
    // Critical anti-replay invariant: refresh endpoint called EXACTLY ONCE!
    expect(refreshCalls).toEqual(['ref_v1'])
    expect(persisted?.accessToken).toBe('acc_v2')
    expect(persisted?.refreshToken).toBe('ref_v2')
  })
})

describe('contracts-sdk SharedWorker-free 16-channel realtime pool', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('fissions shard #2 on channel #16, sheds video:* in background while keeping user:*, and uses fresh tickets on 1001 drain', async () => {
    vi.useFakeTimers()
    const sockets: FakeSocket[] = []
    let ticketSeq = 0
    const issuedTickets: string[] = []

    const pool = new RealtimeConnectionPool({
      wsBaseUrl: 'wss://api.example.test/api/v1/realtime/ws',
      authenticated: true,
      backgroundShedDelayMs: 5_000,
      idleShardGcMs: 30_000,
      baseReconnectDelayMs: 100,
      maxReconnectDelayMs: 100,
      issueTicket: async channels => {
        ticketSeq += 1
        const ticket = `rtk_fresh_${ticketSeq}`
        issuedTickets.push(ticket)
        return {
          ticket,
          expiresAt: '2026-12-21T20:00:30Z',
          channels: ['user:acc-1', ...channels],
        }
      },
      createSocket: url => {
        const sock = new FakeSocket(url)
        sockets.push(sock)
        return sock
      },
    })

    const receivedUserFrames: unknown[] = []
    pool.subscribe('user:acc-1', frame => receivedUserFrames.push(frame))
    await vi.advanceTimersByTimeAsync(10)
    expect(sockets).toHaveLength(1)
    sockets[0]!.open()

    // Subscribe 15 dynamic video:* channels -> fills Shard #1 (1 user + 15 dynamic = 16 total)
    const unsubs: (() => void)[] = []
    for (let i = 1; i <= MAX_DYNAMIC_AUTH_CHANNELS; i++) {
      unsubs.push(pool.subscribe(`video:${i}`, () => {}))
    }
    expect(sockets).toHaveLength(1)
    expect(pool.getStats().shardCount).toBe(1)

    // 16th dynamic channel MUST automatically fission Shard #2 with a new single-use ticket
    const unsub16 = pool.subscribe('video:16', () => {})
    await vi.advanceTimersByTimeAsync(10)
    expect(sockets).toHaveLength(2)
    expect(sockets[1]!.url).toContain('ticket=rtk_fresh_2')
    sockets[1]!.open()
    expect(pool.getStats().shardCount).toBe(2)

    // Unsubscribe 16th channel -> Shard #2 becomes idle and GCs after 30s
    unsub16()
    await vi.advanceTimersByTimeAsync(30_000)
    expect(sockets[1]!.closedWith?.reason).toBe('idle_shard_gc')
    expect(pool.getStats().shardCount).toBe(1)

    // Hide page > 5s -> sheds all video:* ambient channels while keeping user:* alive
    pool.setPageHidden(true)
    await vi.advanceTimersByTimeAsync(5_000)
    expect(pool.getStats().suspendedAmbientChannels).toBe(15)
    expect(sockets[0]!.sent.filter(s => s.includes('"unsubscribe"'))).toHaveLength(15)

    // Server user:* notification still delivered while hidden!
    sockets[0]!.receive({
      channel: 'user:acc-1',
      event: 'notification.new',
      payload: { unread: 1 },
      timestamp: 1796644800000,
    })
    expect(receivedUserFrames).toHaveLength(1)

    // Return to foreground -> restores video:* channels
    pool.setPageHidden(false)
    expect(pool.getStats().suspendedAmbientChannels).toBe(0)

    // Simulate 1001 server_draining -> MUST issue fresh ticket #3 (never reuse rtk_fresh_1)
    sockets[0]!.close(1001, 'server_draining')
    await vi.advanceTimersByTimeAsync(5_200)
    expect(sockets).toHaveLength(3)
    expect(sockets[2]!.url).toContain('ticket=rtk_fresh_3')
    expect(new Set(issuedTickets).size).toBe(3)

    for (const u of unsubs) u()
    pool.dispose()
  })

  it('runs directly in single-window mode when Web Locks / SharedWorker are absent (Android WebView baseline)', () => {
    const coord = createProgressiveRealtimeCoordinator({
      wsBaseUrl: 'wss://api.example.test/api/v1/realtime/ws',
      authenticated: false,
      enableMultiTab: false,
      createSocket: url => new FakeSocket(url),
    })
    expect(coord.mode).toBe('single-window-direct')
    coord.dispose()
  })
})
