import { useCallback, useRef, useState, type ReactNode } from 'react'
import { Button } from '../actions/Button.tsx'
import { useDesignSystemMessages } from '../control-contract.ts'
import { BlockingAlertShell, type BlockingModalSeverity } from './ModalShell.tsx'

export type AlertModalSeverity = BlockingModalSeverity

export interface AlertModalOptions {
  readonly severity?: AlertModalSeverity
  readonly title?: string
  readonly description: ReactNode
  readonly acknowledgeLabel?: string
  readonly footerStart?: ReactNode
}

export interface AlertModalProps {
  readonly open: boolean
  readonly onAcknowledge: () => void
  readonly severity?: AlertModalSeverity
  readonly title?: string
  readonly description: ReactNode
  readonly acknowledgeLabel?: string
  readonly footerStart?: ReactNode
  readonly testId?: string
}

interface QueuedAlertEntry extends AlertModalOptions {
  readonly id: number
  readonly resolve: () => void
}

/**
 * KIRAKIRA `Alert.vue`-inspired blocking attention dialog (`提示您` / `了然`),
 * powered by the shared `BlockingAlertShell` with grayscale focus veil, 3-beat staggered entrance,
 * center-top pendulum outside-click wobble, and internal `ScrollArea` body protection.
 */
export function AlertModal({
  open,
  onAcknowledge,
  severity = 'info',
  title = 'DokiDoki 提示您',
  description,
  acknowledgeLabel,
  footerStart,
  testId = 'alert-modal',
}: AlertModalProps) {
  const messages = useDesignSystemMessages()
  const ackRef = useRef<HTMLButtonElement>(null)

  const buttonSeverity =
    severity === 'danger'
      ? 'danger'
      : severity === 'warning'
        ? 'warning'
        : severity === 'success'
          ? 'success'
          : 'default'

  return (
    <BlockingAlertShell
      open={open}
      onOpenChange={nextOpen => {
        if (!nextOpen) onAcknowledge()
      }}
      variant="alert"
      severity={severity}
      title={title}
      description={description}
      initialFocusRef={ackRef}
      footerStart={footerStart}
      testId={testId}
      footerEnd={
        <Button
          ref={ackRef}
          variant="primary"
          severity={buttonSeverity}
          data-testid={`${testId}-ack`}
          onClick={onAcknowledge}
        >
          {acknowledgeLabel ?? messages.confirm}
        </Button>
      }
    />
  )
}

/**
 * Imperative FIFO alert queue (`showAlert(...) -> Promise<void>`) powering global
 * `DokiDoki 提示您` notifications without per-page modal boilerplate.
 */
export function useAlertQueue() {
  const nextIdRef = useRef(1)
  const [queue, setQueue] = useState<readonly QueuedAlertEntry[]>([])

  const showAlert = useCallback(
    (input: string | AlertModalOptions): Promise<void> => {
      const normalized: AlertModalOptions =
        typeof input === 'string' ? { description: input } : input
      return new Promise<void>(resolve => {
        const id = nextIdRef.current++
        setQueue(prev => [...prev, { ...normalized, id, resolve }])
      })
    },
    [],
  )

  const acknowledgeCurrent = useCallback(() => {
    setQueue(prev => {
      if (prev.length === 0) return prev
      const [head, ...rest] = prev
      head?.resolve()
      return rest
    })
  }, [])

  return {
    currentAlert: queue[0] ?? null,
    showAlert,
    acknowledgeCurrent,
  }
}
