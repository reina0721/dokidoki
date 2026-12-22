import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog'
import { AlertTriangle, Check, Info, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { Button } from '../actions/Button.tsx'
import { useDesignSystemMessages } from '../control-contract.ts'

export type AlertModalSeverity = 'info' | 'success' | 'warning' | 'danger'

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
 * KIRAKIRA `Alert.vue`-inspired blocking attention dialog (`提示您` / `了然`):
 * - Desaturates the background world with a subtle `grayscale(0.4)` focus veil while keeping
 *   the frosted acrylic card vivid and borderless.
 * - Choreographs a 3-beat staggered entrance (`icon` -> `title` -> `description & action`)
 *   anchored at `transform-origin: center top`.
 * - Clicking outside on the blank backdrop NEVER silently dismisses or ignores the user:
 *   it triggers the signature pendulum `swing` wobble (`-5° -> +4° -> -3° -> +2° -> -1° -> 0°`)
 *   pivoting from `center top`, re-triggerable on every consecutive click with zero reflow.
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

  const buttonSeverity =
    severity === 'danger'
      ? 'danger'
      : severity === 'warning'
        ? 'warning'
        : severity === 'success'
          ? 'success'
          : 'default'

  const swingParity = swingCount > 0 ? (swingCount % 2 === 1 ? 'odd' : 'even') : undefined

  return (
    <BaseAlertDialog.Root
      open={open}
      onOpenChange={nextOpen => {
        if (!nextOpen) onAcknowledge()
      }}
    >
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
          initialFocus={ackRef}
          data-testid={testId}
          data-severity={severity}
          data-swinging={isSwinging ? 'true' : undefined}
          data-swing-count={String(swingCount)}
          data-swing-parity={swingParity}
          className="dkf-acrylic dkf-acrylic--modal dkf-acrylic--radius-lg dkf-alert-modal"
        >
          <div className="dkf-alert-modal__body">
            <span
              aria-hidden="true"
              className={`dkf-alert-modal__icon dkf-alert-modal__icon--${severity}`}
            >
              {severity === 'success' ? (
                <Check size={24} strokeWidth={2.8} />
              ) : severity === 'warning' ? (
                <AlertTriangle size={23} strokeWidth={2.4} />
              ) : severity === 'danger' ? (
                <X size={24} strokeWidth={2.8} />
              ) : (
                <Info size={24} strokeWidth={2.5} />
              )}
            </span>
            <div className="dkf-alert-modal__content">
              <BaseAlertDialog.Title className="dkf-alert-modal__title">
                {title}
              </BaseAlertDialog.Title>
              <BaseAlertDialog.Description
                render={<div className="dkf-alert-modal__desc" />}
              >
                {description}
              </BaseAlertDialog.Description>
            </div>
          </div>

          <div className="dkf-alert-modal__footer">
            <div className="dkf-alert-modal__footer-start">{footerStart}</div>
            <div className="dkf-alert-modal__footer-end">
              <Button
                ref={ackRef}
                variant="primary"
                severity={buttonSeverity}
                data-testid={`${testId}-ack`}
                onClick={onAcknowledge}
              >
                {acknowledgeLabel ?? messages.confirm}
              </Button>
            </div>
          </div>
        </BaseAlertDialog.Popup>
      </BaseAlertDialog.Portal>
    </BaseAlertDialog.Root>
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
