import { Check, Sparkles, X } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface TagProps {
  readonly checked?: boolean
  readonly onCheckedChange?: (next: boolean) => void
  readonly original?: boolean
  readonly removable?: boolean
  readonly removeLabel?: string
  readonly onRemove?: () => void
  readonly href?: string
  readonly disabled?: boolean
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * KIRAKIRA `Tag.vue`-inspired borderless capsule Tag:
 * - Smoothly reveals a leading checkmark and vivid accent fill when `checked`.
 * - Supports `original` canonical language star badge and removable `×` button.
 */
export function Tag({
  checked = false,
  onCheckedChange,
  original = false,
  removable = false,
  removeLabel = 'Remove tag',
  onRemove,
  href,
  disabled = false,
  testId,
  children,
}: TagProps) {
  const ref = useRef<HTMLElement>(null)
  const interactive = Boolean(onCheckedChange || href) && !disabled

  useEffect(() => {
    if (!interactive || !ref.current) return
    return attachRipple(ref.current, {
      disabled,
      tone: checked ? 'on-accent' : 'tinted',
    })
  }, [checked, disabled, interactive])

  const content = (
    <>
      {checked ? <Check size={13} strokeWidth={2.8} aria-hidden="true" /> : null}
      <span>{children}</span>
      {original ? <Sparkles size={11} aria-hidden="true" style={{ opacity: 0.85 }} /> : null}
      {removable && onRemove ? (
        <button
          type="button"
          aria-label={removeLabel}
          disabled={disabled}
          className="dkf-tag__remove"
          onClick={e => {
            e.stopPropagation()
            if (!disabled) onRemove()
          }}
        >
          <X size={11} strokeWidth={2.6} />
        </button>
      ) : null}
    </>
  )

  if (href) {
    return (
      <a
        ref={ref as React.RefObject<HTMLAnchorElement>}
        href={href}
        data-interactive="true"
        data-checked={checked ? 'true' : undefined}
        data-testid={testId}
        className="dkf-tag"
      >
        {content}
      </a>
    )
  }

  if (onCheckedChange) {
    return (
      <button
        ref={ref as React.RefObject<HTMLButtonElement>}
        type="button"
        disabled={disabled}
        aria-pressed={checked}
        data-interactive="true"
        data-checked={checked ? 'true' : 'false'}
        data-testid={testId}
        className="dkf-tag"
        style={disabled ? { opacity: 0.48, cursor: 'not-allowed' } : undefined}
        onClick={() => {
          if (!disabled) onCheckedChange(!checked)
        }}
      >
        {content}
      </button>
    )
  }

  return (
    <span
      data-checked={checked ? 'true' : undefined}
      data-testid={testId}
      className="dkf-tag"
      style={disabled ? { opacity: 0.48 } : undefined}
    >
      {content}
    </span>
  )
}
