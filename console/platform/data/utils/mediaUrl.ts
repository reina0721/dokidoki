export type AdminMediaPreviewVariant = 'original' | 'thumb' | 'medium' | 'large'

const DIRECT_URL_RE = /^(https?:\/\/|\/|data:|blob:)/i
const IMAGE_EXT_RE = /\.(png|jpe?g|webp|avif|gif|bmp|svg|ico)(\?.*)?$/i
const VIDEO_EXT_RE = /\.(mp4|webm|m3u8|mov|mkv|ogg)(\?.*)?$/i

export function resolveAdminMediaUrl(
  assetKeyOrUrl: string | null | undefined,
  variant: AdminMediaPreviewVariant = 'original',
): string | null {
  const raw = assetKeyOrUrl?.trim()
  if (!raw) return null
  if (DIRECT_URL_RE.test(raw)) return raw
  const params = new URLSearchParams({ assetKey: raw })
  if (variant !== 'original') {
    params.set('variant', variant)
  }
  return `/api/v1/admin/media/preview?${params.toString()}`
}

export function isLikelyImageAsset(keyOrUrl: string): boolean {
  const raw = keyOrUrl.trim()
  if (!raw) return false
  if (IMAGE_EXT_RE.test(raw)) return true
  return /(?:avatar|banner|cover|image|icon|thumb|photo|illustration|manga|badge|decoration)/i.test(raw)
    && !VIDEO_EXT_RE.test(raw)
    && !/\.pdf(\?.*)?$/i.test(raw)
}

export function isLikelyVideoAsset(keyOrUrl: string): boolean {
  const raw = keyOrUrl.trim()
  if (!raw) return false
  if (VIDEO_EXT_RE.test(raw)) return true
  return /(?:video-stream|moment-live-video|streams\/)/i.test(raw)
}
