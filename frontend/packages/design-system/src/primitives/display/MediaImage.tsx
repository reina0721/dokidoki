import { Eye, ImageOff } from 'lucide-react'
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { useDesignSystemMessages } from '../control-contract.ts'

export interface MediaImageProps {
  readonly src?: string | null
  readonly alt: string
  readonly aspectRatio?: string
  readonly sizes?: string
  readonly srcSet?: string
  readonly priority?: boolean
  readonly spoiler?: boolean
  readonly spoilerLabel?: string
  readonly fallback?: ReactNode
  readonly className?: string
  readonly style?: CSSProperties
  readonly testId?: string
}

/**
 * Production media image primitive engineered for real CDN feeds, avatars, and Lightbox views:
 * - Reserves intrinsic aspect ratio to prevent cumulative layout shift (CLS = 0).
 * - Renders a neutral shimmer skeleton until decoded, then fades in smoothly without flicker.
 * - Gracefully degrades on CDN 404 / offline failures with an informative low-contrast fallback.
 * - Optional `spoiler` mode blurs sensitive/spoiler covers until explicitly revealed by pointer or keyboard.
 */
export function MediaImage({
  src,
  alt,
  aspectRatio = '16 / 9',
  sizes,
  srcSet,
  priority = false,
  spoiler = false,
  spoilerLabel,
  fallback,
  className,
  style,
  testId,
}: MediaImageProps) {
  const messages = useDesignSystemMessages()
  const imgRef = useRef<HTMLImageElement>(null)
  const [status, setStatus] = useState<'loading' | 'loaded' | 'error'>(src ? 'loading' : 'error')
  const [revealed, setRevealed] = useState(!spoiler)

  useEffect(() => {
    if (!src) {
      setStatus('error')
      return
    }
    const img = imgRef.current
    if (img?.complete && img.naturalWidth > 0) {
      setStatus('loaded')
      return
    }
    setStatus('loading')
  }, [src])

  useEffect(() => {
    setRevealed(!spoiler)
  }, [spoiler])

  const spoilerHidden = spoiler && !revealed

  return (
    <span
      data-testid={testId}
      data-state={status}
      data-spoiler-hidden={spoilerHidden ? 'true' : undefined}
      className={['dkf-media-image', className].filter(Boolean).join(' ')}
      style={{ aspectRatio, ...style }}
    >
      {status === 'loading' ? <span aria-hidden="true" className="dkf-media-image__shimmer" /> : null}

      {src && status !== 'error' ? (
        <img
          ref={imgRef}
          src={src}
          srcSet={srcSet}
          sizes={sizes}
          alt={alt}
          loading={priority ? 'eager' : 'lazy'}
          decoding={priority ? 'sync' : 'async'}
          className="dkf-media-image__img"
          onLoad={() => setStatus('loaded')}
          onError={() => setStatus('error')}
        />
      ) : (
        <span className="dkf-media-image__fallback" role="img" aria-label={alt || messages.mediaLoadError}>
          {fallback ?? (
            <>
              <ImageOff size={20} strokeWidth={1.8} aria-hidden="true" />
              <span>{messages.mediaLoadError}</span>
            </>
          )}
        </span>
      )}

      {spoilerHidden && status !== 'error' ? (
        <button
          {...rippleProps({ tone: 'on-accent' })}
          type="button"
          data-testid={testId ? `${testId}-reveal` : undefined}
          className="dkf-media-image__spoiler-btn"
          onClick={e => {
            e.stopPropagation()
            setRevealed(true)
          }}
        >
          <Eye size={18} aria-hidden="true" />
          <span>{spoilerLabel ?? messages.mediaRevealSpoiler}</span>
        </button>
      ) : null}
    </span>
  )
}
