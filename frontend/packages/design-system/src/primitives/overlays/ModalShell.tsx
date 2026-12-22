import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog'
import { AlertTriangle, Check, Info, Trash2, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { useVisualViewportOffset } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

export type BlockingModalSeverity = 'info' | 'success' | 'warning' | 'danger'

/**
 * Shared center-top pendulum swing state machine consumed by `Dialog`, `AlertDialog`, and `AlertModal`.
 * Alternates `'odd' | 'even'` keyframe aliases so rapid backdrop clicks re-trigger smoothly with zero reflow.
 */
export function usePendulumSwing(open: boolean) {
  const [swingCount, setSwingCount] = useState(0)
  const [isSwinging, setIsSwinging] = useState(false)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (!open) {
      setSwingCount(0)
      setIsSwinging(false)
      if (timerRef.current) {
        clearTimeout(timerRef.current)
        timerRef.current = null
      }
    }
  }, [open])

  useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current)
    }
  }, [])

  const triggerSwing = useCallback(() => {
    setSwingCount(c => c + 1)
    setIsSwinging(true)
    if (timerRef.current) clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => {
      setIsSwinging(false)
      timerRef.current = null
    }, 520)
  }, [])

  const swingParity = swingCount > 0 ? (swingCount % 2 === 1 ? 'odd' : 'even') : undefined

  return {
    swingCount,
    isSwinging,
    swingParity,
    triggerSwing,
  }
}

export interface BlockingAlertShellProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly variant: 'alert' | 'confirm'
  readonly severity: BlockingModalSeverity
  readonly title: string
  readonly description: ReactNode
  readonly initialFocusRef?: RefObject<HTMLButtonElement | null>
  readonly footerStart?: ReactNode
  readonly footerEnd: ReactNode
  readonly testId: string
}

/**
 * Unified visual shell for both `AlertModal` (blocking notice) and `AlertDialog` (destructive confirm):
 * - Single shared two-tone surface, circular semantic badge, grayscale focus backdrop (`--dkf-z-alert-backdrop`),
 *   top-pivoted pendulum outside-click wobble, and mandatory internal `ScrollArea` body so action buttons
 *   remain 100% reachable even on 390px landscape phones or long recovery-code notices.
 */
export function BlockingAlertShell({
  open,
  onOpenChange,
  variant,
  severity,
  title,
  description,
  initialFocusRef,
  footerStart,
  footerEnd,
  testId,
}: BlockingAlertShellProps) {
  const { swingCount, isSwinging, swingParity, triggerSwing } = usePendulumSwing(open)
  useVisualViewportOffset(open)

  const iconNode =
    severity === 'success' ? (
      <Check size={24} strokeWidth={2.8} />
    ) : severity === 'warning' ? (
      <AlertTriangle size={23} strokeWidth={2.4} />
    ) : severity === 'danger' ? (
      variant === 'confirm' ? (
        <Trash2 size={21} strokeWidth={2.3} />
      ) : (
        <X size={24} strokeWidth={2.8} />
      )
    ) : (
      <Info size={24} strokeWidth={2.5} />
    )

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
          initialFocus={initialFocusRef}
          data-testid={testId}
          data-severity={severity}
          data-swinging={isSwinging ? 'true' : undefined}
          data-swing-count={String(swingCount)}
          data-swing-parity={swingParity}
          className={[
            'dkf-acrylic',
            'dkf-acrylic--modal',
            'dkf-acrylic--radius-lg',
            'dkf-alert-modal',
            variant === 'confirm' ? 'dkf-alert-modal--confirm' : null,
          ]
            .filter(Boolean)
            .join(' ')}
        >
          <ScrollArea className="dkf-alert-modal__scroll" viewportTestId={`${testId}-scroll-viewport`}>
            <div className="dkf-alert-modal__body">
              <span
                aria-hidden="true"
                className={`dkf-alert-modal__icon dkf-alert-modal__icon--${severity}`}
              >
                {iconNode}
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
          </ScrollArea>

          <div className="dkf-alert-modal__footer">
            <div className="dkf-alert-modal__footer-start">{footerStart}</div>
            <div className="dkf-alert-modal__footer-end">{footerEnd}</div>
          </div>
        </BaseAlertDialog.Popup>
      </BaseAlertDialog.Portal>
    </BaseAlertDialog.Root>
  )
}
