import { Tooltip as BaseTooltip } from '@base-ui/react/tooltip'
import type { ReactElement, ReactNode } from 'react'

export interface TooltipProviderProps {
  readonly delay?: number
  readonly closeDelay?: number
  readonly timeout?: number
  readonly children: ReactNode
}

/**
 * Shared TooltipProvider enabling `0ms` instant Warm Handoff across adjacent toolbar buttons
 * within a `450ms` window after the initial `320ms` hover intent delay.
 */
export function TooltipProvider({
  delay = 320,
  closeDelay = 80,
  timeout = 450,
  children,
}: TooltipProviderProps) {
  return (
    <BaseTooltip.Provider delay={delay} closeDelay={closeDelay} timeout={timeout}>
      {children}
    </BaseTooltip.Provider>
  )
}

export interface TooltipProps {
  readonly content: ReactNode
  readonly side?: 'top' | 'right' | 'bottom' | 'left'
  readonly sideOffset?: number
  readonly disabled?: boolean
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
  readonly testId?: string
  readonly children: ReactElement
}

/**
 * Borderless Tier 1 acrylic Tooltip bubble:
 * - Instant `0ms` handoff (`data-instant`) when sweeping across sibling triggers inside `TooltipProvider`.
 * - Automatically suppressed on coarse touch pointers (`@media (hover: none) and (pointer: coarse)`).
 */
export function Tooltip({
  content,
  side = 'top',
  sideOffset = 8,
  disabled = false,
  open,
  onOpenChange,
  testId,
  children,
}: TooltipProps) {
  if (disabled || content === null || content === undefined || content === '') {
    return children
  }

  return (
    <BaseTooltip.Root open={open} onOpenChange={onOpenChange}>
      <BaseTooltip.Trigger render={children} />
      <BaseTooltip.Portal>
        <BaseTooltip.Positioner
          side={side}
          sideOffset={sideOffset}
          collisionPadding={12}
          style={{ zIndex: 'var(--dkf-z-toast)' }}
        >
          <BaseTooltip.Popup
            data-testid={testId}
            className="dkf-acrylic dkf-acrylic--radius-md dkf-tooltip-popup"
            style={{
              transition:
                'opacity 150ms var(--dkf-ease-out-max), transform 160ms var(--dkf-ease-out-damped)',
            }}
          >
            {content}
          </BaseTooltip.Popup>
        </BaseTooltip.Positioner>
      </BaseTooltip.Portal>
    </BaseTooltip.Root>
  )
}
