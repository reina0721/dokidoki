import type { CSSProperties } from 'react'
import type { ThumbCardLayout } from '../display/ThumbCard.tsx'

export interface SkeletonProps {
  readonly width?: number | string
  readonly height?: number | string
  readonly radius?: number | string
  readonly circle?: boolean
  readonly className?: string
  readonly style?: CSSProperties
  readonly testId?: string
}

/**
 * Pure neutral shimmer Skeleton (`--dkf-shimmer-base` → `--dkf-shimmer-peak`, zero muddy accent tint).
 */
export function Skeleton({
  width = '100%',
  height = 16,
  radius,
  circle = false,
  className,
  style,
  testId,
}: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      data-testid={testId}
      className={['dkf-skeleton', className].filter(Boolean).join(' ')}
      style={{
        width,
        height,
        borderRadius: circle ? '50%' : radius,
        ...style,
      }}
    />
  )
}

export function SkeletonAvatar({ size = 40 }: { readonly size?: number }) {
  return <Skeleton width={size} height={size} circle />
}

export function SkeletonText({
  lines = 3,
  lastLineWidth = '64%',
}: {
  readonly lines?: number
  readonly lastLineWidth?: string
}) {
  return (
    <div aria-hidden="true" style={{ display: 'flex', flexDirection: 'column', gap: '8px', width: '100%' }}>
      {Array.from({ length: Math.max(1, lines) }, (_, idx) => (
        <Skeleton
          key={idx}
          height={13}
          width={idx === lines - 1 && lines > 1 ? lastLineWidth : '100%'}
        />
      ))}
    </div>
  )
}

/**
 * Geometry-locked 3-mode (`grid | list | tile`) `ThumbCard` skeleton placeholder sharing the exact
 * `.dkf-thumb-card` box model tokens (`padding`, `margin`, cover width/aspect-ratio, title & meta heights)
 * so swapping Skeleton -> ThumbCard keeps layout shift within `<= 1px` across every layout mode.
 */
export function SkeletonThumbCard({
  layout = 'grid',
  testId,
}: {
  readonly layout?: ThumbCardLayout
  readonly testId?: string
}) {
  const classes = [
    'dkf-thumb-card',
    'dkf-thumb-card--skeleton',
    layout !== 'grid' ? `dkf-thumb-card--${layout}` : null,
  ]
    .filter(Boolean)
    .join(' ')

  if (layout === 'tile') {
    return (
      <div aria-hidden="true" data-testid={testId} data-layout="tile" className={classes}>
        <div className="dkf-thumb-card__cover">
          <Skeleton width="100%" height="100%" radius="var(--dkf-radius-card)" />
        </div>
      </div>
    )
  }

  if (layout === 'list') {
    return (
      <div aria-hidden="true" data-testid={testId} data-layout="list" className={classes}>
        <div className="dkf-thumb-card__cover">
          <Skeleton width="100%" height="100%" radius="var(--dkf-radius-card)" />
        </div>
        <div className="dkf-thumb-card__body">
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
            <Skeleton height={20} width="72%" />
            <Skeleton height={14} width="92%" />
            <Skeleton height={14} width="64%" />
          </div>
          <div className="dkf-thumb-card__meta">
            <Skeleton height={14} width="24%" />
            <Skeleton height={14} width="16%" />
          </div>
        </div>
      </div>
    )
  }

  return (
    <div aria-hidden="true" data-testid={testId} data-layout="grid" className={classes}>
      <div className="dkf-thumb-card__cover">
        <Skeleton width="100%" height="100%" radius="var(--dkf-radius-card)" />
      </div>
      <div className="dkf-thumb-card__body">
        <div className="dkf-thumb-card__title" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'center', gap: '7px' }}>
          <Skeleton height={15} width="92%" />
          <Skeleton height={14} width="66%" />
        </div>
        <div className="dkf-thumb-card__meta">
          <Skeleton height={13} width="38%" />
          <Skeleton height={13} width="24%" />
        </div>
      </div>
    </div>
  )
}
