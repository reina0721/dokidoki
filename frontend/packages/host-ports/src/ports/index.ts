export type ClientPlatform = 'web' | 'desktop' | 'android'
export type TokenDeliveryMode = 'cookie' | 'bearer'

export interface BearerTokenSnapshot {
  readonly accessToken: string
  readonly refreshToken: string
  readonly expiresAt: string
  readonly refreshExpiresAt?: string
  readonly generation?: number
}

export interface AuthSessionPort {
  readonly platform: ClientPlatform
  readonly tokenDelivery: TokenDeliveryMode
  getPlatformHeader(): string | undefined
  readBearerSnapshot(): Promise<BearerTokenSnapshot | null>
  writeBearerSnapshot(snapshot: BearerTokenSnapshot | null): Promise<void>
  withExclusiveRefreshLock<T>(task: () => Promise<T>, options?: { timeoutMs?: number }): Promise<T>
}

export interface NavigationPort {
  openExternal(url: string): void
  shouldBypassViewTransition(): boolean
  markPopStateNavigation(windowMs?: number): void
  markNativeBackGestureHandled(windowMs?: number): void
  installHistoryPopObserver(): () => void
}

/**
 * Hard ceiling (64 KiB UTF-8 JSON) enforced by ResilientStoragePort to prevent
 * multi-gigabyte video File/Blob payloads from ever bloating IndexedDB or OPFS.
 */
export const MAX_RESILIENT_JSON_BYTES = 65_536

export class StoragePayloadTooLargeError extends Error {
  readonly key: string
  readonly byteLength: number
  readonly maxBytes: number

  constructor(key: string, byteLength: number, maxBytes = MAX_RESILIENT_JSON_BYTES) {
    super(
      `ResilientStoragePort key "${key}" payload (${byteLength} bytes) exceeds ${maxBytes}-byte JSON cap. Store lightweight metadata stubs instead of large binaries.`,
    )
    this.name = 'StoragePayloadTooLargeError'
    this.key = key
    this.byteLength = byteLength
    this.maxBytes = maxBytes
  }
}

export class StorageBinaryForbiddenError extends Error {
  readonly key: string

  constructor(key: string) {
    super(
      `ResilientStoragePort key "${key}" forbids raw Blob, File, ArrayBuffer, or TypedArray values. Keep File references in memory during SPA sessions and persist only < 4 KiB UploadResumeStub fingerprints.`,
    )
    this.name = 'StorageBinaryForbiddenError'
    this.key = key
  }
}

/**
 * Lightweight (< 4 KiB) upload resume stub stored across page reloads.
 * Used to verify the user re-selected the exact same original video file before
 * querying the TUS server HEAD offset for zero-copy resumption.
 */
export interface UploadResumeStub {
  readonly uploadId: string
  readonly uploadUrl: string
  readonly expiresAt: string
  readonly fileName: string
  readonly fileSize: number
  readonly lastModified: number
  readonly head64kSha256: string
  readonly tail64kSha256: string
  readonly lastKnownOffset: number
}

export interface ResilientStoragePort {
  readonly maxPayloadBytes: number
  getJSON<T>(key: string): Promise<T | null>
  setJSON(key: string, value: unknown): Promise<void>
  remove(key: string): Promise<void>
  publishChannel<T>(channel: string, payload: T): void
  subscribeChannel<T>(channel: string, listener: (payload: T) => void): () => void
}

export interface SafeAreaInsets {
  readonly top: number
  readonly right: number
  readonly bottom: number
  readonly left: number
}

export interface WindowChromeMetrics {
  readonly isFrameless: boolean
  readonly titleBarHeight: number
  readonly leadingControlsInset: number
  readonly trailingControlsInset: number
}

export interface ViewportPort {
  getSafeAreaInsets(): SafeAreaInsets
  getWindowChromeMetrics(): WindowChromeMetrics
  prefersNativeBackTransition(): boolean
}

export interface MediaSessionSnapshot {
  readonly title: string
  readonly artist?: string
  readonly album?: string
  readonly artworkUrl?: string
  readonly playbackState?: 'none' | 'paused' | 'playing'
}

export interface MediaBridgePort {
  updateMediaSession(snapshot: MediaSessionSnapshot | null): void
  disposeMediaElement(el: HTMLMediaElement | null | undefined): void
}

export interface SharePayload {
  readonly title: string
  readonly text?: string
  readonly url: string
}

export interface PushSharePort {
  canNativeShare(): boolean
  share(payload: SharePayload): Promise<'shared' | 'copied' | 'cancelled'>
  requestPushPermission(): Promise<'granted' | 'denied' | 'default' | 'unsupported'>
}

export interface FileHandlePort {
  readonly supportsPersistentFileHandle: boolean
}

export interface HostPorts {
  readonly auth: AuthSessionPort
  readonly navigation: NavigationPort
  readonly storage: ResilientStoragePort
  readonly viewport: ViewportPort
  readonly media: MediaBridgePort
  readonly pushShare: PushSharePort
  readonly fileHandle: FileHandlePort
}
