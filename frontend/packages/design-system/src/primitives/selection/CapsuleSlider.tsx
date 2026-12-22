import {
  useEffect,
  useRef,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from 'react'
import { useFieldControl, type ControlSize } from '../control-contract.ts'

export interface CapsuleSliderProps {
  readonly id?: string
  readonly value: number
  readonly onValueChange: (next: number) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly origin?: number
  readonly resetValue?: number
  readonly size?: ControlSize
  readonly label?: ReactNode
  readonly formatValue?: (val: number) => string
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v))
}

const TOUCH_LONG_PRESS_RESET_MS = 500

/**
 * KIRAKIRA-Cerasus signature dual-layer `clip-path` CapsuleSlider:
 * - Aligned to the `32 / 38 / 44px` control height grid (`size="sm" | "md" | "lg"`).
 * - Supports standard `[min -> value]` sweep AND bipolar `[origin <-> value]` sweep.
 * - Supports 1:1 `setPointerCapture` scrubbing, keyboard arrows/Home/End, middle-click reset,
 *   and `500ms` touch long-press reset.
 */
export function CapsuleSlider({
  id: propId,
  value,
  onValueChange,
  min = 0,
  max = 100,
  step = 1,
  origin,
  resetValue,
  size = 'md',
  label,
  formatValue = v => `${Math.round(v)}%`,
  disabled: propDisabled,
  ariaLabel,
  testId = 'capsule-slider',
}: CapsuleSliderProps) {
  const fieldCtrl = useFieldControl({ id: propId, disabled: propDisabled })
  const isDisabled = fieldCtrl.disabled
  const railRef = useRef<HTMLDivElement>(null)
  const longPressTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const longPressStartRef = useRef<{ x: number; y: number } | null>(null)

  const span = Math.max(1e-6, max - min)
  const ratio = clamp((value - min) / span, 0, 1)
  const hasBipolar = typeof origin === 'number' && origin > min && origin < max
  const originRatio = hasBipolar ? clamp((origin - min) / span, 0, 1) : 0
  const leftClipPct = hasBipolar ? Math.min(ratio, originRatio) * 100 : 0
  const rightClipPct = (1 - (hasBipolar ? Math.max(ratio, originRatio) : ratio)) * 100
  const formatted = formatValue(value)

  const cancelLongPress = () => {
    if (longPressTimerRef.current) {
      clearTimeout(longPressTimerRef.current)
      longPressTimerRef.current = null
    }
    longPressStartRef.current = null
  }

  useEffect(() => cancelLongPress, [])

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
    if (isDisabled) return
    if (e.button === 1) {
      e.preventDefault()
      if (resetValue !== undefined) onValueChange(resetValue)
      return
    }
    if (e.button !== 0) return
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)

    if (e.pointerType === 'touch' && resetValue !== undefined) {
      longPressStartRef.current = { x: e.clientX, y: e.clientY }
      longPressTimerRef.current = setTimeout(() => {
        longPressTimerRef.current = null
        longPressStartRef.current = null
        onValueChange(resetValue)
      }, TOUCH_LONG_PRESS_RESET_MS)
      return
    }

    updateFromClientX(e.clientX)
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (isDisabled || !e.currentTarget.hasPointerCapture?.(e.pointerId)) return
    if (longPressStartRef.current) {
      const dist = Math.hypot(
        e.clientX - longPressStartRef.current.x,
        e.clientY - longPressStartRef.current.y,
      )
      if (dist <= 6) return
      cancelLongPress()
    }
    updateFromClientX(e.clientX)
  }

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (isDisabled) return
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
      ref={node => {
        railRef.current = node
        fieldCtrl.bindFocusTarget(node)
      }}
      id={fieldCtrl.id}
      role="slider"
      tabIndex={isDisabled ? -1 : 0}
      aria-label={ariaLabel ?? (typeof label === 'string' ? label : 'Capsule slider')}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={value}
      aria-valuetext={formatted}
      aria-disabled={isDisabled || undefined}
      aria-describedby={fieldCtrl.ariaDescribedBy}
      data-testid={testId}
      className={[
        'dkf-capsule-slider',
        size === 'sm' ? 'dkf-capsule-slider--sm' : size === 'lg' ? 'dkf-capsule-slider--lg' : null,
      ]
        .filter(Boolean)
        .join(' ')}
      style={isDisabled ? { opacity: 0.48, pointerEvents: 'none' } : undefined}
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={e => {
        if (longPressTimerRef.current) {
          cancelLongPress()
          updateFromClientX(e.clientX)
        }
      }}
      onPointerCancel={cancelLongPress}
      onDoubleClick={() => {
        if (!isDisabled && resetValue !== undefined) onValueChange(resetValue)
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
        style={{ clipPath: `inset(0 ${rightClipPct.toFixed(2)}% 0 ${leftClipPct.toFixed(2)}%)` }}
      >
        <span>{label}</span>
        <span>{formatted}</span>
      </div>
    </div>
  )
}
