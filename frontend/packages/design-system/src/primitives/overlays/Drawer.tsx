import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { X } from 'lucide-react'
import { useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

export type DrawerSide = 'right' | 'left' | 'bottom'

export interface DrawerProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly side?: DrawerSide
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly footer?: ReactNode
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Drawer (`Sheet`) supporting desktop `left`/`right` side panels
 * and mobile `bottom` sheets with 1:1 `setPointerCapture` drag-to-dismiss & upward rubber-band damping.
 */
export function Drawer({
  open,
  onOpenChange,
  side = 'right',
  title,
  description,
  closeLabel = 'Close',
  footer,
  testId = 'drawer',
  children,
}: DrawerProps) {
  const [dragY, setDragY] = useState<number | null>(null)
  const dragStartRef = useRef<{ y: number; time: number }>({ y: 0, time: 0 })

  const handleGrabberPointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (side !== 'bottom' || e.button !== 0) return
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    dragStartRef.current = { y: e.clientY, time: performance.now() }
    setDragY(0)
  }

  const handleGrabberPointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (side !== 'bottom' || dragY === null || !e.currentTarget.hasPointerCapture?.(e.pointerId)) return
    const dy = e.clientY - dragStartRef.current.y
    if (dy >= 0) {
      setDragY(dy)
    } else {
      // Damped rubber-band resistance when over-dragging upward
      setDragY(-Math.min(22, Math.sqrt(-dy) * 3.5))
    }
  }

  const handleGrabberPointerEnd = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (side !== 'bottom' || dragY === null) return
    const dy = e.clientY - dragStartRef.current.y
    const elapsed = Math.max(1, performance.now() - dragStartRef.current.time)
    const velocityY = dy / elapsed
    setDragY(null)
    if (dy > 96 || (dy > 28 && velocityY > 0.55)) {
      onOpenChange(false)
    }
  }

  return (
    <BaseDialog.Root
      open={open}
      onOpenChange={next => {
        setDragY(null)
        onOpenChange(next)
      }}
    >
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className="dkf-overlay-backdrop" />
        <BaseDialog.Popup
          data-testid={testId}
          className={[
            'dkf-acrylic',
            'dkf-acrylic--modal',
            'dkf-acrylic--radius-lg',
            'dkf-drawer-popup',
            `dkf-drawer-popup--${side}`,
          ].join(' ')}
          style={{
            transform: dragY !== null ? `translate3d(0, ${dragY.toFixed(1)}px, 0)` : undefined,
            transition:
              dragY !== null
                ? 'none'
                : 'transform 260ms var(--dkf-ease-out-damped), opacity 210ms var(--dkf-ease-out-max)',
          }}
        >
          {side === 'bottom' ? (
            <div
              data-testid={`${testId}-grabber`}
              className="dkf-drawer-grabber-hit"
              onPointerDown={handleGrabberPointerDown}
              onPointerMove={handleGrabberPointerMove}
              onPointerUp={handleGrabberPointerEnd}
              onPointerCancel={() => setDragY(null)}
            >
              <span aria-hidden="true" className="dkf-drawer-grabber" />
            </div>
          ) : null}

          <div
            style={{
              display: 'flex',
              alignItems: 'flex-start',
              justifyContent: 'space-between',
              gap: '14px',
              marginBottom: '14px',
              flexShrink: 0,
            }}
          >
            <div>
              <BaseDialog.Title style={{ margin: 0, fontSize: '17px', fontWeight: 750 }}>
                {title}
              </BaseDialog.Title>
              {description ? (
                <BaseDialog.Description style={{ margin: '4px 0 0', fontSize: '13px', color: 'var(--dkf-text-2)' }}>
                  {description}
                </BaseDialog.Description>
              ) : null}
            </div>
            <BaseDialog.Close
              render={
                <SoftIconButton size="sm" label={closeLabel}>
                  <X size={17} />
                </SoftIconButton>
              }
            />
          </div>

          <ScrollArea style={{ flex: 1, minHeight: 0 }}>
            <div style={{ paddingRight: '2px' }}>{children}</div>
          </ScrollArea>

          {footer ? (
            <div
              style={{
                display: 'flex',
                justifyContent: 'flex-end',
                gap: '10px',
                paddingTop: '16px',
                flexShrink: 0,
              }}
            >
              {footer}
            </div>
          ) : null}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}

export const Sheet = Drawer
