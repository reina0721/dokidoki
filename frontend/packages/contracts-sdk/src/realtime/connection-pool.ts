/**
 * Baseline single-window realtime connection pool for DokiDoki realtime-gateway.
 *
 * Works identically without SharedWorker across Android System WebView, iOS WKWebView,
 * Desktop WebView2/WKWebView, and standard desktop browsers:
 * - Enforces backend 16-channel per-connection hard cap (15 dynamic slots when authenticated
 *   because server auto-injects `user:<accountId>` into 1 slot; 16 dynamic slots when anonymous).
 * - Automatically fissions overflow channels into secondary shard connections with fresh
 *   single-use tickets (never triggering 422 gateway.too_many_channels) and GCs idle shards.
 * - Automatically unsubscribes high-throughput ambient `video:*` channels when the page stays
 *   hidden beyond `backgroundShedDelayMs` while preserving `user:<accountId>` S-tier notifications.
 * - Never reuses a consumed single-use ticket on reconnect or 1001 server_draining.
 */

export const MAX_CHANNELS_PER_CONNECTION = 16
export const AUTH_RESERVED_SLOTS = 1
export const MAX_DYNAMIC_AUTH_CHANNELS = MAX_CHANNELS_PER_CONNECTION - AUTH_RESERVED_SLOTS
export const MAX_DYNAMIC_ANON_CHANNELS = MAX_CHANNELS_PER_CONNECTION
export const DEFAULT_BACKGROUND_SHED_DELAY_MS = 5_000
export const DEFAULT_IDLE_SHARD_GC_MS = 30_000

export interface RealtimeTicketResponse {
  readonly ticket: string
  readonly expiresAt: string
  readonly channels: readonly string[]
}

export interface RealtimeFrame {
  readonly channel: string
  readonly event: string
  readonly payload: unknown
  readonly timestamp: number
}

export type RealtimeListener = (frame: RealtimeFrame) => void

export interface WebSocketLike {
  readonly readyState: number
  onopen: ((ev?: unknown) => void) | null
  onmessage: ((ev: { data: string }) => void) | null
  onclose: ((ev: { code?: number; reason?: string }) => void) | null
  onerror: ((ev?: unknown) => void) | null
  send(data: string): void
  close(code?: number, reason?: string): void
}

export interface RealtimePoolStats {
  readonly authenticated: boolean
  readonly shardCount: number
  readonly activeChannels: number
  readonly suspendedAmbientChannels: number
  readonly maxDynamicPerShard: number
}

export interface RealtimeConnectionPoolOptions {
  readonly wsBaseUrl: string
  readonly authenticated: boolean
  readonly issueTicket?: (channels: readonly string[]) => Promise<RealtimeTicketResponse>
  readonly createSocket?: (url: string) => WebSocketLike
  readonly backgroundShedDelayMs?: number
  readonly idleShardGcMs?: number
  readonly baseReconnectDelayMs?: number
  readonly maxReconnectDelayMs?: number
  readonly onStatsChange?: (stats: RealtimePoolStats) => void
}

interface ShardConnection {
  readonly id: number
  readonly isPrimary: boolean
  readonly channels: Set<string>
  socket: WebSocketLike | null
  state: 'idle' | 'connecting' | 'open' | 'reconnecting' | 'closed'
  attempt: number
  reconnectTimer: ReturnType<typeof setTimeout> | null
  idleGcTimer: ReturnType<typeof setTimeout> | null
}

const WS_OPEN = 1

function isAmbientVideoChannel(channel: string): boolean {
  return channel.startsWith('video:')
}

export class RealtimeConnectionPool {
  private readonly options: RealtimeConnectionPoolOptions
  private readonly listeners = new Map<string, Set<RealtimeListener>>()
  private readonly channelToShard = new Map<string, ShardConnection>()
  private readonly suspendedAmbient = new Set<string>()
  private readonly shards: ShardConnection[] = []
  private nextShardId = 1
  private pageHidden = false
  private shedTimer: ReturnType<typeof setTimeout> | null = null
  private disposed = false

  constructor(options: RealtimeConnectionPoolOptions) {
    this.options = options
  }

  get maxDynamicPerShard(): number {
    return this.options.authenticated ? MAX_DYNAMIC_AUTH_CHANNELS : MAX_DYNAMIC_ANON_CHANNELS
  }

  getStats(): RealtimePoolStats {
    const activeChannels = this.channelToShard.size + (this.options.authenticated && this.shards.length > 0 ? 1 : 0)
    return {
      authenticated: this.options.authenticated,
      shardCount: this.shards.filter(s => s.state !== 'closed').length,
      activeChannels,
      suspendedAmbientChannels: this.suspendedAmbient.size,
      maxDynamicPerShard: this.maxDynamicPerShard,
    }
  }

