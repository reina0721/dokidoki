import { ApiError } from '@dokidoki/contracts'
import type { DokiDokiClient } from './client.ts'

export type MediaUserTier = 'member' | 'creator' | 'vip' | 'admin'
export type MediaUploadTransportMode = 'auto' | 'proxy' | 'direct'

export interface MediaPurposeQuota {
  readonly purpose: string
  readonly maxFileBytes: number
  readonly allowedMimes: readonly string[]
  readonly partSizeBytes: number
  readonly dailyQuotaBytes: number
}

export interface MediaUploadPolicy {
  readonly tier: MediaUserTier
  readonly defaultPartSizeBytes: number
  readonly maxBatchSignParts: number
  readonly streamIdleTimeoutSeconds: number
  readonly uploadTransportMode?: MediaUploadTransportMode
  readonly purposes: Readonly<Record<string, MediaPurposeQuota>>
}

export interface MediaInitMultipartSession {
  readonly uploadId: string
  readonly assetKey: string
  readonly purpose: string
  readonly partSizeBytes: number
  readonly maxBatchSignParts: number
  readonly expiresAt: string
}

export interface MediaPartUploadGrant {
  readonly partNumber: number
  readonly uploadUrl: string
  readonly relayUrl?: string
  readonly transportMode?: MediaUploadTransportMode
  readonly method: string
  readonly headers?: Readonly<Record<string, string>>
  readonly expiresAt: string
}

export interface MediaCompletedPart {
  readonly partNumber: number
  readonly etag: string
}

export interface MediaCompleteMultipartResult {
  readonly uploadId: string
  readonly assetKey: string
  readonly etag: string
  readonly sizeBytes: number
}

export interface MultipartUploadProgress {
  readonly uploadId: string
  readonly assetKey: string
  readonly uploadedBytes: number
  readonly totalBytes: number
  readonly completedParts: number
  readonly totalParts: number
  readonly percent: number
}

export interface MultipartUploadOptions {
  readonly file: Blob
  readonly purpose: string
  readonly contentType?: string
  readonly policy?: MediaUploadPolicy
  readonly concurrency?: number
  readonly maxPartRetries?: number
  readonly retryBaseDelayMs?: number
  readonly signal?: AbortSignal
  readonly onProgress?: (progress: MultipartUploadProgress) => void
  readonly partFetchImpl?: typeof fetch
}

function normalizeMime(raw: string | undefined): string {
  if (!raw) return ''
  const base = raw.split(';', 1)[0]
  return (base ?? '').trim().toLowerCase()
}

export function matchesAllowedMime(contentType: string, allowedMimes: readonly string[]): boolean {
  if (!allowedMimes || allowedMimes.length === 0) return true
  const mime = normalizeMime(contentType)
  if (!mime) return false
  for (const rawRule of allowedMimes) {
    const rule = normalizeMime(rawRule)
    if (!rule) continue
    if (rule === '*/*' || rule === '*' || rule === mime) return true
    if (rule.endsWith('/*')) {
      const prefix = rule.slice(0, -1)
      if (mime.startsWith(prefix)) return true
    }
  }
  return false
}

export async function fetchUploadPolicy(
  client: DokiDokiClient,
  options: { signal?: AbortSignal; force?: boolean } = {},
): Promise<MediaUploadPolicy> {
  return client.requestData<MediaUploadPolicy>('/api/v1/media/upload-policy', {
    signal: options.signal,
    noDedup: options.force,
  })
}

export function validateFileAgainstUploadPolicy(
  file: Blob,
  purpose: string,
  policy: MediaUploadPolicy,
  explicitContentType?: string,
): MediaPurposeQuota | undefined {
  if (file.size <= 0) {
    throw new ApiError({
      status: 422,
      code: 'media.empty_file',
      message: 'Cannot upload an empty file.',
    })
  }
  const quota = policy.purposes?.[purpose]
  if (!quota) return undefined

  if (quota.maxFileBytes > 0 && file.size > quota.maxFileBytes) {
    throw new ApiError({
      status: 413,
      code: 'media.file_too_large',
      message: `File size (${file.size} bytes) exceeds tier "${policy.tier}" limit (${quota.maxFileBytes} bytes) for "${purpose}".`,
    })
  }

  const mime = normalizeMime(explicitContentType || file.type || 'application/octet-stream')
  if (quota.allowedMimes.length > 0 && !matchesAllowedMime(mime, quota.allowedMimes)) {
    throw new ApiError({
      status: 422,
      code: 'media.unsupported_mime',
      message: `MIME type "${mime}" is not permitted for "${purpose}".`,
    })
  }

  return quota
}

