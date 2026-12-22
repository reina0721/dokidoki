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
 * Geometry-matched 3-mode (`grid | list | tile`) `ThumbCard` skeleton placeholder
 * guaranteeing `0.00 CLS` across all view modes.
 */
export function SkeletonThumbCard({
  layout = 'grid',
  testId,
}: {
  readonly layout?: ThumbCardLayout
  readonly testId?: string
}) {
  if (layout === 'tile') {
    return (
      <div aria-hidden="true" data-testid={testId} data-layout="tile">
        <Skeleton
          width="100%"
          height="auto"
          radius="var(--dkf-radius-card)"
          style={{ aspectRatio: '16 / 9' }}
        />
      </div>
    )
  }

  if (layout === 'list') {
    return (
      <div
        aria-hidden="true"
        data-testid={testId}
        data-layout="list"
        style={{ display: 'flex', gap: '16px', alignItems: 'flex-start' }}
      >
        <Skeleton
          width={210}
          height="auto"
          radius="var(--dkf-radius-card)"
          style={{ aspectRatio: '16 / 9', flexShrink: 0 }}
        />
        <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '10px', paddingTop: '4px' }}>
          <Skeleton height={17} width="78%" />
          <Skeleton height={13} width="94%" />
          <div style={{ display: 'flex', gap: '12px', marginTop: '6px' }}>
            <Skeleton height={12} width="26%" />
            <Skeleton height={12} width="18%" />
          </div>
        </div>
      </div>
    )
  }

  return (
    <div aria-hidden="true" data-testid={testId} data-layout="grid" style={{ display: 'flex', flexDirection: 'column' }}>
      <Skeleton
        width="100%"
        height="auto"
        radius="var(--dkf-radius-card)"
        style={{ aspectRatio: '16 / 9' }}
      />
      <div style={{ padding: '10px 4px 2px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
        <Skeleton height={15} width="92%" />
        <Skeleton height={14} width="66%" />
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginTop: '2px' }}>
          <Skeleton height={12} width="38%" />
          <Skeleton height={12} width="24%" />
        </div>
      </div>
    </div>
  )
}
