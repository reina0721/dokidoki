import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog'
import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { AlertTriangle, Check, Info, Trash2, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { useVisualViewportOffset } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

export type BlockingModalSeverity = 'info' | 'success' | 'warning' | 'danger'

/**
 * Shared zero-reflow dual-parity pulse state machine powering both center-top pendulum swing
 * (`Dialog`, `AlertDialog`, blocking `AlertModal`) and directional axial rubber-band nudges (`Drawer`).
 * Alternates `'odd' | 'even'` keyframe aliases so rapid blocked attempts re-trigger cleanly.
 */
function useDualParityFeedback(open: boolean, activeWindowMs: number) {
  const [count, setCount] = useState(0)
  const [isActive, setIsActive] = useState(false)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (!open) {
      setCount(0)
      setIsActive(false)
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

  const trigger = useCallback(() => {
    setCount(c => c + 1)
    setIsActive(true)
    if (timerRef.current) clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => {
      setIsActive(false)
      timerRef.current = null
    }, activeWindowMs)
  }, [activeWindowMs])

  const parity = count > 0 ? (count % 2 === 1 ? 'odd' : 'even') : undefined

  return { count, isActive, parity, trigger }
}

/**
 * Shared center-top pendulum swing state machine consumed by `Dialog`, `AlertDialog`, and `AlertModal`.
 */
export function usePendulumSwing(open: boolean) {
  const { count, isActive, parity, trigger } = useDualParityFeedback(open, 520)
  return {
    swingCount: count,
    isSwinging: isActive,
    swingParity: parity,
    triggerSwing: trigger,
  }
}

/**
 * Shared directional axial rubber-band nudge state machine consumed by guarded `Drawer` surfaces.
 */
export function useAxialNudge(open: boolean) {
  const { count, isActive, parity, trigger } = useDualParityFeedback(open, 220)
  return {
    nudgeCount: count,
    isNudging: isActive,
    nudgeParity: parity,
    triggerNudge: trigger,
  }
}

function shallowEqualRecord<T extends Record<string, unknown>>(a: T, b: T): boolean {
  const keys = Object.keys(a) as Array<keyof T>
  if (keys.length !== Object.keys(b).length) return false
  for (const key of keys) {
    if (!Object.is(a[key], b[key])) return false
  }
  return true
}

/**
 * Retains the last open presentation snapshot while an overlay plays its `[data-ending-style]`
 * exit transition (`open === false`), preventing template fallback flashes or root swaps mid-exit.
 * Invoke `clearRetained()` from `onOpenChangeComplete(false)` to release memory once unmounted.
 */
export function useRetainedOverlayValue<T extends Record<string, unknown>>(
  open: boolean,
  live: T,
): { readonly value: T; readonly clearRetained: () => void } {
  const [retained, setRetained] = useState<T | null>(() => (open ? live : null))

  if (open && (!retained || !shallowEqualRecord(retained, live))) {
    setRetained(live)
  }

  const clearRetained = useCallback(() => {
    setRetained(null)
  }, [])

  return {
    value: open ? live : (retained ?? live),
    clearRetained,
  }
}

export interface BlockingAlertShellProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly onOpenChangeComplete?: (open: boolean) => void
  readonly variant: 'alert' | 'confirm'
  readonly severity: BlockingModalSeverity
  readonly dismissible?: boolean
  readonly title: string
  readonly description: ReactNode
  readonly initialFocusRef?: RefObject<HTMLButtonElement | null>
  readonly footerStart?: ReactNode
  readonly footerEnd: ReactNode
  readonly testId: string
}

/**
 * Unified visual shell for both `AlertModal` (soft-dismissible notice or mandatory blocking alert)
 * and `AlertDialog` (destructive confirmation):
 * - Risk-tiered dismissal: `dismissible={true}` renders a clear non-grayscale backdrop with soft
 *   outside-click & Escape dismissal (plus an emerald air halo on `success`); `dismissible={false}`
 *   renders a focused grayscale veil with center-top pendulum swing on outside clicks (and on Escape
 *   for single-button mandatory notices, while `confirm` resolves Escape safely to Cancel).
 * - Mandatory internal Flex-aware `ScrollArea` body keeps footer actions reachable on short screens.
 */
