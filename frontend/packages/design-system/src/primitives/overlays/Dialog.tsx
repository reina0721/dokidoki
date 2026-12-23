import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { X } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import {
  useDesignSystemMessages,
  useDesignSystemRuntime,
  useVisualViewportOffset,
} from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'
import { AlertDialog } from './AlertDialog.tsx'
import { usePendulumSwing } from './ModalShell.tsx'

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl'

export interface DialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly onOpenChangeComplete?: (open: boolean) => void
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly size?: DialogSize
  readonly compact?: boolean
  readonly dismissible?: boolean
  /**
   * Guards unsaved form edits inside the dialog: blocks accidental backdrop click or Escape
   * dismissal, triggering `onBeforeDismiss` (if provided) or the signature pendulum swing.
   */
  readonly unsavedChanges?: boolean
  readonly onBeforeDismiss?: () => boolean | Promise<boolean>
  readonly noBodyPadding?: boolean
  /**
   * Defaults to `true` (wraps body inside flex-aware `ScrollArea`). Set to `false` when a
   * split-pane workspace (e.g. `SettingsCenterModal`) manages its own pinned nav & right-pane `ScrollArea`.
   */
  readonly scrollBody?: boolean
  readonly footer?: ReactNode
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Modal Dialog with non-swallowing exit backdrop,
 * KIRAKIRA 90° rotating coral-red close button, optional non-dismissible / dirty-form guard swing,
 * mobile soft-keyboard viewport lift, fixed header/footer chrome, and internal `ScrollArea` body.
 */
export function Dialog({
  open,
  onOpenChange,
  onOpenChangeComplete,
  title,
  description,
  closeLabel,
  size,
  compact = false,
  dismissible = true,
  unsavedChanges = false,
  onBeforeDismiss,
  noBodyPadding = false,
  scrollBody = true,
  footer,
  testId,
  children,
}: DialogProps) {
  const messages = useDesignSystemMessages()
  const runtime = useDesignSystemRuntime()
  const resolvedSize: DialogSize = size ?? (compact ? 'sm' : 'md')
  const { swingCount, isSwinging, swingParity, triggerSwing } = usePendulumSwing(open)
  const [discardPromptOpen, setDiscardPromptOpen] = useState(false)
  useVisualViewportOffset(open)

  const blockOutside = !dismissible || unsavedChanges

  const attemptDismiss = (reason?: string) => {
    if (!dismissible && (reason === 'outside-press' || reason === 'escape-key')) {
      triggerSwing()
      return
    }
    if (unsavedChanges) {
      if (onBeforeDismiss) {
        void Promise.resolve(onBeforeDismiss()).then(allowed => {
          if (allowed) {
            onOpenChange(false)
          } else {
            triggerSwing()
          }
        })
        return
      }
      if (reason === 'close-press') {
        if (runtime.confirmDiscardChanges) {
          void runtime
            .confirmDiscardChanges({
              title: messages.discardChangesTitle,
              description: messages.discardChangesDesc,
              confirmLabel: messages.discardChangesConfirm,
              cancelLabel: messages.keepEditing,
            })
            .then(confirmed => {
              if (confirmed) onOpenChange(false)
            })
        } else {
          setDiscardPromptOpen(true)
        }
        return
      }
      triggerSwing()
      return
    }
    onOpenChange(false)
  }

  const sizeClass =
    resolvedSize === 'sm'
      ? 'dkf-dialog-popup--sm'
      : resolvedSize === 'lg'
        ? 'dkf-dialog-popup--lg'
        : resolvedSize === 'xl'
          ? 'dkf-dialog-popup--xl'
          : null

  return (
    <>
      <BaseDialog.Root
        open={open}
        disablePointerDismissal={blockOutside}
        onOpenChange={(nextOpen, details) => {
          if (!nextOpen) {
            attemptDismiss(details.reason)
            return
          }
          onOpenChange(true)
        }}
        onOpenChangeComplete={onOpenChangeComplete}
      >
      <BaseDialog.Portal>
        <BaseDialog.Backdrop
          data-testid={testId ? `${testId}-backdrop` : undefined}
          className={dismissible ? 'dkf-overlay-backdrop' : 'dkf-alert-backdrop'}
          onPointerDown={e => {
            if (blockOutside && e.button === 0) {
              attemptDismiss('outside-press')
            }
          }}
        />
        <BaseDialog.Popup
          data-testid={testId}
          data-unsaved={unsavedChanges ? 'true' : undefined}
          data-swinging={isSwinging ? 'true' : undefined}
          data-swing-count={blockOutside ? String(swingCount) : undefined}
          data-swing-parity={swingParity}
          className={[
            'dkf-acrylic',
            'dkf-acrylic--modal',
            'dkf-acrylic--radius-lg',
            'dkf-dialog-popup',
            blockOutside ? 'dkf-dialog-popup--swingable' : null,
            compact ? 'dkf-dialog-popup--compact' : null,
            sizeClass,
          ]
            .filter(Boolean)
            .join(' ')}
        >
          <div className="dkf-dialog-popup__header">
            <div style={{ minWidth: 0 }}>
              <BaseDialog.Title style={{ margin: 0, fontSize: '18px', fontWeight: 750, letterSpacing: '-0.01em' }}>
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
                <SoftIconButton
                  size="sm"
                  label={closeLabel ?? messages.close}
                  testId={testId ? `${testId}-close` : undefined}
                  className="dkf-dialog-close-btn"
                >
                  <X size={17} />
                </SoftIconButton>
              }
            />
          </div>

          {scrollBody ? (
            <ScrollArea
              bleed={noBodyPadding ? 'none' : 'md'}
              className="dkf-dialog-popup__body"
              viewportTestId={testId ? `${testId}-scroll-viewport` : undefined}
            >
              <div>{children}</div>
            </ScrollArea>
          ) : (
            <div className="dkf-dialog-popup__body--static">{children}</div>
          )}

          {footer ? <div className="dkf-dialog-popup__footer">{footer}</div> : null}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
    {!runtime.confirmDiscardChanges ? (
      <AlertDialog
        open={discardPromptOpen}
        onOpenChange={setDiscardPromptOpen}
        severity="warning"
        title={messages.discardChangesTitle}
        description={messages.discardChangesDesc}
        cancelLabel={messages.keepEditing}
        confirmLabel={messages.discardChangesConfirm}
        testId={testId ? `${testId}-discard-confirm` : 'dialog-discard-confirm'}
        onConfirm={() => {
          setDiscardPromptOpen(false)
          onOpenChange(false)
        }}
      />
    ) : null}
    </>
  )
}
