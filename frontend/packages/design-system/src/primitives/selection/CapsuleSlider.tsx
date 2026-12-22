import { useRef, type KeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'

export interface CapsuleSliderProps {
  readonly value: number
  readonly onValueChange: (next: number) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly resetValue?: number
  readonly label?: ReactNode
  readonly formatValue?: (val: number) => string
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v))
}

/**
 * KIRAKIRA-Cerasus signature dual-layer `clip-path` CapsuleSlider:
 * - As the accent fill sweeps across the recessed capsule, both label and tabular value
 *   invert crisply from `--dkf-accent-text` to `--dkf-on-accent` right along the fill boundary.
 * - Supports 1:1 `setPointerCapture` scrubbing, keyboard arrows/Home/End, and middle-click reset.
 */
export function CapsuleSlider({
  value,
  onValueChange,
  min = 0,
  max = 100,
  step = 1,
  resetValue,
  label,
  formatValue = v => `${Math.round(v)}%`,
  disabled = false,
  ariaLabel,
  testId = 'capsule-slider',
}: CapsuleSliderProps) {
  const railRef = useRef<HTMLDivElement>(null)
  const span = Math.max(1e-6, max - min)
  const ratio = clamp((value - min) / span, 0, 1)
  const formatted = formatValue(value)

  const commitRatio = (nextRatio: number) => {
    const raw = min + clamp(nextRatio, 0, 1) * span
    const snapped = Math.round((raw - min) / step) * step + min
    const decimals = (String(step).split('.')[1] ?? '').length
    const rounded = Number(clamp(snapped, min, max).toFixed(decimals))
    onValueChange(rounded)
  }

  const updateFromClientX = (clientX: number) => {
    const el = railRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0) return
    commitRatio((clientX - rect.left) / rect.width)
  }

  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (disabled) return
    if (e.button === 1) {
      e.preventDefault()
      if (resetValue !== undefined) onValueChange(resetValue)
      return
    }
    if (e.button !== 0) return
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    updateFromClientX(e.clientX)
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (disabled || !e.currentTarget.hasPointerCapture?.(e.pointerId)) return
    updateFromClientX(e.clientX)
  }

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    if (e.key === 'ArrowRight' || e.key === 'ArrowUp') {
      e.preventDefault()
      onValueChange(clamp(Number((value + step).toFixed(4)), min, max))
    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') {
      e.preventDefault()
      onValueChange(clamp(Number((value - step).toFixed(4)), min, max))
    } else if (e.key === 'Home') {
      e.preventDefault()
      onValueChange(min)
    } else if (e.key === 'End') {
      e.preventDefault()
      onValueChange(max)
    }
  }

  return (
    <div
      ref={railRef}
      role="slider"
      tabIndex={disabled ? -1 : 0}
      aria-label={ariaLabel ?? (typeof label === 'string' ? label : 'Capsule slider')}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={value}
      aria-valuetext={formatted}
      aria-disabled={disabled || undefined}
      data-testid={testId}
      className="dkf-capsule-slider"
      style={disabled ? { opacity: 0.48, pointerEvents: 'none' } : undefined}
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onDoubleClick={() => {
        if (!disabled && resetValue !== undefined) onValueChange(resetValue)
      }}
      onKeyDown={handleKeyDown}
    >
      <div className="dkf-capsule-slider__layer dkf-capsule-slider__layer--base" aria-hidden="true">
        <span>{label}</span>
        <span>{formatted}</span>
      </div>
      <div
        className="dkf-capsule-slider__layer dkf-capsule-slider__layer--fill"
        aria-hidden="true"
        style={{ clipPath: `inset(0 ${((1 - ratio) * 100).toFixed(2)}% 0 0)` }}
      >
        <span>{label}</span>
        <span>{formatted}</span>
      </div>
    </div>
  )
}
