import type { ReactNode } from 'react'

export interface SegmentedOption<T extends string = string> {
  readonly id: T
  readonly label: string
  readonly icon?: ReactNode
}

export interface SegmentedProps<T extends string = string> {
  readonly options: readonly SegmentedOption<T>[]
  readonly value: T
  readonly onValueChange: (next: T) => void
  readonly ariaLabel: string
}

/**
 * Borderless recessed segmented switch with sliding accent thumb.
 */
export function Segmented<T extends string = string>({
  options,
  value,
  onValueChange,
  ariaLabel,
}: SegmentedProps<T>) {
  const selectedIndex = Math.max(0, options.findIndex(o => o.id === value))
  const count = Math.max(1, options.length)

  return (
    <div className="dkf-segmented" role="radiogroup" aria-label={ariaLabel}>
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
        return (
          <button
            key={option.id}
            type="button"
            role="radio"
            aria-checked={checked}
            className="dkf-segmented__item"
            onClick={() => onValueChange(option.id)}
          >
            {option.icon}
            <span>{option.label}</span>
          </button>
        )
      })}
    </div>
  )
}