function throwIfAborted(signal?: AbortSignal): void {
  if (signal?.aborted) {
    throw signal.reason ?? new DOMException('Upload aborted', 'AbortError')
  }
}

function sleepAbortable(ms: number, signal?: AbortSignal): Promise<void> {
  if (ms <= 0) {
    throwIfAborted(signal)
    return Promise.resolve()
  }
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason ?? new DOMException('Upload aborted', 'AbortError'))
      return
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      clearTimeout(timer)
      reject(signal?.reason ?? new DOMException('Upload aborted', 'AbortError'))
    }
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}

function isRetryablePartStatus(status: number): boolean {
  return status === 408 || status === 429 || status >= 500
}

export async function uploadMultipartFile(
  client: DokiDokiClient,
  options: MultipartUploadOptions,
): Promise<MediaCompleteMultipartResult> {
  const { file, purpose, signal, onProgress } = options
  throwIfAborted(signal)

  const contentType = normalizeMime(options.contentType || file.type) || 'application/octet-stream'
  const policy = options.policy ?? (await fetchUploadPolicy(client, { signal }))
  validateFileAgainstUploadPolicy(file, purpose, policy, contentType)

  const concurrency = Math.max(1, Math.min(16, Math.trunc(options.concurrency ?? 4)))
  const maxPartRetries = Math.max(0, Math.min(8, Math.trunc(options.maxPartRetries ?? 3)))
  const retryBaseDelayMs = Math.max(0, Math.trunc(options.retryBaseDelayMs ?? 250))
  const partFetch = options.partFetchImpl ?? globalThis.fetch

  const session = await client.requestData<MediaInitMultipartSession>(
    '/api/v1/media/multipart-uploads',
    {
      method: 'POST',
      signal,
      body: {
        purpose,
        contentType,
        fileSizeBytes: file.size,
      },
    },
  )

  const encodedUploadId = encodeURIComponent(session.uploadId)
  const partSize = Math.max(1, session.partSizeBytes || policy.defaultPartSizeBytes || 8 * 1024 * 1024)
  const totalParts = Math.max(1, Math.ceil(file.size / partSize))
  const batchSignLimit = Math.max(1, Math.min(500, session.maxBatchSignParts || policy.maxBatchSignParts || 50))

  let completedFlag = false
  try {
    // Sign part grants in batches instead of 1 RTT per chunk.
    const grantsByPart = new Map<number, MediaPartUploadGrant>()
    for (let start = 1; start <= totalParts; start += batchSignLimit) {
      throwIfAborted(signal)
      const end = Math.min(totalParts, start + batchSignLimit - 1)
      const partNumbers: number[] = []
      for (let p = start; p <= end; p++) {
        partNumbers.push(p)
      }
      const batch = await client.requestData<{ items: MediaPartUploadGrant[] }>(
        `/api/v1/media/multipart-uploads/${encodedUploadId}/parts/batch`,
        {
          method: 'POST',
          signal,
          body: { partNumbers },
        },
      )
      for (const grant of batch.items ?? []) {
        grantsByPart.set(grant.partNumber, grant)
      }
    }

    const completedParts: Array<MediaCompletedPart | undefined> = Array.from({ length: totalParts })
    let uploadedBytes = 0
    let completedCount = 0
    let nextPartIndex = 0
    let stickyRelayFallback = policy.uploadTransportMode === 'proxy'

    const reportProgress = () => {
      if (!onProgress) return
      const percent = file.size > 0 ? Math.min(100, Math.round((uploadedBytes / file.size) * 100)) : 100
      onProgress({
        uploadId: session.uploadId,
        assetKey: session.assetKey,
        uploadedBytes,
        totalBytes: file.size,
        completedParts: completedCount,
        totalParts,
        percent,
      })
    }

    reportProgress()

    const uploadSinglePart = async (partNumber: number): Promise<void> => {
      const grant = grantsByPart.get(partNumber)
      if (!grant) {
        throw new ApiError({
          status: 500,
          code: 'media.missing_part_grant',
          message: `Server did not return a presigned upload grant for part #${partNumber}.`,
        })
      }
      const startOffset = (partNumber - 1) * partSize
      const endOffset = Math.min(file.size, startOffset + partSize)
      const chunk = file.slice(startOffset, endOffset)
      const chunkBytes = endOffset - startOffset

      const relayUrl = grant.relayUrl?.trim() || ''
      const canFallbackToRelay = Boolean(
        relayUrl
        && relayUrl !== grant.uploadUrl
        && grant.transportMode !== 'direct'
        && policy.uploadTransportMode !== 'direct',
      )
      let useRelay = canFallbackToRelay && (stickyRelayFallback || grant.transportMode === 'proxy')

      let attempt = 0
      while (true) {
        throwIfAborted(signal)
        try {
          const targetUrl = useRelay ? relayUrl : grant.uploadUrl
          const headers: Record<string, string> = useRelay ? {} : { ...grant.headers }
          if (!headers['Content-Type'] && !headers['content-type']) {
            headers['Content-Type'] = 'application/octet-stream'
          }
          const resp = await partFetch(targetUrl, {
            method: useRelay ? 'PUT' : (grant.method || 'PUT'),
            headers,
            body: chunk,
            signal,
          })
          if (!resp.ok) {
            if (!useRelay && canFallbackToRelay && (resp.status === 0 || resp.status === 403 || resp.status >= 500)) {
              stickyRelayFallback = true
              useRelay = true
              continue
            }
            if (attempt < maxPartRetries && isRetryablePartStatus(resp.status)) {
              attempt++
              await sleepAbortable(retryBaseDelayMs * 2 ** (attempt - 1), signal)
              continue
            }
            throw new ApiError({
              status: resp.status,
              code: 'media.part_upload_failed',
              message: `Failed uploading part #${partNumber} (HTTP ${resp.status}).`,
            })
          }

          let etag = resp.headers.get('etag')?.trim() ?? ''
          if (!etag) {
            try {
              const payload = (await resp.json()) as { data?: { etag?: string }; etag?: string }
              etag = (payload?.data?.etag ?? payload?.etag ?? '').trim()
            } catch {
              etag = ''
            }
          }
          if (!etag) {
            // Browser direct PUT succeeded at TCP/HTTP level, but S3/RustFS CORS omitted
            // Access-Control-Expose-Headers: ETag. Fall back immediately to same-origin relay.
            if (!useRelay && canFallbackToRelay) {
              stickyRelayFallback = true
              useRelay = true
              continue
            }
            throw new ApiError({
              status: 502,
              code: 'media.missing_part_etag',
              message: `Storage endpoint omitted ETag header for part #${partNumber}.`,
            })
          }

          completedParts[partNumber - 1] = { partNumber, etag }
          uploadedBytes += chunkBytes
          completedCount += 1
          reportProgress()
          return
        } catch (err) {
          throwIfAborted(signal)
          const isApiErr = err instanceof ApiError
          if (!isApiErr && !useRelay && canFallbackToRelay) {
            stickyRelayFallback = true
            useRelay = true
            continue
          }
          if (!isApiErr && attempt < maxPartRetries) {
            attempt++
            await sleepAbortable(retryBaseDelayMs * 2 ** (attempt - 1), signal)
            continue
          }
          throw err
        }
      }
    }

    const workerCount = Math.min(concurrency, totalParts)
    const workers = Array.from({ length: workerCount }, async () => {
      while (true) {
        throwIfAborted(signal)
        const idx = nextPartIndex++
        if (idx >= totalParts) return
        await uploadSinglePart(idx + 1)
      }
    })
    await Promise.all(workers)

    const finalized = await client.requestData<MediaCompleteMultipartResult>(
      `/api/v1/media/multipart-uploads/${encodedUploadId}/complete`,
      {
        method: 'POST',
        signal,
        body: { parts: completedParts.filter((p): p is MediaCompletedPart => Boolean(p)) },
      },
    )
    completedFlag = true
    return finalized
  } finally {
    if (!completedFlag) {
      // Best-effort orphan cleanup when aborted or failed mid-flight.
      try {
        await client.request(`/api/v1/media/multipart-uploads/${encodedUploadId}`, {
          method: 'DELETE',
        })
      } catch {
        // Never mask original upload failure with cleanup error.
      }
    }
  }
}
