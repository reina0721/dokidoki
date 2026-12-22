import { Drawer as BaseDrawer } from '@base-ui/react/drawer'
import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import { useDesignSystemMessages, useVisualViewportOffset } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

export type DrawerSide = 'right' | 'left' | 'bottom'
export type DrawerSnapPoint = number | string

export interface DrawerProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly side?: DrawerSide
  readonly snapPoints?: readonly DrawerSnapPoint[]
  readonly snapPoint?: DrawerSnapPoint | null
  readonly defaultSnapPoint?: DrawerSnapPoint | null
  readonly onSnapPointChange?: (next: DrawerSnapPoint | null) => void
  readonly unsavedChanges?: boolean
  readonly onBeforeDismiss?: () => boolean | Promise<boolean>
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly footer?: ReactNode
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Drawer (`Sheet`) powered by `@base-ui/react/drawer`:
 * - Supports `right`, `left`, and `bottom` full-surface swipe-to-dismiss (`swipeDirection`)
 *   with Flex-aware `ScrollArea` height propagation, optional dirty-form guard, and mobile
 *   soft-keyboard viewport lift (`useVisualViewportOffset`).
 */
export function Drawer({
  open,
  onOpenChange,
  side = 'right',
  snapPoints,
  snapPoint,
  defaultSnapPoint,
  onSnapPointChange,
  unsavedChanges = false,
  onBeforeDismiss,
  title,
  description,
  closeLabel,
  footer,
  testId = 'drawer',
  children,
}: DrawerProps) {
  const messages = useDesignSystemMessages()
  const swipeDirection = side === 'bottom' ? 'down' : side === 'left' ? 'left' : 'right'
  useVisualViewportOffset(open)

  const handleOpenChange = (next: boolean) => {
    if (!next && unsavedChanges) {
      if (onBeforeDismiss) {
        void Promise.resolve(onBeforeDismiss()).then(allowed => {
          if (allowed) onOpenChange(false)
        })
      }
      return
    }
    onOpenChange(next)
  }

  return (
    <BaseDrawer.Root
      open={open}
      onOpenChange={handleOpenChange}
      swipeDirection={swipeDirection}
      snapPoints={snapPoints ? [...snapPoints] : undefined}
      snapPoint={snapPoint}
      defaultSnapPoint={defaultSnapPoint}
      onSnapPointChange={onSnapPointChange ? next => onSnapPointChange(next) : undefined}
    >
      <BaseDrawer.Portal>
        <BaseDrawer.Backdrop className="dkf-overlay-backdrop dkf-drawer-backdrop" />
        <BaseDrawer.Viewport className="dkf-drawer-viewport">
          <BaseDrawer.Popup
            data-testid={testId}
            data-unsaved={unsavedChanges ? 'true' : undefined}
            className={[
              'dkf-acrylic',
              'dkf-acrylic--modal',
              'dkf-acrylic--radius-lg',
              'dkf-drawer-popup',
              `dkf-drawer-popup--${side}`,
            ].join(' ')}
          >
            {side === 'bottom' ? (
              <div data-testid={`${testId}-grabber`} className="dkf-drawer-grabber-hit">
                <span aria-hidden="true" className="dkf-drawer-grabber" />
              </div>
            ) : null}

            <div className="dkf-dialog-popup__header">
              <div>
                <BaseDrawer.Title style={{ margin: 0, fontSize: '17px', fontWeight: 750 }}>
                  {title}
                </BaseDrawer.Title>
                {description ? (
                  <BaseDrawer.Description
                    style={{ margin: '4px 0 0', fontSize: '13px', color: 'var(--dkf-text-2)' }}
                  >
                    {description}
                  </BaseDrawer.Description>
                ) : null}
              </div>
              <BaseDrawer.Close
                render={
                  <SoftIconButton
                    size="sm"
                    label={closeLabel ?? messages.close}
                    className="dkf-dialog-close-btn"
                  >
                    <X size={17} />
                  </SoftIconButton>
                }
              />
            </div>

            <BaseDrawer.Content className="dkf-drawer-content">
              <ScrollArea
                className="dkf-dialog-popup__body"
                viewportTestId={`${testId}-scroll-viewport`}
              >
                <div style={{ paddingInlineEnd: '2px' }}>{children}</div>
              </ScrollArea>
            </BaseDrawer.Content>

            {footer ? <div className="dkf-dialog-popup__footer">{footer}</div> : null}
          </BaseDrawer.Popup>
        </BaseDrawer.Viewport>
      </BaseDrawer.Portal>
    </BaseDrawer.Root>
  )
}

export const Sheet = Drawer
