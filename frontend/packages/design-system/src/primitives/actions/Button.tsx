import { Loader2 } from 'lucide-react'
import {
  useRef,
  useState,
  type ComponentPropsWithRef,
  type MouseEvent,
  type ReactNode,
  type Ref,
} from 'react'
import { useSpinDelay } from '../../motion/async-timing.ts'
import { fireConfetti } from '../../motion/confetti.ts'
import { rippleProps, type RippleTone } from '../../motion/ripple.ts'
import {
  renderDesignSystemLink,
  resolveTestId,
  useDesignSystemLinkRenderer,
  type ControlSize,
} from '../control-contract.ts'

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
  readonly decorativeEmblems?: boolean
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

function resolveButtonRippleTone(
  cssVariant: 'filled' | 'tonal' | 'ghost',
  severity: ButtonSeverity,
): RippleTone {
  if (cssVariant === 'filled') return 'on-accent'
  if (severity === 'success') return 'success'
  if (severity === 'warning') return 'warning'
  if (severity === 'danger') return 'danger'
  return cssVariant === 'tonal' ? 'tinted' : 'neutral'
}

function assignRef<T>(ref: Ref<T> | undefined, value: T | null): void {
  if (!ref) return
  if (typeof ref === 'function') {
    ref(value)
  } else {
    ;(ref as { current: T | null }).current = value
  }
}

const EMBLEM_SLOTS = [
  { size: 32, left: '2%', delay: '0s' },
  { size: 22, left: '22%', delay: '-1.6s' },
  { size: 42, left: '48%', delay: '-3.2s' },
  { size: 16, left: '64%', delay: '-0.8s' },
  { size: 28, left: '80%', delay: '-2.4s' },
] as const

function SeverityEmblemLayer({ severity }: { readonly severity: 'warning' | 'danger' }) {
  return (
    <span aria-hidden="true" className="dkf-btn__decoration">
      {EMBLEM_SLOTS.map((slot, idx) => (
        <span
          key={idx}
          className="dkf-btn__emblem"
          style={{
            width: `${slot.size}px`,
            height: `${slot.size}px`,
            left: slot.left,
            animationDelay: slot.delay,
          }}
        >
          <svg
            width={slot.size}
            height={slot.size}
            viewBox="0 0 24 24"
            fill="none"
            className="dkf-btn__emblem-svg"
          >
            {severity === 'danger' ? (
              <path
                d="M6.5 6.5L17.5 17.5M17.5 6.5L6.5 17.5"
                stroke="currentColor"
                strokeWidth="3.2"
                strokeLinecap="round"
              />
            ) : (
              <g fill="currentColor">
                <rect x="10.4" y="4.2" width="3.2" height="10.8" rx="1.6" />
                <circle cx="12" cy="18.6" r="1.9" />
              </g>
            )}
          </svg>
        </span>
      ))}
    </span>
  )
}

/**
 * Borderless, stable-corner tactile button with unified `primary | secondary | tertiary` vocabulary:
 * - Powered by O(1) document-delegated OKLab water ripples on both `<button>` and SPA-bridged `href` links.
 * - Constant warm corner radius (`32 / 38 / 44px` height grid or geometric capsule).
 * - Primary `warning` & `danger` buttons render KIRAKIRA's 5 floating translucent vector emblems.
 * - Preserves exact label box width (`0px` shift) during async loading with automatic re-entry lock.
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
  decorativeEmblems = true,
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
  const linkRenderer = useDesignSystemLinkRenderer()
  const hostRef = useRef<HTMLButtonElement | HTMLAnchorElement | null>(null)
  const [asyncPending, setAsyncPending] = useState(false)
  const asyncSpinnerVisible = useSpinDelay(asyncPending, { delayMs: 120, minDwellMs: 260 })
  const isBusy = loading || asyncPending
  const showSpinner = loading || asyncSpinnerVisible
  const isDisabled = Boolean(disabled || isBusy)
  const cssVariant = variantCssSuffix(variant)
  const resolvedTestId = resolveTestId(testId, rest as Record<string, unknown>)
  const showSeverityEmblems =
    decorativeEmblems &&
    cssVariant === 'filled' &&
    (severity === 'warning' || severity === 'danger')

  const rippleAttrs = rippleProps({
    disabled: isDisabled,
    tone: resolveButtonRippleTone(cssVariant, severity),
  })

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
    const linkChildren = (
      <>
        {showSeverityEmblems ? <SeverityEmblemLayer severity={severity} /> : null}
        <span className="dkf-btn__label">
          {leadingIcon}
          {children}
          {trailingIcon}
        </span>
      </>
    )

    if (isDisabled) {
      return (
        <a
          ref={setHostNode}
          aria-disabled={true}
          tabIndex={-1}
          data-testid={resolvedTestId}
          className={classes}
          style={{ opacity: 0.56, pointerEvents: 'none', ...rest.style }}
          onClick={e => e.preventDefault()}
        >
          {linkChildren}
        </a>
      )
    }

    return renderDesignSystemLink(linkRenderer, {
      ...rippleAttrs,
      ref: setHostNode,
      href,
      target,
      rel,
      tabIndex: rest.tabIndex,
      'data-testid': resolvedTestId,
      className: classes,
      style: rest.style,
      onClick: e => {
        triggerConfetti()
        onClick?.(e as unknown as MouseEvent<HTMLButtonElement>)
      },
      children: linkChildren,
    })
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
      {...rippleAttrs}
      ref={setHostNode}
      type={type}
      disabled={isDisabled}
      aria-busy={isBusy || undefined}
      data-testid={resolvedTestId}
      className={classes}
      onClick={handleClick}
    >
      {showSeverityEmblems ? <SeverityEmblemLayer severity={severity} /> : null}
      <span className={['dkf-btn__label', showSpinner ? 'dkf-btn__label--hidden' : null].filter(Boolean).join(' ')}>
        {leadingIcon}
        {children}
        {trailingIcon}
      </span>
      {showSpinner ? (
        <>
          <span className="dkf-btn__spinner" aria-hidden="true">
            <Loader2 size={16} style={{ animation: 'dkf-spin 0.75s linear infinite' }} />
          </span>
          <span className="dkf-btn__loading-bar" aria-hidden="true">
            <span className="dkf-progress-bar__wave dkf-progress-bar__wave--1" />
            <span className="dkf-progress-bar__wave dkf-progress-bar__wave--2" />
          </span>
        </>
      ) : null}
    </button>
  )
}
