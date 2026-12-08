/**
 * Day-1 framework-agnostic upload & realtime gateway contracts aligned with
 * backend library/mediaedge, integrations/videoupload (TUS 1.0.0), and domains/realtime/gateway.
 * Runtime engine lives in packages/media-realtime in future Phase 4 (web host).
 */

export interface UploadGrant {
  readonly assetKey?: string
  readonly assetId?: string
  readonly objectKey?: string
  readonly uploadUrl: string
  readonly method?: string
  readonly headers?: Readonly<Record<string, string>>
  readonly expiresAt: string
}

export interface UploadProgress {
  readonly loadedBytes: number
  readonly totalBytes: number
  readonly percent: number
}

export interface TusUploadSession {
  readonly uploadId: string
  readonly protocol: 'tus-1.0.0'
  readonly uploadUrl: string
  readonly expiresAt: string
}

export interface MultipartUploadHandle {
  readonly uploadId: string
  readonly abort: () => Promise<void>
}

export interface MediaUploadClient {
  uploadDirect(grant: UploadGrant, file: Blob, onProgress?: (p: UploadProgress) => void, signal?: AbortSignal): Promise<void>
  uploadTus?(session: TusUploadSession, file: Blob, onProgress?: (p: UploadProgress) => void, signal?: AbortSignal): Promise<void>
}

export interface RealtimeTicketResponse {
  readonly ticket: string
  readonly expiresAt: string
  readonly channels: readonly string[]
}

export interface RealtimeDownlinkFrame<TPayload = unknown> {
  readonly channel: string
  readonly event: string
  readonly payload: TPayload
  readonly timestamp: string
}

export type RealtimeUplinkFrame =
  | { readonly type: 'ping' }
  | { readonly type: 'subscribe'; readonly channel: string }
  | { readonly type: 'unsubscribe'; readonly channel: string }

export interface RealtimeReconnectSignal {
  readonly reason: 'server_draining' | 'connection_closed'
  readonly retryAfterMs: number
}

export interface RealtimeTransportClient {
  connect(channels: readonly string[]): Promise<void>
  subscribe(channel: string, listener: (frame: RealtimeDownlinkFrame) => void): () => void
  disconnect(): Promise<void>
}
