import { Slider as BaseSlider } from '@base-ui/react/slider'
import { useRef, useState, type MouseEvent } from 'react'

export type SliderBufferedSegment = readonly [startRatio: number, endRatio: number]

export interface SliderProps<V extends number | readonly [number, number] = number> {
  readonly value: V
  readonly onValueChange: (next: V) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly resetValue?: V
  readonly size?: 'md' | 'lg'
  readonly buffered?: readonly SliderBufferedSegment[]
  readonly tooltip?: false | 'current' | 'cursor'
  readonly formatValue?: (val: number) => string
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v))
}

/**
 * KIRAKIRA-inspired elastic Slider wrapping `@base-ui/react/slider`:
 * - Supports both single-thumb scalar values and dual-thumb `[min, max]` range intervals.
 * - Supports normalized `[0..1, 0..1]` media `buffered` segments and hover/drag value preview bubble.
 * - Middle-click or double-click resets to `resetValue` when configured.
 */
export function Slider<V extends number | readonly [number, number] = number>({
  value,
  onValueChange,
  min = 0,
  max = 100,
  step = 1,
  resetValue,
  size = 'md',
  buffered,
  tooltip = 'current',
  formatValue = v => String(Math.round(v * 100) / 100),
  disabled = false,
  ariaLabel = 'Slider',
  testId,
}: SliderProps<V>) {
  const controlRef = useRef<HTMLDivElement>(null)
  const [hoverRatio, setHoverRatio] = useState<number | null>(null)
  const [dragging, setDragging] = useState(false)

  const isRange = Array.isArray(value)
  const span = Math.max(1e-6, max - min)

  const handleReset = () => {
    if (disabled || resetValue === undefined) return
    onValueChange(resetValue)
  }

  const handlePointerMove = (e: MouseEvent<HTMLDivElement>) => {
    if (!controlRef.current) return
    const rect = controlRef.current.getBoundingClientRect()
    if (rect.width <= 0) return
    setHoverRatio(clamp((e.clientX - rect.left) / rect.width, 0, 1))
  }

  let bubbleRatio: number | null = null
  let bubbleText = ''
  if (tooltip !== false && (hoverRatio !== null || dragging)) {
    if (tooltip === 'cursor' && hoverRatio !== null && !dragging) {
      const raw = min + hoverRatio * span
      const stepped = Math.round((raw - min) / step) * step + min
      const clampedVal = clamp(stepped, min, max)
      bubbleRatio = hoverRatio
      bubbleText = formatValue(clampedVal)
    } else if (isRange) {
      const pair = value as readonly [number, number]
      const r0 = clamp((pair[0] - min) / span, 0, 1)
      const r1 = clamp((pair[1] - min) / span, 0, 1)
      bubbleRatio = (r0 + r1) / 2
      bubbleText = `${formatValue(pair[0])} – ${formatValue(pair[1])}`
    } else {
      const scalar = value as number
      bubbleRatio = clamp((scalar - min) / span, 0, 1)
      bubbleText = formatValue(scalar)
    }
  }

  return (
    <BaseSlider.Root
      value={value as number | readonly number[]}
      min={min}
      max={max}
      step={step}
      disabled={disabled}
      thumbAlignment="edge"
      data-testid={testId}
      className={['dkf-slider', size === 'lg' ? 'dkf-slider--lg' : null].filter(Boolean).join(' ')}
      onValueChange={next => {
        if (isRange && Array.isArray(next)) {
          onValueChange([next[0] ?? min, next[1] ?? max] as unknown as V)
        } else if (typeof next === 'number') {
          onValueChange(next as unknown as V)
        }
      }}
    >
      <BaseSlider.Control
        ref={controlRef}
        className="dkf-slider__control"
        onMouseMove={handlePointerMove}
        onMouseLeave={() => setHoverRatio(null)}
        onPointerDown={e => {
          if (e.button === 1) {
            e.preventDefault()
            handleReset()
            return
          }
          setDragging(true)
        }}
        onPointerUp={() => setDragging(false)}
        onPointerCancel={() => setDragging(false)}
        onDoubleClick={handleReset}
      >
        <BaseSlider.Track className="dkf-slider__track">
          {buffered?.map(([start, end], idx) => {
            const s = clamp(start, 0, 1)
            const e = clamp(end, s, 1)
            return (
              <span
                key={idx}
                aria-hidden="true"
                className="dkf-slider__buffered"
                style={{
                  left: `${(s * 100).toFixed(2)}%`,
                  width: `${((e - s) * 100).toFixed(2)}%`,
                }}
              />
            )
          })}
          <BaseSlider.Indicator className="dkf-slider__indicator" />
          {isRange ? (
            <>
              <BaseSlider.Thumb
                index={0}
                className="dkf-slider__thumb"
                getAriaLabel={() => `${ariaLabel} start`}
              />
              <BaseSlider.Thumb
                index={1}
                className="dkf-slider__thumb"
                getAriaLabel={() => `${ariaLabel} end`}
              />
            </>
          ) : (
            <BaseSlider.Thumb
              index={0}
              className="dkf-slider__thumb"
              getAriaLabel={() => ariaLabel}
            />
          )}
        </BaseSlider.Track>
        {bubbleRatio !== null ? (
          <span
            aria-hidden="true"
            className="dkf-slider__bubble"
            style={{ left: `${(bubbleRatio * 100).toFixed(2)}%` }}
          >
            {bubbleText}
          </span>
        ) : null}
      </BaseSlider.Control>
    </BaseSlider.Root>
  )
}
