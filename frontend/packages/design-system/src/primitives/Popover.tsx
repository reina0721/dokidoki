import { Popover as BasePopover } from '@base-ui/react/popover'
import type { ReactElement, ReactNode } from 'react'

export interface PopoverProps {
  readonly trigger: ReactElement
  readonly children: ReactNode
  readonly side?: 'top' | 'bottom' | 'left' | 'right'
  readonly sideOffset?: number
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
}

/**
 * Borderless Tier 1 specular acrylic anchored Popover.
 */
export function Popover({
  trigger,
  children,
  side = 'bottom',
  sideOffset = 10,
  open,
  onOpenChange,
}: PopoverProps) {
  return (
    <BasePopover.Root open={open} onOpenChange={onOpenChange}>
      <BasePopover.Trigger render={trigger} />
      <BasePopover.Portal>
        <BasePopover.Positioner
          side={side}
          sideOffset={sideOffset}
          collisionPadding={16}
          style={{ zIndex: 'var(--dkf-z-popover)' }}
        >
          <BasePopover.Popup className="dkf-acrylic dkf-acrylic--radius-md dkf-popover-popup">
            {children}
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  )
}
