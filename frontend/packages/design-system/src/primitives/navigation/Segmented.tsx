import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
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

/**
 * Borderless recessed segmented control aligned to the `32 / 38 / 44px` control height grid:
 * - Measures real active-option `offsetLeft` & `offsetWidth` via `ResizeObserver` so variable-length
 *   multilingual options (`"All"` vs `"Illustrations"`) fit naturally without forced equal-column waste.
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

  const [thumb, setThumb] = useState<{ left: number; width: number; measured: boolean }>({
    left: 0,
    width: 0,
    measured: false,
  })

  const measure = useCallback(() => {
    const activeEl = itemRefs.current[value]
    if (activeEl && activeEl.offsetWidth > 0) {
      setThumb({
        left: activeEl.offsetLeft,
        width: activeEl.offsetWidth,
        measured: true,
      })
    } else {
      setThumb(prev => (prev.measured ? { ...prev, measured: false } : prev))
    }
  }, [value])

  useLayoutEffect(() => {
    measure()
  }, [measure, options, size, fullWidth])

  useEffect(() => {
    if (!railRef.current || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measure())
    ro.observe(railRef.current)
    return () => ro.disconnect()
  }, [measure])

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    const enabled = options.filter(o => !o.disabled)
    if (enabled.length === 0) return
    const cur = enabled.findIndex(o => o.id === value)
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      event.preventDefault()
      const next = enabled[(Math.max(0, cur) + 1) % enabled.length]
      if (next) {
        onValueChange(next.id)
        itemRefs.current[next.id]?.focus()
      }
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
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

  return (
    <div
      ref={railRef}
      role="radiogroup"
      aria-label={ariaLabel}
      data-testid={testId}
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
    </div>
  )
}
