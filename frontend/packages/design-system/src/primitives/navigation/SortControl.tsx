import { ArrowUp } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export type SortDirection = 'asc' | 'desc'

export interface SortOption<T extends string = string> {
  readonly id: T
  readonly label: string
  readonly bidirectional?: boolean
  readonly defaultOrder?: SortDirection
}

export interface SortControlProps<T extends string = string> {
  readonly options: readonly SortOption<T>[]
  readonly sortBy: T
  readonly sortOrder: SortDirection
  readonly onSortChange: (sortBy: T, sortOrder: SortDirection) => void
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * KIRAKIRA-Cerasus `Sort.vue`-inspired borderless sort bar:
 * - Active sort pill displays a 3px left accent indicator.
 * - Clicking an active bidirectional option flips `desc` ↔ `asc` and smoothly rotates the arrow 180°.
 */
export function SortControl<T extends string = string>({
  options,
  sortBy,
  sortOrder,
  onSortChange,
  disabled = false,
  ariaLabel = 'Sort order',
  testId,
}: SortControlProps<T>) {
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      data-testid={testId}
      className="dkf-sort-control"
      style={disabled ? { opacity: 0.48, pointerEvents: 'none' } : undefined}
    >
      {options.map(opt => {
        const active = opt.id === sortBy
        const bidirectional = opt.bidirectional ?? true
        return (
          <SortButton
            key={opt.id}
            label={opt.label}
            active={active}
            bidirectional={bidirectional}
            sortOrder={sortOrder}
            disabled={disabled}
            testId={testId ? `${testId}-${opt.id}` : undefined}
            onClick={() => {
              if (disabled) return
              if (!active) {
                onSortChange(opt.id, opt.defaultOrder ?? 'desc')
              } else if (bidirectional) {
                onSortChange(opt.id, sortOrder === 'desc' ? 'asc' : 'desc')
              }
            }}
          />
        )
      })}
    </div>
  )
}

function SortButton({
  label,
  active,
  bidirectional,
  sortOrder,
  disabled,
  testId,
  onClick,
}: {
  readonly label: string
  readonly active: boolean
  readonly bidirectional: boolean
  readonly sortOrder: SortDirection
  readonly disabled: boolean
  readonly testId?: string
  readonly onClick: () => void
}) {
  const ref = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled, tone: active ? 'tinted' : 'neutral' })
  }, [active, disabled])

  return (
    <button
      ref={ref}
      type="button"
      disabled={disabled}
      aria-pressed={active}
      data-active={active ? 'true' : 'false'}
      data-testid={testId}
      className="dkf-sort-item"
      onClick={onClick}
    >
      <span>{label}</span>
      {active && bidirectional ? (
        <span
          aria-hidden="true"
          className="dkf-sort-item__arrow"
          data-order={sortOrder}
        >
          <ArrowUp size={13} strokeWidth={2.5} />
        </span>
      ) : null}
    </button>
  )
}
