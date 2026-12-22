import { Loader2 } from 'lucide-react'
import { useEffect, useRef, useState, type ComponentPropsWithoutRef, type MouseEvent, type ReactNode } from 'react'
import { attachRipple } from '../motion/ripple.ts'

export interface ButtonProps extends ComponentPropsWithoutRef<'button'> {
  readonly variant?: 'filled' | 'tonal' | 'ghost'
  readonly shape?: 'rounded' | 'capsule'
  readonly size?: 'sm' | 'md'
  readonly loading?: boolean
  readonly onAsyncClick?: (event: MouseEvent<HTMLButtonElement>) => Promise<unknown>
  readonly children: ReactNode
}

/**
 * Borderless, stable-corner tactile button:
 * - Constant warm corner radius (`10px` rounded or `19px`/`16px` true capsule — never collapses to square).
 * - Preserves exact label box width during async loading with automatic re-entry lock.
 */
export function Button({
  variant = 'tonal',
  shape = 'rounded',
  size = 'md',
  loading = false,
  onAsyncClick,
  onClick,
  disabled,
  type = 'button',
  className,
  children,
  ...rest
}: ButtonProps) {
  const ref = useRef<HTMLButtonElement>(null)
  const [asyncPending, setAsyncPending] = useState(false)
  const isBusy = loading || asyncPending
  const isDisabled = Boolean(disabled || isBusy)

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, {
      disabled: isDisabled,
      tone: variant === 'filled' ? 'on-accent' : variant === 'tonal' ? 'tinted' : 'neutral',
    })
  }, [isDisabled, variant])

  const handleClick = (event: MouseEvent<HTMLButtonElement>) => {
    if (isDisabled) return
    onClick?.(event)
    if (!event.defaultPrevented && onAsyncClick) {
      setAsyncPending(true)
      void Promise.resolve(onAsyncClick(event)).finally(() => {
        setAsyncPending(false)
      })
    }
  }

  return (
    <button
      ref={ref}
      type={type}
      disabled={isDisabled}
      aria-busy={isBusy || undefined}
      className={[
        'dkf-btn',
        `dkf-btn--${variant}`,
        shape === 'capsule' ? 'dkf-btn--capsule' : null,
        size === 'sm' ? 'dkf-btn--sm' : null,
        className,
      ]
        .filter(Boolean)
        .join(' ')}
      onClick={handleClick}
      {...rest}
    >
      <span className={['dkf-btn__label', isBusy ? 'dkf-btn__label--hidden' : null].filter(Boolean).join(' ')}>
        {children}
      </span>
      {isBusy ? (
        <span className="dkf-btn__spinner" aria-hidden="true">
          <Loader2 size={16} style={{ animation: 'dkf-spin 0.75s linear infinite' }} />
        </span>
      ) : null}
    </button>
  )
}
