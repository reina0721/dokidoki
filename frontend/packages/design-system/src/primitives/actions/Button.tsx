import { Loader2 } from 'lucide-react'
import {
  useEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type MouseEvent,
  type ReactNode,
  type Ref,
} from 'react'
import { fireConfetti } from '../../motion/confetti.ts'
import { attachRipple } from '../../motion/ripple.ts'
import { resolveTestId, type ControlSize } from '../control-contract.ts'

export type ButtonVariant = 'primary' | 'secondary' | 'tertiary'
export type ButtonSeverity = 'default' | 'success' | 'warning' | 'danger'

export interface ButtonProps extends Omit<ComponentPropsWithRef<'button'>, 'ref'> {
  readonly ref?: Ref<HTMLButtonElement | HTMLAnchorElement>
  readonly variant?: ButtonVariant
  readonly severity?: ButtonSeverity
  readonly shape?: 'rounded' | 'capsule'
  readonly size?: ControlSize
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

function variantCssSuffix(variant: ButtonVariant): 'filled' | 'tonal' | 'ghost' {
  if (variant === 'primary') return 'filled'
  if (variant === 'secondary') return 'tonal'
  return 'ghost'
}

function assignRef<T>(ref: Ref<T> | undefined, value: T | null): void {
  if (!ref) return
  if (typeof ref === 'function') {
    ref(value)
  } else {
    ;(ref as { current: T | null }).current = value
  }
}

/**
 * Borderless, stable-corner tactile button with unified `primary | secondary | tertiary` vocabulary:
 * - Constant warm corner radius (`32 / 38 / 44px` height grid or geometric capsule — never collapses to square).
 * - Supports `primary` / `secondary` / `tertiary` × `default / success / warning / danger`.
 * - Preserves exact label box width (`0px` shift) during async loading with automatic re-entry lock.
 * - Attaches feathered water ripples and native React 19 `ref` consistently on both `<button>` and `<a href>`.
 */
export function Button({
  ref: externalRef,
  variant = 'secondary',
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
}: ButtonProps) {
  const hostRef = useRef<HTMLButtonElement | HTMLAnchorElement | null>(null)
  const [asyncPending, setAsyncPending] = useState(false)
  const isBusy = loading || asyncPending
  const isDisabled = Boolean(disabled || isBusy)
  const cssVariant = variantCssSuffix(variant)
  const resolvedTestId = resolveTestId(testId, rest as Record<string, unknown>)

  useEffect(() => {
    if (!hostRef.current) return
    return attachRipple(hostRef.current, {
      disabled: isDisabled,
      tone:
        cssVariant === 'filled'
          ? 'on-accent'
          : cssVariant === 'tonal'
            ? 'tinted'
            : 'neutral',
    })
  }, [cssVariant, isDisabled, href])

  const setHostNode = (node: HTMLButtonElement | HTMLAnchorElement | null) => {
    hostRef.current = node
    assignRef(externalRef, node)
  }

  const classes = [
    'dkf-btn',
    `dkf-btn--${cssVariant}`,
    severity !== 'default' ? `dkf-btn--sev-${severity}` : null,
    shape === 'capsule' ? 'dkf-btn--capsule' : null,
    size === 'sm' ? 'dkf-btn--sm' : size === 'lg' ? 'dkf-btn--lg' : null,
    className,
  ]
    .filter(Boolean)
    .join(' ')

  const triggerConfetti = () => {
    if (!confetti || !hostRef.current) return
    const rect = hostRef.current.getBoundingClientRect()
    fireConfetti({
      originX: rect.left + rect.width / 2,
      originY: rect.top + rect.height / 2,
    })
  }

  if (href) {
    return (
      <a
        ref={setHostNode}
        href={isDisabled ? undefined : href}
        target={target}
        rel={rel}
        aria-disabled={isDisabled || undefined}
        tabIndex={isDisabled ? -1 : rest.tabIndex}
        data-testid={resolvedTestId}
        className={classes}
        style={isDisabled ? { opacity: 0.56, pointerEvents: 'none', ...rest.style } : rest.style}
        onClick={e => {
          if (isDisabled) {
            e.preventDefault()
            return
          }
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
      {...rest}
      ref={setHostNode}
      type={type}
      disabled={isDisabled}
      aria-busy={isBusy || undefined}
      data-testid={resolvedTestId}
      className={classes}
      onClick={handleClick}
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
}
