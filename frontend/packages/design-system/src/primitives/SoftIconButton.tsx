import { forwardRef, useEffect, useImperativeHandle, useRef, type ComponentPropsWithoutRef, type ReactNode } from 'react'
import { attachRipple } from '../motion/ripple.ts'

export interface SoftIconButtonProps extends ComponentPropsWithoutRef<'button'> {
  readonly label: string
  readonly size?: 'sm' | 'md'
  readonly active?: boolean
  readonly onTinted?: boolean
  readonly dockIndicator?: 'left' | 'bottom'
  readonly children: ReactNode
}

/**
 * KIRAKIRA-inspired circular soft icon button with centered feathered ripple,
 * nested card click isolation, and optional active Dock 3px capsule indicator.
 */
export const SoftIconButton = forwardRef<HTMLButtonElement, SoftIconButtonProps>(function SoftIconButton(
  {
    label,
    size = 'md',
    active = false,
    onTinted = false,
    dockIndicator,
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

  return (
    <button
      ref={localRef}
      type={type}
      disabled={disabled}
      aria-label={label}
      title={label}
      data-dkf-nested-action="true"
      data-active={active ? 'true' : undefined}
      data-on-tinted={onTinted ? 'true' : undefined}
      className={[
        'dkf-soft-icon-btn',
        size === 'sm' ? 'dkf-soft-icon-btn--sm' : null,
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
    </button>
  )
})
