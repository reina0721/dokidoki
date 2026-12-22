import { AlertDialog as BaseAlertDialog } from '@base-ui/react/alert-dialog'
import { AlertTriangle, Info, Trash2 } from 'lucide-react'
import { useRef, type ReactNode } from 'react'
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

/**
 * KIRAKIRA `Alert.vue`-inspired high-safety AlertDialog:
 * - Blocks accidental backdrop-click dismissal (wraps `@base-ui/react/alert-dialog`).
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

  return (
    <BaseAlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseAlertDialog.Portal>
        <BaseAlertDialog.Backdrop className="dkf-overlay-backdrop" />
        <BaseAlertDialog.Popup
          initialFocus={cancelRef}
          data-testid={testId}
          className="dkf-acrylic dkf-acrylic--modal dkf-acrylic--radius-lg dkf-dialog-popup dkf-dialog-popup--sm"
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
                style={{
                  margin: '6px 0 0',
                  fontSize: '13.5px',
                  lineHeight: 1.55,
                  color: 'var(--dkf-text-2)',
                }}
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
