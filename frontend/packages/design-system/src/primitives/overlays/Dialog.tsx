import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl'

export interface DialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly size?: DialogSize
  readonly compact?: boolean
  readonly footer?: ReactNode
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Modal Dialog with non-swallowing exit backdrop,
 * supporting `sm | md | lg | xl` widths and an optional action footer slot.
 */
export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  closeLabel = 'Close',
  size,
  compact = false,
  footer,
  testId,
  children,
}: DialogProps) {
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
          <div
            style={{
              display: 'flex',
              alignItems: 'flex-start',
              justifyContent: 'space-between',
              gap: '16px',
              marginBottom: '16px',
            }}
          >
            <div>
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
                <SoftIconButton size="sm" label={closeLabel}>
                  <X size={17} />
                </SoftIconButton>
              }
            />
          </div>
          <div>{children}</div>
          {footer ? (
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '10px', marginTop: '20px' }}>
              {footer}
            </div>
          ) : null}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}