  private emitStats(): void {
    this.options.onStatsChange?.(this.getStats())
  }

  /**
   * Ensure the primary connection exists for authenticated `user:<accountId>` S-tier notifications.
   */
  connectPrimary(): void {
    if (this.disposed) return
    if (this.shards.some(s => s.isPrimary && s.state !== 'closed')) return
    const primary = this.createShard(true, [])
    void this.openShard(primary)
  }

  subscribe(channel: string, listener: RealtimeListener): () => void {
    if (this.disposed) return () => {}
    let set = this.listeners.get(channel)
    const isNewChannel = !set
    if (!set) {
      set = new Set()
      this.listeners.set(channel, set)
    }
    set.add(listener)

    if (isNewChannel) {
      if (this.pageHidden && isAmbientVideoChannel(channel)) {
        this.suspendedAmbient.add(channel)
        this.emitStats()
      } else {
        this.attachChannel(channel)
      }
    }

    return () => {
      const current = this.listeners.get(channel)
      if (!current) return
      current.delete(listener)
      if (current.size === 0) {
        this.listeners.delete(channel)
        this.suspendedAmbient.delete(channel)
        this.detachChannel(channel)
      }
    }
  }

  /**
   * Wire to document `visibilitychange`. When hidden past `backgroundShedDelayMs`,
   * automatically unsubscribes high-throughput `video:*` channels while preserving
   * `user:<accountId>` notifications, and re-subscribes immediately on return.
   */
  setPageHidden(hidden: boolean): void {
    if (this.disposed || this.pageHidden === hidden) return
    this.pageHidden = hidden

    if (this.shedTimer) {
      clearTimeout(this.shedTimer)
      this.shedTimer = null
    }

    if (hidden) {
      const delayMs = this.options.backgroundShedDelayMs ?? DEFAULT_BACKGROUND_SHED_DELAY_MS
      this.shedTimer = setTimeout(() => {
        this.shedTimer = null
        if (!this.pageHidden || this.disposed) return
        for (const channel of Array.from(this.channelToShard.keys())) {
          if (isAmbientVideoChannel(channel)) {
            this.suspendedAmbient.add(channel)
            this.detachChannel(channel)
          }
        }
        this.emitStats()
      }, delayMs)
      return
    }

    const toRestore = [...this.suspendedAmbient]
    this.suspendedAmbient.clear()
    for (const channel of toRestore) {
      if (this.listeners.has(channel)) {
        this.attachChannel(channel)
      }
    }
    this.emitStats()
  }

  dispose(): void {
    this.disposed = true
    if (this.shedTimer) {
      clearTimeout(this.shedTimer)
      this.shedTimer = null
    }
    for (const shard of this.shards) {
      this.closeShard(shard, 1000, 'client_dispose')
    }
    this.shards.length = 0
    this.channelToShard.clear()
    this.suspendedAmbient.clear()
    this.listeners.clear()
    this.emitStats()
  }

  private attachChannel(channel: string): void {
    // `user:*` channels are auto-injected by backend on authenticated ticket issuance.
    if (channel.startsWith('user:')) {
      this.connectPrimary()
      return
    }
    if (this.channelToShard.has(channel)) return

    const capacity = this.maxDynamicPerShard
    let target = this.shards.find(s => s.state !== 'closed' && s.channels.size < capacity)
    if (!target) {
      const isPrimary = this.shards.every(s => s.state === 'closed')
      target = this.createShard(isPrimary, [channel])
      this.channelToShard.set(channel, target)
      void this.openShard(target)
      this.emitStats()
      return
    }

    if (target.idleGcTimer) {
      clearTimeout(target.idleGcTimer)
      target.idleGcTimer = null
    }
    target.channels.add(channel)
    this.channelToShard.set(channel, target)
    if (target.state === 'open' && target.socket?.readyState === WS_OPEN) {
      target.socket.send(JSON.stringify({ type: 'subscribe', channel }))
    }
    this.emitStats()
  }

  private detachChannel(channel: string): void {
    const shard = this.channelToShard.get(channel)
    if (!shard) return
    this.channelToShard.delete(channel)
    shard.channels.delete(channel)

    if (shard.state === 'open' && shard.socket?.readyState === WS_OPEN) {
      shard.socket.send(JSON.stringify({ type: 'unsubscribe', channel }))
    }

    if (!shard.isPrimary && shard.channels.size === 0 && shard.state !== 'closed') {
      const gcDelay = this.options.idleShardGcMs ?? DEFAULT_IDLE_SHARD_GC_MS
      shard.idleGcTimer = setTimeout(() => {
        shard.idleGcTimer = null
        if (shard.channels.size === 0 && !shard.isPrimary) {
          this.closeShard(shard, 1000, 'idle_shard_gc')
          const idx = this.shards.indexOf(shard)
          if (idx >= 0) this.shards.splice(idx, 1)
          this.emitStats()
        }
      }, gcDelay)
    }
    this.emitStats()
  }

