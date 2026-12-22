import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import { useDesignSystemMessages } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl'

export interface DialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly size?: DialogSize
  readonly compact?: boolean
  readonly noBodyPadding?: boolean
  readonly footer?: ReactNode
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Modal Dialog with non-swallowing exit backdrop,
 * fixed header/footer chrome, and internal `ScrollArea` body scrolling.
 */
export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  closeLabel,
  size,
  compact = false,
  noBodyPadding = false,
  footer,
  testId,
  children,
}: DialogProps) {
  const messages = useDesignSystemMessages()
  const resolvedSize: DialogSize = size ?? (compact ? 'sm' : 'md')
  const sizeClass =
    resolvedSize === 'sm'
      ? 'dkf-dialog-popup--sm'
      : resolvedSize === 'lg'
        ? 'dkf-dialog-popup--lg'
        : resolvedSize === 'xl'
          ? 'dkf-dialog-popup--xl'
          : null

  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className="dkf-overlay-backdrop" />
        <BaseDialog.Popup
          data-testid={testId}
          className={[
            'dkf-acrylic',
            'dkf-acrylic--modal',
            'dkf-acrylic--radius-lg',
            'dkf-dialog-popup',
            compact ? 'dkf-dialog-popup--compact' : null,
            sizeClass,
          ]
            .filter(Boolean)
            .join(' ')}
          style={{
            transition:
              'opacity 210ms var(--dkf-ease-out-max), transform 230ms var(--dkf-ease-out-damped)',
          }}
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
                <SoftIconButton size="sm" label={closeLabel ?? messages.close}>
                  <X size={17} />
                </SoftIconButton>
              }
            />
          </div>

          <ScrollArea className="dkf-dialog-popup__body">
            <div style={noBodyPadding ? undefined : { paddingRight: '2px' }}>{children}</div>
          </ScrollArea>

          {footer ? <div className="dkf-dialog-popup__footer">{footer}</div> : null}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}
