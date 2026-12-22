import { Loader2 } from 'lucide-react'
import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type MouseEvent,
  type ReactNode,
} from 'react'
import { fireConfetti } from '../../motion/confetti.ts'
import { attachRipple } from '../../motion/ripple.ts'

export type ButtonVariant = 'primary' | 'secondary' | 'tertiary' | 'filled' | 'tonal' | 'ghost'
export type ButtonSeverity = 'default' | 'success' | 'warning' | 'danger'

export interface ButtonProps extends ComponentPropsWithoutRef<'button'> {
  readonly variant?: ButtonVariant
  readonly severity?: ButtonSeverity
  readonly shape?: 'rounded' | 'capsule'
  readonly size?: 'sm' | 'md' | 'lg'
  readonly leadingIcon?: ReactNode
  readonly trailingIcon?: ReactNode
  readonly loading?: boolean
  readonly confetti?: boolean
  readonly href?: string
  readonly target?: string
  readonly rel?: string
  readonly testId?: string
  readonly onAsyncClick?: (event: MouseEvent<HTMLButtonElement>) => Promise<unknown>
  readonly children: ReactNode
}

function normalizeVariant(variant: ButtonVariant): 'filled' | 'tonal' | 'ghost' {
  if (variant === 'primary' || variant === 'filled') return 'filled'
  if (variant === 'secondary' || variant === 'tonal') return 'tonal'
  return 'ghost'
}

/**
 * Borderless, stable-corner tactile button (KIRAKIRA hierarchy + severities):
 * - Constant warm corner radius (`10px`/`12px` rounded or geometric capsule — never collapses to square).
 * - Supports `primary (filled)` / `secondary (tonal)` / `tertiary (ghost)` × `default / success / warning / danger`.
 * - Preserves exact label box width (`0px` shift) during async loading with automatic re-entry lock.
 * - Optional `confetti` micro-delight burst and native `<a>` link rendering (`href`) for middle-click support.
 */
export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  {
    variant = 'tonal',
    severity = 'default',
    shape = 'rounded',
    size = 'md',
    leadingIcon,
    trailingIcon,
    loading = false,
    confetti = false,
    href,
    target,
    rel,
    testId,
    onAsyncClick,
    onClick,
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
  const [asyncPending, setAsyncPending] = useState(false)
  const isBusy = loading || asyncPending
  const isDisabled = Boolean(disabled || isBusy)
  const resolvedVariant = normalizeVariant(variant)

  useEffect(() => {
    if (!localRef.current) return
    return attachRipple(localRef.current, {
      disabled: isDisabled,
      tone:
        resolvedVariant === 'filled'
          ? 'on-accent'
          : resolvedVariant === 'tonal'
            ? 'tinted'
            : 'neutral',
    })
  }, [isDisabled, resolvedVariant])

  const classes = [
    'dkf-btn',
    `dkf-btn--${resolvedVariant}`,
    severity !== 'default' ? `dkf-btn--sev-${severity}` : null,
    shape === 'capsule' ? 'dkf-btn--capsule' : null,
    size === 'sm' ? 'dkf-btn--sm' : size === 'lg' ? 'dkf-btn--lg' : null,
    className,
  ]
    .filter(Boolean)
    .join(' ')

  const triggerConfetti = () => {
    if (!confetti || !localRef.current) return
    const rect = localRef.current.getBoundingClientRect()
    fireConfetti({
      originX: rect.left + rect.width / 2,
      originY: rect.top + rect.height / 2,
    })
  }

  if (href && !isDisabled) {
    return (
      <a
        href={href}
        target={target}
        rel={rel}
        data-testid={testId}
        className={classes}
        onClick={e => {
          triggerConfetti()
          onClick?.(e as unknown as MouseEvent<HTMLButtonElement>)
        }}
      >
        <span className="dkf-btn__label">
          {leadingIcon}
          {children}
          {trailingIcon}
        </span>
      </a>
    )
  }

  const handleClick = (event: MouseEvent<HTMLButtonElement>) => {
    if (isDisabled) return
    triggerConfetti()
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
      ref={localRef}
      type={type}
      disabled={isDisabled}
      aria-busy={isBusy || undefined}
      data-testid={testId}
      className={classes}
      onClick={handleClick}
      {...rest}
    >
      <span className={['dkf-btn__label', isBusy ? 'dkf-btn__label--hidden' : null].filter(Boolean).join(' ')}>
        {leadingIcon}
        {children}
        {trailingIcon}
      </span>
      {isBusy ? (
        <span className="dkf-btn__spinner" aria-hidden="true">
          <Loader2 size={16} style={{ animation: 'dkf-spin 0.75s linear infinite' }} />
        </span>
      ) : null}
    </button>
  )
})
