import type { ReactNode } from 'react'

export type StageMotionDirection = 'forward' | 'backward' | 'refresh'

export interface StageTransitionProps {
  readonly stageKey: string
  readonly direction?: StageMotionDirection
  readonly className?: string
  readonly children: ReactNode
}

/**
 * Interruptible directional content transition wrapper (`220ms cubic-bezier(0.1, 0.9, 0.2, 1)`),
 * eliminating 0ms jarring view flashes when switching tabs, destinations, or refreshing feeds.
 */
export function StageTransition({
  stageKey,
  direction = 'refresh',
  className,
  children,
}: StageTransitionProps) {
  return (
    <div
      key={stageKey}
      data-motion={direction}
      className={['dkf-stage', className].filter(Boolean).join(' ')}
    >
      {children}
    </div>
  )
}
