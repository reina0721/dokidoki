import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog'
import { AlertTriangle, Info, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { Button } from '../actions/Button.tsx'

export type AlertDialogSeverity = 'info' | 'warning' | 'danger'

export interface AlertDialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly severity?: AlertDialogSeverity
  readonly title: string
  readonly description: ReactNode
  readonly cancelLabel?: string
  readonly confirmLabel?: string
  readonly onConfirm: () => Promise<unknown> | void
  readonly testId?: string
}

export interface ConfirmDialogOptions {
  readonly severity?: AlertDialogSeverity
  readonly title: string
  readonly description: ReactNode
  readonly cancelLabel?: string
  readonly confirmLabel?: string
}

interface QueuedConfirmEntry extends ConfirmDialogOptions {
  readonly id: number
  readonly resolve: (accepted: boolean) => void
}

/**
 * KIRAKIRA-inspired high-safety AlertDialog:
 * - Blocks accidental backdrop-click dismissal (wraps `@base-ui/react/alert-dialog`) and
 *   triggers the signature `center top` pendulum `swing` wobble whenever the user clicks outside.
 * - Desaturates background distractions via `grayscale(0.35)` focus backdrop.
 * - Always places initial focus on the safe `Cancel` button (`initialFocus={cancelRef}`).
 * - Pairs semantic icon badge with width-locked async confirm button (`onAsyncClick`).
 */
export function AlertDialog({
  open,
  onOpenChange,
  severity = 'danger',
  title,
  description,
  cancelLabel = 'Cancel',
  confirmLabel = 'Confirm',
  onConfirm,
  testId = 'alert-dialog',
}: AlertDialogProps) {
  const cancelRef = useRef<HTMLButtonElement>(null)
  const [swingCount, setSwingCount] = useState(0)
  const [isSwinging, setIsSwinging] = useState(false)
  const swingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (!open) {
      setSwingCount(0)
      setIsSwinging(false)
      if (swingTimerRef.current) {
        clearTimeout(swingTimerRef.current)
        swingTimerRef.current = null
      }
    }
  }, [open])

  useEffect(() => {
    return () => {
      if (swingTimerRef.current) clearTimeout(swingTimerRef.current)
    }
  }, [])

  const triggerSwing = useCallback(() => {
    setSwingCount(c => c + 1)
    setIsSwinging(true)
    if (swingTimerRef.current) clearTimeout(swingTimerRef.current)
    swingTimerRef.current = setTimeout(() => {
      setIsSwinging(false)
      swingTimerRef.current = null
    }, 520)
  }, [])

  const iconClass = [
    'dkf-alert-dialog__icon',
    severity === 'warning'
      ? 'dkf-alert-dialog__icon--warning'
      : severity === 'danger'
        ? 'dkf-alert-dialog__icon--danger'
        : null,
  ]
    .filter(Boolean)
    .join(' ')

  const buttonSeverity =
    severity === 'danger' ? 'danger' : severity === 'warning' ? 'warning' : 'default'
  const swingParity = swingCount > 0 ? (swingCount % 2 === 1 ? 'odd' : 'even') : undefined

  return (
    <BaseAlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseAlertDialog.Portal>
        <BaseAlertDialog.Backdrop
          data-testid={`${testId}-backdrop`}
          className="dkf-alert-backdrop"
          onPointerDown={e => {
            if (e.button !== 0) return
            triggerSwing()
          }}
        />
        <BaseAlertDialog.Popup
          initialFocus={cancelRef}
          data-testid={testId}
          data-swinging={isSwinging ? 'true' : undefined}
          data-swing-count={String(swingCount)}
          data-swing-parity={swingParity}
          className="dkf-acrylic dkf-acrylic--modal dkf-acrylic--radius-lg dkf-dialog-popup dkf-dialog-popup--sm dkf-dialog-popup--swingable"
          style={{
            transition:
              'opacity 210ms var(--dkf-ease-out-max), transform 230ms var(--dkf-ease-out-damped)',
          }}
        >
          <div className="dkf-alert-dialog__row">
            <span aria-hidden="true" className={iconClass}>
              {severity === 'danger' ? (
                <Trash2 size={20} />
              ) : severity === 'warning' ? (
                <AlertTriangle size={20} />
              ) : (
                <Info size={20} />
              )}
            </span>
            <div style={{ minWidth: 0, flex: 1 }}>
              <BaseAlertDialog.Title style={{ margin: 0, fontSize: '17px', fontWeight: 750 }}>
                {title}
              </BaseAlertDialog.Title>
              <BaseAlertDialog.Description
                render={
                  <div
                    style={{
                      margin: '6px 0 0',
                      fontSize: '13.5px',
                      lineHeight: 1.55,
                      color: 'var(--dkf-text-2)',
                    }}
                  />
                }
              >
                {description}
              </BaseAlertDialog.Description>
            </div>
          </div>

          <div className="dkf-alert-dialog__footer">
            <Button
              ref={cancelRef}
              variant="tertiary"
              data-testid={`${testId}-cancel`}
              onClick={() => onOpenChange(false)}
            >
              {cancelLabel}
            </Button>
            <Button
              variant="primary"
              severity={buttonSeverity}
              data-testid={`${testId}-confirm`}
              onAsyncClick={async () => {
                await onConfirm()
                onOpenChange(false)
              }}
            >
              {confirmLabel}
            </Button>
          </div>
        </BaseAlertDialog.Popup>
      </BaseAlertDialog.Portal>
    </BaseAlertDialog.Root>
  )
}

/**
 * Imperative FIFO confirmation queue (`confirm(...) -> Promise<boolean>`).
 */
export function useConfirmQueue() {
  const nextIdRef = useRef(1)
  const [queue, setQueue] = useState<readonly QueuedConfirmEntry[]>([])

  const confirm = useCallback((options: ConfirmDialogOptions): Promise<boolean> => {
    return new Promise<boolean>(resolve => {
      const id = nextIdRef.current++
      setQueue(prev => [...prev, { ...options, id, resolve }])
    })
  }, [])

  const settleCurrent = useCallback((accepted: boolean, expectedId?: number) => {
    setQueue(prev => {
      if (prev.length === 0) return prev
      const [head, ...rest] = prev
      if (expectedId !== undefined && head && head.id !== expectedId) return prev
      head?.resolve(accepted)
      return rest
    })
  }, [])

  return {
    currentConfirm: queue[0] ?? null,
    confirm,
    settleCurrent,
  }
}
