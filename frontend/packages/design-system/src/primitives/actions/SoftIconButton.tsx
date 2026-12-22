import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  type ComponentPropsWithoutRef,
  type ReactNode,
} from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface SoftIconButtonProps extends ComponentPropsWithoutRef<'button'> {
  readonly label: string
  readonly size?: 'sm' | 'md' | 'lg'
  readonly severity?: 'default' | 'danger'
  readonly active?: boolean
  readonly onTinted?: boolean
  readonly dockIndicator?: 'left' | 'bottom'
  readonly badgeDot?: boolean
  readonly badgeCount?: number
  readonly children: ReactNode
}

/**
 * KIRAKIRA-inspired circular soft icon button with centered feathered ripple,
 * nested card click isolation, unread badge/dot slot, and optional Dock 3px capsule indicator.
 */
export const SoftIconButton = forwardRef<HTMLButtonElement, SoftIconButtonProps>(function SoftIconButton(
  {
    label,
    size = 'md',
    severity = 'default',
    active = false,
    onTinted = false,
    dockIndicator,
    badgeDot = false,
    badgeCount,
    disabled,
    type = 'button',
    className,
    children,
    ...rest
  },
  forwardedRef,
) {
  const localRef = useRef<HTMLButtonElement>(null)
  useImperativeHandle(forwardedRef, () => localRef.current as HTMLButtonElement)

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
      ref={localRef}
      type={type}
      disabled={disabled}
      aria-label={label}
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
      {...rest}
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
})