export function BlockingAlertShell({
  open,
  onOpenChange,
  onOpenChangeComplete,
  variant,
  severity,
  dismissible = false,
  title,
  description,
  initialFocusRef,
  footerStart,
  footerEnd,
  testId,
}: BlockingAlertShellProps) {
  const { value: frozenShell, clearRetained: clearFrozenShell } = useRetainedOverlayValue(open, {
    dismissible,
    severity,
  })
  const activeDismissible = frozenShell.dismissible
  const activeSeverity = frozenShell.severity

  const { swingCount, isSwinging, swingParity, triggerSwing } = usePendulumSwing(open)
  useVisualViewportOffset(open)

  const handleOpenChangeComplete = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) {
        clearFrozenShell()
      }
      onOpenChangeComplete?.(nextOpen)
    },
    [clearFrozenShell, onOpenChangeComplete],
  )

  const iconNode =
    activeSeverity === 'success' ? (
      <Check size={24} strokeWidth={2.8} />
    ) : activeSeverity === 'warning' ? (
      <AlertTriangle size={23} strokeWidth={2.4} />
    ) : activeSeverity === 'danger' ? (
      variant === 'confirm' ? (
        <Trash2 size={21} strokeWidth={2.3} />
      ) : (
        <X size={24} strokeWidth={2.8} />
      )
    ) : (
      <Info size={24} strokeWidth={2.5} />
    )

  const popupClassName = [
    'dkf-acrylic',
    'dkf-acrylic--modal',
    'dkf-acrylic--radius-lg',
    'dkf-alert-modal',
    variant === 'confirm' ? 'dkf-alert-modal--confirm' : null,
    activeDismissible && activeSeverity === 'success' ? 'dkf-alert-modal--celebrate' : null,
  ]
    .filter(Boolean)
    .join(' ')

  if (activeDismissible) {
    return (
      <BaseDialog.Root
        open={open}
        onOpenChange={nextOpen => onOpenChange(nextOpen)}
        onOpenChangeComplete={handleOpenChangeComplete}
      >
        <BaseDialog.Portal>
          <BaseDialog.Backdrop
            data-testid={`${testId}-backdrop`}
            className="dkf-overlay-backdrop dkf-alert-backdrop--soft"
          />
          <BaseDialog.Popup
            initialFocus={initialFocusRef}
            data-testid={testId}
            data-severity={activeSeverity}
            data-dismissible="true"
            data-swing-count="0"
            className={popupClassName}
          >
            <ScrollArea className="dkf-alert-modal__scroll" viewportTestId={`${testId}-scroll-viewport`}>
              <div className="dkf-alert-modal__body">
                <span
                  aria-hidden="true"
                  className={`dkf-alert-modal__icon dkf-alert-modal__icon--${activeSeverity}`}
                >
                  {iconNode}
                </span>
                <div className="dkf-alert-modal__content">
                  <BaseDialog.Title className="dkf-alert-modal__title">
                    {title}
                  </BaseDialog.Title>
                  <BaseDialog.Description
                    render={<div className="dkf-alert-modal__desc" />}
                  >
                    {description}
                  </BaseDialog.Description>
                </div>
              </div>
            </ScrollArea>

            <div className="dkf-alert-modal__footer">
              <div className="dkf-alert-modal__footer-start">{footerStart}</div>
              <div className="dkf-alert-modal__footer-end">{footerEnd}</div>
            </div>
          </BaseDialog.Popup>
        </BaseDialog.Portal>
      </BaseDialog.Root>
    )
  }

  return (
    <BaseAlertDialog.Root
      open={open}
      onOpenChange={(nextOpen, details) => {
        if (!nextOpen && variant === 'alert' && details.reason === 'escape-key') {
          triggerSwing()
          return
        }
        onOpenChange(nextOpen)
      }}
      onOpenChangeComplete={handleOpenChangeComplete}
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
          initialFocus={initialFocusRef}
          data-testid={testId}
          data-severity={activeSeverity}
          data-dismissible="false"
          data-swinging={isSwinging ? 'true' : undefined}
          data-swing-count={String(swingCount)}
          data-swing-parity={swingParity}
          className={popupClassName}
        >
          <ScrollArea className="dkf-alert-modal__scroll" viewportTestId={`${testId}-scroll-viewport`}>
            <div className="dkf-alert-modal__body">
              <span
                aria-hidden="true"
                className={`dkf-alert-modal__icon dkf-alert-modal__icon--${activeSeverity}`}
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