  private createShard(isPrimary: boolean, initialChannels: readonly string[]): ShardConnection {
    const shard: ShardConnection = {
      id: this.nextShardId++,
      isPrimary,
      channels: new Set(initialChannels),
      socket: null,
      state: 'idle',
      attempt: 0,
      reconnectTimer: null,
      idleGcTimer: null,
    }
    this.shards.push(shard)
    return shard
  }

  private isShardClosed(shard: ShardConnection): boolean {
    return shard.state === 'closed'
  }

  private async openShard(shard: ShardConnection): Promise<void> {
    if (this.disposed || this.isShardClosed(shard)) return
    shard.state = 'connecting'

    const channels = [...shard.channels]
    const url = new URL(this.options.wsBaseUrl, 'http://localhost')

    if (this.options.authenticated) {
      if (!this.options.issueTicket) {
        throw new Error('Authenticated RealtimeConnectionPool requires issueTicket callback.')
      }
      try {
        // Always obtain a brand-new single-use ticket before connecting or reconnecting.
        const issued = await this.options.issueTicket(channels)
        if (this.disposed || this.isShardClosed(shard)) return
        url.searchParams.set('ticket', issued.ticket)
      } catch {
        this.scheduleReconnect(shard)
        return
      }
    } else if (channels.length > 0) {
      url.searchParams.set('channels', channels.join(','))
    }

    const finalUrl = this.options.wsBaseUrl.startsWith('ws://') || this.options.wsBaseUrl.startsWith('wss://')
      ? url.toString()
      : `${url.pathname}${url.search}`

    const factory = this.options.createSocket ?? ((u: string) => new WebSocket(u) as unknown as WebSocketLike)
    const socket = factory(finalUrl)
    shard.socket = socket

    socket.onopen = () => {
      if (this.disposed || shard.state === 'closed') {
        socket.close(1000, 'stale_open')
        return
      }
      shard.state = 'open'
      shard.attempt = 0
      // Sync channels added while the ticket handshake was in flight.
      for (const ch of shard.channels) {
        socket.send(JSON.stringify({ type: 'subscribe', channel: ch }))
      }
      this.emitStats()
    }

    socket.onmessage = (event: { data: string }) => {
      let frame: RealtimeFrame
      try {
        frame = JSON.parse(event.data) as RealtimeFrame
      } catch {
        return
      }
      const subs = this.listeners.get(frame.channel)
      if (subs) {
        for (const fn of subs) fn(frame)
      }
      if (frame.channel.startsWith('user:')) {
        const wildcard = this.listeners.get('user:*')
        if (wildcard) {
          for (const fn of wildcard) fn(frame)
        }
      }
    }

    socket.onclose = (ev: { code?: number; reason?: string }) => {
      if (this.disposed || shard.state === 'closed') return
      shard.socket = null
      const drainingDelay = ev.code === 1001 || ev.reason === 'server_draining' ? 5_000 : undefined
      this.scheduleReconnect(shard, drainingDelay)
    }

    socket.onerror = () => {
      // onclose drives reconnection deterministically
    }
  }

  private scheduleReconnect(shard: ShardConnection, minDelayMs?: number): void {
    if (this.disposed || shard.state === 'closed') return
    if (shard.reconnectTimer) clearTimeout(shard.reconnectTimer)
    shard.state = 'reconnecting'
    const base = this.options.baseReconnectDelayMs ?? 1_000
    const max = this.options.maxReconnectDelayMs ?? 30_000
    const expCap = Math.min(max, base * 2 ** Math.min(shard.attempt, 6))
    const jitter = Math.floor(Math.random() * expCap)
    const waitMs = Math.max(minDelayMs ?? 0, jitter)
    shard.attempt += 1
    shard.reconnectTimer = setTimeout(() => {
      shard.reconnectTimer = null
      void this.openShard(shard)
    }, waitMs)
    this.emitStats()
  }

  private closeShard(shard: ShardConnection, code: number, reason: string): void {
    shard.state = 'closed'
    if (shard.reconnectTimer) {
      clearTimeout(shard.reconnectTimer)
      shard.reconnectTimer = null
    }
    if (shard.idleGcTimer) {
      clearTimeout(shard.idleGcTimer)
      shard.idleGcTimer = null
    }
    if (shard.socket) {
      try {
        shard.socket.close(code, reason)
      } catch {
        // Ignore already-closed sockets
      }
      shard.socket = null
    }
  }
}
