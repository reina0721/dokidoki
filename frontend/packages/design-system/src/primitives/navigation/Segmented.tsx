import { useRef, type KeyboardEvent, type ReactNode } from 'react'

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
  readonly size?: 'sm' | 'md'
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * Borderless recessed segmented switch with sliding accent thumb, supporting `sm/md` sizes,
 * icon-only view switchers, and roving keyboard arrow navigation.
 */
export function Segmented<T extends string = string>({
  options,
  value,
  onValueChange,
  ariaLabel,
  size = 'md',
  disabled = false,
  testId,
}: SegmentedProps<T>) {
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  const selectedIndex = Math.max(0, options.findIndex(o => o.id === value))
  const count = Math.max(1, options.length)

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
    }
  }

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      data-testid={testId}
      className={['dkf-segmented', size === 'sm' ? 'dkf-segmented--sm' : null].filter(Boolean).join(' ')}
      style={disabled ? { opacity: 0.46, pointerEvents: 'none' } : undefined}
      onKeyDown={handleKeyDown}
    >
      <span
        aria-hidden="true"
        className="dkf-segmented__thumb"
        style={{
          width: `calc((100% - 6px) / ${count})`,
          transform: `translate3d(${selectedIndex * 100}%, 0, 0)`,
        }}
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
