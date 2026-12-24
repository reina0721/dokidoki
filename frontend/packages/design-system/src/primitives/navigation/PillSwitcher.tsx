import { useRef, type KeyboardEvent, type ReactNode } from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { isElementRtl, type ControlSize } from '../control-contract.ts'

export interface PillSwitcherOption<T extends string = string> {
  readonly id: T
  readonly label: string
  readonly ariaLabel?: string
  readonly icon?: ReactNode
  readonly badge?: string | number
  readonly disabled?: boolean
}

export interface PillSwitcherProps<T extends string = string> {
  readonly options: readonly PillSwitcherOption<T>[]
  readonly value: T
  readonly onValueChange: (next: T) => void
  readonly ariaLabel: string
  readonly size?: Exclude<ControlSize, 'lg'>
  readonly tone?: 'soft' | 'chip'
  readonly wrap?: boolean
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * Lightweight zero-recessed-track capsule switcher (`soft` tinted pill or `chip` elevated micro-card):
 * - Complements `TabBar` (open underline navigation) and `Segmented` (precision recessed slider)
 *   for secondary filters, variant selectors, and compact card-header toggles without heavy track chrome.
 * - Full WAI-ARIA `radiogroup` with RTL-aware arrow keys, zero-CLS bold weight reservation,
 *   and O(1) document-delegated ripples.
 */
export function PillSwitcher<T extends string = string>({
  options,
  value,
  onValueChange,
  ariaLabel,
  size = 'md',
  tone = 'soft',
  wrap = true,
  disabled = false,
  testId,
}: PillSwitcherProps<T>) {
  const railRef = useRef<HTMLDivElement>(null)
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    const enabled = options.filter(opt => !opt.disabled)
    if (enabled.length === 0) return
    const currentIdx = enabled.findIndex(opt => opt.id === value)
    const rtl = isElementRtl(railRef.current)
    const nextArrow = rtl ? 'ArrowLeft' : 'ArrowRight'
    const prevArrow = rtl ? 'ArrowRight' : 'ArrowLeft'

    let target: PillSwitcherOption<T> | undefined
    if (event.key === nextArrow || event.key === 'ArrowDown') {
      event.preventDefault()
      target = enabled[(Math.max(0, currentIdx) + 1) % enabled.length]
    } else if (event.key === prevArrow || event.key === 'ArrowUp') {
      event.preventDefault()
      target = enabled[(Math.max(0, currentIdx) - 1 + enabled.length) % enabled.length]
    } else if (event.key === 'Home') {
      event.preventDefault()
      target = enabled[0]
    } else if (event.key === 'End') {
      event.preventDefault()
      target = enabled[enabled.length - 1]
    }

    if (target) {
      if (target.id !== value) onValueChange(target.id)
      itemRefs.current[target.id]?.focus()
    }
  }

  return (
    <div
      ref={railRef}
      role="radiogroup"
      aria-label={ariaLabel}
      data-testid={testId}
      data-tone={tone}
      className={[
        'dkf-pill-switcher',
        size === 'sm' ? 'dkf-pill-switcher--sm' : null,
        tone === 'chip' ? 'dkf-pill-switcher--chip' : null,
        wrap ? 'dkf-pill-switcher--wrap' : null,
      ]
        .filter(Boolean)
        .join(' ')}
      style={disabled ? { opacity: 0.48, pointerEvents: 'none' } : undefined}
      onKeyDown={handleKeyDown}
    >
      {options.map(option => {
        const checked = option.id === value
        const itemDisabled = disabled || Boolean(option.disabled)
        return (
          <button
            {...rippleProps({
              disabled: itemDisabled,
              tone: checked ? 'tinted' : 'neutral',
            })}
            key={option.id}
            ref={el => {
              itemRefs.current[option.id] = el
            }}
            type="button"
            role="radio"
            tabIndex={checked ? 0 : -1}
            disabled={itemDisabled}
            aria-checked={checked}
            aria-label={option.ariaLabel ?? option.label}
            data-testid={testId ? `${testId}-${option.id}` : undefined}
            className="dkf-pill-switcher__item"
            onClick={() => {
              if (!itemDisabled && option.id !== value) {
                onValueChange(option.id)
              }
            }}
          >
            {option.icon}
            <span className="dkf-label-reserve">
              <span className="dkf-label-reserve__text">{option.label}</span>
              <span aria-hidden="true" className="dkf-label-reserve__sizer">
                {option.label}
              </span>
            </span>
            {option.badge !== undefined ? (
              <span className="dkf-pill-switcher__badge dkf-tabular">{option.badge}</span>
            ) : null}
          </button>
        )
      })}
    </div>
  )
}
