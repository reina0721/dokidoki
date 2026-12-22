import { ScrollArea as BaseScrollArea } from '@base-ui/react/scroll-area'
import type { CSSProperties, ReactNode } from 'react'

export interface ScrollAreaProps {
  readonly maxHeight?: number | string
  readonly height?: number | string
  readonly className?: string
  readonly style?: CSSProperties
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Custom auto-hiding thin capsule ScrollArea wrapping `@base-ui/react/scroll-area`.
 * Hides chunky OS scrollbars and fades in a slim rounded thumb on hover or active scrolling.
 */
export function ScrollArea({
  maxHeight,
  height,
  className,
  style,
  testId,
  children,
}: ScrollAreaProps) {
  return (
    <BaseScrollArea.Root
      data-testid={testId}
      className={['dkf-scroll-area', className].filter(Boolean).join(' ')}
      style={{ height, maxHeight, ...style }}
    >
      <BaseScrollArea.Viewport
        className="dkf-scroll-area__viewport"
        style={{ maxHeight }}
      >
        <BaseScrollArea.Content>{children}</BaseScrollArea.Content>
      </BaseScrollArea.Viewport>
      <BaseScrollArea.Scrollbar
        orientation="vertical"
        className="dkf-scroll-area__bar dkf-scroll-area__bar--vertical"
      >
        <BaseScrollArea.Thumb className="dkf-scroll-area__thumb" />
      </BaseScrollArea.Scrollbar>
      <BaseScrollArea.Scrollbar
        orientation="horizontal"
        className="dkf-scroll-area__bar dkf-scroll-area__bar--horizontal"
      >
        <BaseScrollArea.Thumb className="dkf-scroll-area__thumb" />
      </BaseScrollArea.Scrollbar>
    </BaseScrollArea.Root>
  )
}
