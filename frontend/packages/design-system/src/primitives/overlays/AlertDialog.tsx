import { useCallback, useRef, useState, type ReactNode } from 'react'
import { Button } from '../actions/Button.tsx'
import { BlockingAlertShell } from './ModalShell.tsx'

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
 * KIRAKIRA-inspired high-safety AlertDialog built on the shared `BlockingAlertShell`:
 * - Unified two-tone visual surface, circular semantic badge, `center top` pendulum swing,
 *   and internal `ScrollArea` body so Cancel/Confirm buttons never clip off-screen on short viewports.
 * - Always places initial focus on the safe `Cancel` button (`initialFocusRef={cancelRef}`).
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
  const buttonSeverity =
    severity === 'danger' ? 'danger' : severity === 'warning' ? 'warning' : 'default'

  return (
    <BlockingAlertShell
      open={open}
      onOpenChange={onOpenChange}
      variant="confirm"
      severity={severity}
      title={title}
      description={description}
      initialFocusRef={cancelRef}
      testId={testId}
      footerEnd={
        <>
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
        </>
      }
    />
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
