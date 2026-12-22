import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import type { ControlSize } from '../control-contract.ts'

export interface SegmentedOption<T extends string = string> {
  readonly id: T
  readonly label?: string
  readonly ariaLabel?: string
  readonly icon?: ReactNode
  readonly disabled?: boolean
}

export interface SegmentedProps<T extends string = string> {
  readonly options: readonly SegmentedOption<T>[]
  readonly value: T
  readonly onValueChange: (next: T) => void
  readonly ariaLabel: string
  readonly size?: ControlSize
  readonly fullWidth?: boolean
  readonly disabled?: boolean
  readonly testId?: string
}

function isElementRtl(el: HTMLElement | null): boolean {
  if (!el) return false
  if (el.closest('[dir="rtl"]')) return true
  if (typeof window !== 'undefined' && typeof window.getComputedStyle === 'function') {
    return window.getComputedStyle(el).direction === 'rtl'
  }
  return false
}

/**
 * KIRAKIRA `Segmented.vue`-inspired borderless recessed segmented control (`32 / 38 / 44px`):
 * - Measures real active-option subpixel `getBoundingClientRect()` geometry via `ResizeObserver`
 *   & `document.fonts.ready` (automatically RTL-safe!).
 * - Synchronized dual-layer `clip-path` inverted-ink overlay moving in exact lockstep with the thumb.
 * - Powered by O(1) document-delegated water ripples with RTL-aware keyboard arrows.
 */
export function Segmented<T extends string = string>({
  options,
  value,
  onValueChange,
  ariaLabel,
  size = 'md',
  fullWidth = false,
  disabled = false,
  testId,
}: SegmentedProps<T>) {
  const railRef = useRef<HTMLDivElement>(null)
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  const selectedIndex = Math.max(0, options.findIndex(o => o.id === value))
  const count = Math.max(1, options.length)

  const [thumb, setThumb] = useState<{
    left: number
    width: number
    railWidth: number
    measured: boolean
  }>({
    left: 0,
    width: 0,
    railWidth: 0,
    measured: false,
  })

  const measure = useCallback(() => {
    const rail = railRef.current
    const activeEl = itemRefs.current[value]
    if (rail && activeEl) {
      const railRect = rail.getBoundingClientRect()
      const elRect = activeEl.getBoundingClientRect()
      if (elRect.width > 0 && railRect.width > 0) {
        setThumb({
          left: elRect.left - railRect.left,
          width: elRect.width,
          railWidth: railRect.width,
          measured: true,
        })
        return
      }
      if (activeEl.offsetWidth > 0 && rail.clientWidth > 0) {
        setThumb({
          left: activeEl.offsetLeft,
          width: activeEl.offsetWidth,
          railWidth: rail.clientWidth,
          measured: true,
        })
        return
      }
    }
    setThumb(prev => (prev.measured ? { ...prev, measured: false } : prev))
  }, [value])

  useLayoutEffect(() => {
    measure()
  }, [measure, options, size, fullWidth])

  useEffect(() => {
    if (!railRef.current) return
    let active = true
    const ro =
      typeof ResizeObserver !== 'undefined' ? new ResizeObserver(() => measure()) : null
    ro?.observe(railRef.current)
    for (const el of Object.values(itemRefs.current)) {
      if (el) ro?.observe(el)
    }
    void document.fonts?.ready?.then(() => {
      if (active) measure()
    })
    return () => {
      active = false
      ro?.disconnect()
    }
  }, [measure, options])

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    const enabled = options.filter(o => !o.disabled)
    if (enabled.length === 0) return
    const cur = enabled.findIndex(o => o.id === value)
    const rtl = isElementRtl(railRef.current)
    const nextArrow = rtl ? 'ArrowLeft' : 'ArrowRight'
    const prevArrow = rtl ? 'ArrowRight' : 'ArrowLeft'

    if (event.key === nextArrow || event.key === 'ArrowDown') {
      event.preventDefault()
      const next = enabled[(Math.max(0, cur) + 1) % enabled.length]
      if (next) {
        onValueChange(next.id)
        itemRefs.current[next.id]?.focus()
      }
    } else if (event.key === prevArrow || event.key === 'ArrowUp') {
      event.preventDefault()
      const prev = enabled[(Math.max(0, cur) - 1 + enabled.length) % enabled.length]
      if (prev) {
        onValueChange(prev.id)
        itemRefs.current[prev.id]?.focus()
      }
    } else if (event.key === 'Home') {
      event.preventDefault()
      const first = enabled[0]
      if (first) {
        onValueChange(first.id)
        itemRefs.current[first.id]?.focus()
      }
    } else if (event.key === 'End') {
      event.preventDefault()
      const last = enabled[enabled.length - 1]
      if (last) {
        onValueChange(last.id)
        itemRefs.current[last.id]?.focus()
      }
    }
  }

  const clipPathValue = thumb.measured
    ? `inset(3px ${Math.max(3, thumb.railWidth - (thumb.left + thumb.width))}px 3px ${Math.max(3, thumb.left)}px round 7px)`
    : `inset(3px calc(${(((count - 1 - selectedIndex) / count) * 100).toFixed(3)}% + 3px) 3px calc(${((selectedIndex / count) * 100).toFixed(3)}% + 3px) round 7px)`

  return (
    <div
      ref={railRef}
      role="radiogroup"
      aria-label={ariaLabel}
      data-testid={testId}
      data-measured={thumb.measured ? 'true' : undefined}
      className={[
        'dkf-segmented',
        size === 'sm' ? 'dkf-segmented--sm' : size === 'lg' ? 'dkf-segmented--lg' : null,
        fullWidth ? 'dkf-segmented--full' : null,
      ]
        .filter(Boolean)
        .join(' ')}
      style={disabled ? { opacity: 0.46, pointerEvents: 'none' } : undefined}
      onKeyDown={handleKeyDown}
    >
      <span
        aria-hidden="true"
        className="dkf-segmented__thumb"
        style={
          thumb.measured
            ? {
                width: `${thumb.width}px`,
                transform: `translate3d(${thumb.left - 3}px, 0, 0)`,
              }
            : {
                width: `calc((100% - 6px) / ${count})`,
                transform: `translate3d(${selectedIndex * 100}%, 0, 0)`,
              }
        }
      />
      {options.map(option => {
        const checked = option.id === value
        const itemDisabled = disabled || Boolean(option.disabled)
        return (
          <button
            {...rippleProps({ disabled: itemDisabled, tone: checked ? 'on-accent' : 'tinted' })}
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
            className="dkf-segmented__item"
            onClick={() => {
              if (!itemDisabled) onValueChange(option.id)
            }}
          >
            {option.icon}
            {option.label ? <span>{option.label}</span> : null}
          </button>
        )
      })}
      <div
        aria-hidden="true"
        className="dkf-segmented__overlay"
        style={{ clipPath: clipPathValue }}
      >
        {options.map(option => (
          <span key={option.id} className="dkf-segmented__overlay-item">
            {option.icon}
            {option.label ? <span>{option.label}</span> : null}
          </span>
        ))}
      </div>
    </div>
  )
}
