import { PreviewCard as BasePreviewCard } from '@base-ui/react/preview-card'
import { useState, type ReactElement, type ReactNode } from 'react'

export interface HoverCardProps {
  readonly trigger: ReactElement
  readonly side?: 'top' | 'right' | 'bottom' | 'left'
  readonly align?: 'start' | 'center' | 'end'
  readonly sideOffset?: number
  readonly delay?: number
  readonly closeDelay?: number
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
  readonly testId?: string
  readonly children: ReactNode
}

function isCoarseTouchPointer(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia('(hover: none) and (pointer: coarse)').matches
}

/**
 * Interactive pointer-bridged HoverCard wrapping `@base-ui/react/preview-card`
 * for creator profile preview cards and inline wiki term popovers.
 * Falls back cleanly to tap-to-toggle on coarse touchscreen devices where hover does not exist.
 */
export function HoverCard({
  trigger,
  side = 'bottom',
  align = 'start',
  sideOffset = 10,
  delay = 220,
  closeDelay = 160,
  open: controlledOpen,
  onOpenChange,
  testId = 'hover-card',
  children,
}: HoverCardProps) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(false)
  const resolvedOpen = controlledOpen ?? uncontrolledOpen

  const handleOpenChange = (next: boolean) => {
    setUncontrolledOpen(next)
    onOpenChange?.(next)
  }

  return (
    <BasePreviewCard.Root open={resolvedOpen} onOpenChange={handleOpenChange}>
      <BasePreviewCard.Trigger
        delay={delay}
        closeDelay={closeDelay}
        render={trigger}
        onClick={e => {
          if (isCoarseTouchPointer()) {
            e.preventDefault()
            e.stopPropagation()
            handleOpenChange(!resolvedOpen)
          }
        }}
      />
      <BasePreviewCard.Portal>
        <BasePreviewCard.Positioner
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={16}
          style={{ zIndex: 'var(--dkf-z-popover)' }}
        >
          <BasePreviewCard.Popup
            data-testid={testId}
            className="dkf-acrylic dkf-acrylic--radius-md dkf-hover-card"
          >
            {children}
          </BasePreviewCard.Popup>
        </BasePreviewCard.Positioner>
      </BasePreviewCard.Portal>
    </BasePreviewCard.Root>
  )
}
