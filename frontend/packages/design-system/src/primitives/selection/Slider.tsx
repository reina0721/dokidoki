import { Slider as BaseSlider } from '@base-ui/react/slider'
import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { useFieldControl } from '../control-contract.ts'

export type SliderBufferedSegment = readonly [startRatio: number, endRatio: number]

export interface SliderProps<V extends number | readonly [number, number] = number> {
  readonly id?: string
  readonly value: V
  readonly onValueChange: (next: V) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  /**
   * Optional bipolar origin (e.g. `origin={0}` for audio pitch `-24 .. +24`),
   * expanding the accent fill leftward or rightward from `origin` rather than always from `min`.
   */
  readonly origin?: number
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

function isElementRtl(el: HTMLElement | null): boolean {
  if (!el) return false
  if (el.closest('[dir="rtl"]')) return true
  if (typeof window !== 'undefined' && typeof window.getComputedStyle === 'function') {
    return window.getComputedStyle(el).direction === 'rtl'
  }
  return false
}

const TOUCH_LONG_PRESS_RESET_MS = 500

/**
 * KIRAKIRA-inspired elastic Slider wrapping `@base-ui/react/slider`:
 * - Supports single-thumb scalar values, dual-thumb `[min, max]` range intervals, bipolar centered-zero
 *   fills (`origin={0}`), normalized `[0..1, 0..1]` media `buffered` segments, and RTL direction mirroring.
 * - Middle-click, double-click, OR `500ms` touch long-press resets to `resetValue`.
 */
export function Slider<V extends number | readonly [number, number] = number>({
  id: propId,
  value,
  onValueChange,
  min = 0,
  max = 100,
  step = 1,
  origin,
  resetValue,
  size = 'md',
  buffered,
  tooltip = 'current',
  formatValue = v => String(Math.round(v * 100) / 100),
  disabled: propDisabled,
  ariaLabel = 'Slider',
  testId,
}: SliderProps<V>) {
  const fieldCtrl = useFieldControl({ id: propId, disabled: propDisabled })
  const isDisabled = fieldCtrl.disabled
  const controlRef = useRef<HTMLDivElement>(null)
  const longPressTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const longPressStartRef = useRef<{ x: number; y: number } | null>(null)

  const [hoverRatio, setHoverRatio] = useState<number | null>(null)
  const [dragging, setDragging] = useState(false)

  const isRange = Array.isArray(value)
  const span = Math.max(1e-6, max - min)

  const cancelLongPress = () => {
    if (longPressTimerRef.current) {
      clearTimeout(longPressTimerRef.current)
      longPressTimerRef.current = null
    }
    longPressStartRef.current = null
  }

  useEffect(() => cancelLongPress, [])

  const handleReset = () => {
    if (isDisabled || resetValue === undefined) return
    onValueChange(resetValue)
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (longPressStartRef.current) {
      const moved = Math.hypot(
        e.clientX - longPressStartRef.current.x,
        e.clientY - longPressStartRef.current.y,
      )
      if (moved > 8) {
        cancelLongPress()
      }
    }
    if (e.pointerType === 'touch') return
    if (!controlRef.current) return
    const rect = controlRef.current.getBoundingClientRect()
    if (rect.width <= 0) return
    const rawRatio = isElementRtl(controlRef.current)
      ? (rect.right - e.clientX) / rect.width
      : (e.clientX - rect.left) / rect.width
    setHoverRatio(clamp(rawRatio, 0, 1))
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

  const hasBipolarOrigin = !isRange && typeof origin === 'number' && origin > min && origin < max
  const bipolarStartRatio = hasBipolarOrigin
    ? Math.min(clamp(((value as number) - min) / span, 0, 1), clamp((origin - min) / span, 0, 1))
    : 0
  const bipolarEndRatio = hasBipolarOrigin
    ? Math.max(clamp(((value as number) - min) / span, 0, 1), clamp((origin - min) / span, 0, 1))
    : 0
  const originRatio = hasBipolarOrigin ? clamp((origin - min) / span, 0, 1) : null

  return (
    <BaseSlider.Root
      id={fieldCtrl.id}
      value={value as number | readonly number[]}
      min={min}
      max={max}
      step={step}
      disabled={isDisabled}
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
        onPointerMove={handlePointerMove}
        onPointerLeave={() => {
          setHoverRatio(null)
          cancelLongPress()
        }}
        onPointerDown={e => {
          if (e.button === 1) {
            e.preventDefault()
            handleReset()
            return
          }
          if (e.pointerType === 'touch' && resetValue !== undefined && !isDisabled) {
            longPressStartRef.current = { x: e.clientX, y: e.clientY }
            longPressTimerRef.current = setTimeout(() => {
              longPressTimerRef.current = null
              longPressStartRef.current = null
              setDragging(false)
              handleReset()
            }, TOUCH_LONG_PRESS_RESET_MS)
          }
          setDragging(true)
        }}
        onPointerUp={() => {
          cancelLongPress()
          setDragging(false)
        }}
        onPointerCancel={() => {
          cancelLongPress()
          setDragging(false)
        }}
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
                  insetInlineStart: `${(s * 100).toFixed(2)}%`,
                  width: `${((e - s) * 100).toFixed(2)}%`,
                }}
              />
            )
          })}
          {originRatio !== null ? (
            <span
              aria-hidden="true"
              className="dkf-slider__origin-tick"
              style={{ insetInlineStart: `${(originRatio * 100).toFixed(2)}%` }}
            />
          ) : null}
          {hasBipolarOrigin ? (
            <span
              aria-hidden="true"
              className="dkf-slider__bipolar-fill"
              style={{
                insetInlineStart: `${(bipolarStartRatio * 100).toFixed(2)}%`,
                width: `${((bipolarEndRatio - bipolarStartRatio) * 100).toFixed(2)}%`,
              }}
            />
          ) : (
            <BaseSlider.Indicator className="dkf-slider__indicator" />
          )}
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
            style={{ insetInlineStart: `${(clamp(bubbleRatio, 0.04, 0.96) * 100).toFixed(2)}%` }}
          >
            {bubbleText}
          </span>
        ) : null}
      </BaseSlider.Control>
    </BaseSlider.Root>
  )
}
