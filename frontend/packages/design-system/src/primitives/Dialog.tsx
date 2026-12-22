import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { SoftIconButton } from './SoftIconButton.tsx'

export interface DialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly title: string
  readonly description?: string
  readonly closeLabel?: string
  readonly compact?: boolean
  readonly children: ReactNode
}

/**
 * Borderless Tier 2 specular acrylic Modal Dialog with non-swallowing exit backdrop.
 */
export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  closeLabel = 'Close',
  compact = false,
  children,
}: DialogProps) {
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className="dkf-overlay-backdrop" />
        <BaseDialog.Popup
          className={[
            'dkf-acrylic',
            'dkf-acrylic--modal',
            'dkf-acrylic--radius-lg',
            'dkf-dialog-popup',
            compact ? 'dkf-dialog-popup--compact' : null,
          ]
            .filter(Boolean)
            .join(' ')}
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
          {children}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}
