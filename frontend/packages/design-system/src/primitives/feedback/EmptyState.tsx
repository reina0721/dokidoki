import { AlertTriangle, Inbox, Lock, RefreshCw, Search } from 'lucide-react'
import type { ReactNode } from 'react'
import { Button } from '../actions/Button.tsx'
import { ShadingIcon } from '../display/ShadingIcon.tsx'

export type EmptyStateVariant = 'empty' | 'search' | 'auth'

export interface EmptyStateProps {
  readonly variant?: EmptyStateVariant
  readonly icon?: ReactNode
  readonly title: string
  readonly description?: ReactNode
  readonly action?: ReactNode
  readonly testId?: string
}

/**
 * KIRAKIRA `ContentUnavailable.vue`-inspired borderless EmptyState distinguishing
 * initial empty guidance, zero-match filter results, and sign-in-required placeholders.
 */
export function EmptyState({
  variant = 'empty',
  icon,
  title,
  description,
  action,
  testId = 'empty-state',
}: EmptyStateProps) {
  const defaultIcon =
    variant === 'search' ? (
      <Search size={24} />
    ) : variant === 'auth' ? (
      <Lock size={24} />
    ) : (
      <Inbox size={24} />
    )

  return (
    <div data-testid={testId} className="dkf-empty-state">
      <ShadingIcon
        preset={variant === 'search' ? 'compass' : variant === 'auth' ? 'settings' : 'sparkles'}
        position="bottom-right"
        size={112}
        motion="static"
      />
      <div aria-hidden="true" className="dkf-empty-state__icon">
        {icon ?? defaultIcon}
      </div>
      <div style={{ fontSize: '15.5px', fontWeight: 750, color: 'var(--dkf-text-1)' }}>
        {title}
      </div>
      {description ? (
        <div style={{ maxWidth: '380px', fontSize: '13px', lineHeight: 1.55, color: 'var(--dkf-text-2)' }}>
          {description}
        </div>
      ) : null}
      {action ? <div style={{ marginTop: '6px' }}>{action}</div> : null}
    </div>
  )
}

export interface ErrorStateProps {
  readonly title: string
  readonly description?: ReactNode
  readonly retryLabel?: string
  readonly onRetry?: () => Promise<unknown> | void
  readonly testId?: string
}

/**
 * Friendly in-place ErrorState card (zero raw stack traces) with width-locked async retry button.
 */
export function ErrorState({
  title,
  description,
  retryLabel = 'Retry',
  onRetry,
  testId = 'error-state',
}: ErrorStateProps) {
  return (
    <div role="alert" data-testid={testId} className="dkf-empty-state dkf-empty-state--error">
      <ShadingIcon preset="flame" position="bottom-right" size={112} motion="static" />
      <div aria-hidden="true" className="dkf-empty-state__icon">
        <AlertTriangle size={24} />
      </div>
      <div style={{ fontSize: '15.5px', fontWeight: 750, color: 'var(--dkf-text-1)' }}>
        {title}
      </div>
      {description ? (
        <div style={{ maxWidth: '380px', fontSize: '13px', lineHeight: 1.55, color: 'var(--dkf-text-2)' }}>
          {description}
        </div>
      ) : null}
      {onRetry ? (
        <div style={{ marginTop: '6px' }}>
          <Button
            variant="secondary"
            severity="danger"
            leadingIcon={<RefreshCw size={15} />}
            data-testid={`${testId}-retry`}
            onAsyncClick={async () => {
              await onRetry()
            }}
          >
            {retryLabel}
          </Button>
        </div>
      ) : null}
    </div>
  )
}
