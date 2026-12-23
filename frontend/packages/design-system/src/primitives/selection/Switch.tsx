import { Switch as BaseSwitch } from '@base-ui/react/switch'
import { useCallback, useId, useRef, type MouseEvent, type PointerEvent } from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { isElementRtl } from '../control-contract.ts'

export interface SwitchProps {
  readonly checked: boolean
  readonly onCheckedChange: (checked: boolean) => void
  readonly label?: string
  readonly description?: string
  readonly ariaLabel?: string
  readonly size?: 'sm' | 'md'
  readonly disabled?: boolean
  readonly testId?: string
}

const DRAG_ACTIVATION_PX = 3
const SWITCH_DRAG_TRAVEL_PX = 14

/**
 * KIRAKIRA-inspired borderless floating-ball switch:
 * - Supports `setPointerCapture` `1:1` horizontal drag-follow with position + flick-velocity magnetic snap,
 *   while preserving single-click toggling and native `Space / Enter` keyboard control.
 * - Supports standalone compact inline toggle when `label` is omitted, and full settings row with O(1)
 *   delegated feathered neutral ripple when `label` is provided.
 */
export function Switch({
  checked,
  onCheckedChange,
  label,
  description,
  ariaLabel,
  size = 'md',
  disabled = false,
  testId,
}: SwitchProps) {
  const id = useId()
  const rootRef = useRef<HTMLSpanElement>(null)
  const suppressClickRef = useRef(false)
  const dragRef = useRef<{
    pointerId: number
    startX: number
    lastX: number
    lastTime: number
    vx: number
    startChecked: boolean
    rtl: boolean
    dragging: boolean
    ratio: number
  } | null>(null)

  const scaleFactor = size === 'sm' ? 0.86 : 1

  const clearDragVisuals = useCallback(() => {
    const root = rootRef.current
    if (!root) return
    delete root.dataset.dragging
    delete root.dataset.dragChecked
    root.style.removeProperty('--dkf-switch-drag-x')
  }, [])

  const handlePointerDown = useCallback(
    (event: PointerEvent<HTMLSpanElement>) => {
      if (disabled || event.button !== 0) return
      dragRef.current = {
        pointerId: event.pointerId,
        startX: event.clientX,
        lastX: event.clientX,
        lastTime: performance.now(),
        vx: 0,
        startChecked: checked,
        rtl: isElementRtl(rootRef.current),
        dragging: false,
        ratio: checked ? 1 : 0,
      }
    },
    [checked, disabled],
  )

  const handlePointerMove = useCallback(
    (event: PointerEvent<HTMLSpanElement>) => {
      const session = dragRef.current
      const root = rootRef.current
      if (!session || session.pointerId !== event.pointerId || !root) return

      const rawDelta = (event.clientX - session.startX) / scaleFactor
      if (!session.dragging) {
        if (Math.abs(rawDelta) <= DRAG_ACTIVATION_PX) return
        session.dragging = true
        root.dataset.dragging = 'true'
        try {
          event.currentTarget.setPointerCapture?.(event.pointerId)
        } catch {
          // Ignore synthetic pointer ids in unit tests
        }
      }

      const now = performance.now()
      const dt = Math.max(1, now - session.lastTime)
      session.vx = (event.clientX - session.lastX) / dt
      session.lastX = event.clientX
      session.lastTime = now

      const basePx = session.startChecked ? SWITCH_DRAG_TRAVEL_PX : 0
      const directionalDelta = session.rtl ? -rawDelta : rawDelta
      const clampedPx = Math.max(0, Math.min(SWITCH_DRAG_TRAVEL_PX, basePx + directionalDelta))
      session.ratio = clampedPx / SWITCH_DRAG_TRAVEL_PX
      const physicalX = session.rtl ? -clampedPx : clampedPx

      root.style.setProperty('--dkf-switch-drag-x', `${physicalX.toFixed(1)}px`)
      root.dataset.dragChecked = session.ratio >= 0.5 ? 'true' : 'false'
    },
    [scaleFactor],
  )

  const finishDrag = useCallback(
    (event: PointerEvent<HTMLSpanElement>, cancelled: boolean) => {
      const session = dragRef.current
      if (!session || session.pointerId !== event.pointerId) return
      dragRef.current = null

      const wasDragging = session.dragging
      clearDragVisuals()
      try {
        if (event.currentTarget.hasPointerCapture?.(event.pointerId)) {
          event.currentTarget.releasePointerCapture?.(event.pointerId)
        }
      } catch {
        // Safe cleanup for synthetic pointers
      }

      if (!wasDragging) return

      suppressClickRef.current = true
      setTimeout(() => {
        suppressClickRef.current = false
      }, 80)

      if (cancelled) return

      const directionalVelocity = session.rtl ? -session.vx : session.vx
      const projectedRatio = session.ratio + directionalVelocity * 0.25
      const nextChecked = projectedRatio >= 0.5
      if (nextChecked !== checked) {
        onCheckedChange(nextChecked)
      }
    },
    [checked, clearDragVisuals, onCheckedChange],
  )

  const suppressDraggedClick = useCallback((event: MouseEvent<HTMLElement>) => {
    if (!suppressClickRef.current) return
    event.preventDefault()
    event.stopPropagation()
    suppressClickRef.current = false
  }, [])

  const control = (
    <BaseSwitch.Root
      ref={rootRef}
      id={label ? id : undefined}
      aria-label={!label ? (ariaLabel ?? 'Toggle') : undefined}
      checked={checked}
      onCheckedChange={next => {
        if (suppressClickRef.current) return
        onCheckedChange(next)
      }}
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={e => finishDrag(e, false)}
      onPointerCancel={e => finishDrag(e, true)}
      onClickCapture={suppressDraggedClick}
      disabled={disabled}
      data-testid={testId}
      data-dkf-ripple-passthrough={label ? 'true' : undefined}
      className="dkf-switch"
      style={size === 'sm' ? { transform: 'scale(0.86)', transformOrigin: 'center' } : undefined}
    >
      <BaseSwitch.Thumb className="dkf-switch__thumb" />
    </BaseSwitch.Root>
  )

  if (!label) {
    return control
  }

  return (
    <label
      {...rippleProps({ disabled, tone: 'neutral' })}
      className="dkf-switch-row"
      htmlFor={id}
      data-disabled={disabled ? 'true' : undefined}
      onClickCapture={suppressDraggedClick}
    >
      <span className="dkf-switch-row__text">
        <span className="dkf-switch-row__title">{label}</span>
        {description ? <span className="dkf-switch-row__desc">{description}</span> : null}
      </span>
      {control}
    </label>
  )
}
