import {
  useEffect,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type Ref,
} from 'react'
import { attachRipple } from '../../motion/ripple.ts'
import { resolveTestId, type ControlSize } from '../control-contract.ts'

export interface SoftIconButtonProps extends Omit<ComponentPropsWithRef<'button'>, 'ref'> {
  readonly ref?: Ref<HTMLButtonElement>
  readonly label: string
  readonly size?: ControlSize
  readonly severity?: 'default' | 'danger'
  readonly active?: boolean
  readonly onTinted?: boolean
  readonly dockIndicator?: 'left' | 'bottom'
  readonly badgeDot?: boolean
  readonly badgeCount?: number
  readonly testId?: string
  readonly children: ReactNode
}

function assignRef<T>(ref: Ref<T> | undefined, value: T | null): void {
  if (!ref) return
  if (typeof ref === 'function') ref(value)
  else (ref as { current: T | null }).current = value
}

/**
 * KIRAKIRA-inspired circular soft icon button with centered feathered ripple,
 * nested card click isolation, unread badge/dot slot, and optional Dock 3px capsule indicator.
 */
export function SoftIconButton({
  ref: externalRef,
  label,
  size = 'md',
  severity = 'default',
  active = false,
  onTinted = false,
  dockIndicator,
  badgeDot = false,
  badgeCount,
  testId,
  disabled,
  type = 'button',
  className,
  children,
  ...rest
}: SoftIconButtonProps) {
  const localRef = useRef<HTMLButtonElement | null>(null)
  const resolvedTestId = resolveTestId(testId, rest as Record<string, unknown>)

  useEffect(() => {
    if (!localRef.current) return
    return attachRipple(localRef.current, {
      disabled: Boolean(disabled),
      centered: true,
      tone: onTinted ? 'on-accent' : active ? 'tinted' : 'neutral',
    })
  }, [disabled, active, onTinted])

  const showCount = typeof badgeCount === 'number' && badgeCount > 0

  return (
    <button
      {...rest}
      ref={node => {
        localRef.current = node
        assignRef(externalRef, node)
      }}
      type={type}
      disabled={disabled}
      aria-label={label}
      data-testid={resolvedTestId}
      data-dkf-nested-action="true"
      data-active={active ? 'true' : undefined}
      data-on-tinted={onTinted ? 'true' : undefined}
      className={[
        'dkf-soft-icon-btn',
        size === 'sm' ? 'dkf-soft-icon-btn--sm' : size === 'lg' ? 'dkf-soft-icon-btn--lg' : null,
        severity === 'danger' ? 'dkf-soft-icon-btn--danger' : null,
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      {dockIndicator ? (
        <span
          aria-hidden="true"
          className={`dkf-dock-indicator dkf-dock-indicator--${dockIndicator}`}
        />
      ) : null}
      <span className="dkf-soft-icon-btn__glyph">{children}</span>
      {showCount ? (
        <span aria-hidden="true" className="dkf-soft-icon-btn__badge dkf-tabular">
          {badgeCount > 99 ? '99+' : badgeCount}
        </span>
      ) : badgeDot ? (
        <span aria-hidden="true" className="dkf-soft-icon-btn__dot" />
      ) : null}
    </button>
  )
}
