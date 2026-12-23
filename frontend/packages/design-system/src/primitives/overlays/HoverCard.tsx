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

const WARM_HANDOFF_WINDOW_MS = 420
const WARM_HANDOFF_DELAY_MS = 35
let lastHoverCardClosedAt = 0

function isCoarseTouchPointer(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia('(hover: none) and (pointer: coarse)').matches
}

/**
 * Interactive pointer-bridged HoverCard wrapping `@base-ui/react/preview-card`
 * for creator profile preview cards and inline wiki term popovers.
 * Shares a short `420ms` warm-handoff window across sibling triggers so gliding across
 * creator avatars transitions smoothly without repeating the initial hover-intent delay.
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
  const [warmHandoff, setWarmHandoff] = useState(false)
  const resolvedOpen = controlledOpen ?? uncontrolledOpen

  const syncWarmState = () => {
    const isWarm = lastHoverCardClosedAt > 0 && Date.now() - lastHoverCardClosedAt <= WARM_HANDOFF_WINDOW_MS
    setWarmHandoff(isWarm)
  }

  const handleOpenChange = (next: boolean) => {
    if (next) {
      syncWarmState()
    } else {
      lastHoverCardClosedAt = Date.now()
      setWarmHandoff(false)
    }
    setUncontrolledOpen(next)
    onOpenChange?.(next)
  }

  return (
    <BasePreviewCard.Root open={resolvedOpen} onOpenChange={handleOpenChange}>
      <BasePreviewCard.Trigger
        delay={warmHandoff ? Math.min(delay, WARM_HANDOFF_DELAY_MS) : delay}
        closeDelay={closeDelay}
        render={trigger}
        onPointerEnter={syncWarmState}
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
            data-instant={warmHandoff ? '' : undefined}
            className="dkf-acrylic dkf-acrylic--radius-md dkf-hover-card"
          >
            {children}
          </BasePreviewCard.Popup>
        </BasePreviewCard.Positioner>
      </BasePreviewCard.Portal>
    </BasePreviewCard.Root>
  )
}
