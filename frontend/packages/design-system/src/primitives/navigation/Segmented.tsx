import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { isElementRtl, type ControlSize } from '../control-contract.ts'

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

interface MeasuredSegmentedItem<T extends string> {
  readonly id: T
  readonly disabled: boolean
  readonly left: number
  readonly width: number
  readonly center: number
}

const SEGMENTED_DRAG_THRESHOLD_PX = 3

/**
 * KIRAKIRA `Segmented.vue`-inspired borderless recessed segmented control (`32 / 38 / 44px`):
 * - Measures real active-option subpixel `getBoundingClientRect()` geometry via `ResizeObserver`
 *   & `document.fonts.ready` (automatically RTL-safe!).
 * - Synchronized dual-layer `clip-path` inverted-ink overlay moving in exact lockstep with the thumb.
 * - Supports `setPointerCapture` `1:1` horizontal drag-follow with position + velocity magnetic snap,
 *   plus O(1) document-delegated water ripples and RTL-aware keyboard arrows.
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
  const thumbRef = useRef<HTMLSpanElement>(null)
  const overlayRef = useRef<HTMLDivElement>(null)
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  const suppressClickRef = useRef(false)
  const dragRef = useRef<{
    pointerId: number
    startX: number
    lastX: number
    lastTime: number
    vx: number
    dragging: boolean
    railWidth: number
    startCenter: number
    minLeft: number
    maxRight: number
    items: readonly MeasuredSegmentedItem<T>[]
    currentLeft: number
    currentWidth: number
  } | null>(null)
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

  const applyThumbGeometry = useCallback((left: number, width: number, railWidth: number) => {
    if (thumbRef.current) {
      thumbRef.current.style.width = `${width.toFixed(1)}px`
      thumbRef.current.style.transform = `translate3d(${(left - 3).toFixed(1)}px, 0, 0)`
    }
    if (overlayRef.current) {
      const rightInset = Math.max(3, railWidth - (left + width))
      const leftInset = Math.max(3, left)
      overlayRef.current.style.clipPath = `inset(3px ${rightInset.toFixed(1)}px 3px ${leftInset.toFixed(1)}px round 7px)`
    }
  }, [])

  const handlePointerDown = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      if (disabled || event.button !== 0) return
      const rail = railRef.current
      if (!rail) return
      const railRect = rail.getBoundingClientRect()
      const railWidth = railRect.width > 0 ? railRect.width : rail.clientWidth
      if (railWidth <= 0) return

      const measuredItems: MeasuredSegmentedItem<T>[] = []
      for (const option of options) {
        const el = itemRefs.current[option.id]
        if (!el) continue
        const rect = el.getBoundingClientRect()
        const width = rect.width > 0 ? rect.width : el.offsetWidth
        const left = rect.width > 0 ? rect.left - railRect.left : el.offsetLeft
        if (width <= 0) continue
        measuredItems.push({
          id: option.id,
          disabled: Boolean(option.disabled),
          left,
          width,
          center: left + width / 2,
        })
      }
      if (measuredItems.length < 2) return
      measuredItems.sort((a, b) => a.left - b.left)

      const activeBox = measuredItems.find(item => item.id === value) ?? measuredItems[0]
      if (!activeBox) return

      const firstBox = measuredItems[0]
      const lastBox = measuredItems[measuredItems.length - 1]
      if (!firstBox || !lastBox) return

      dragRef.current = {
        pointerId: event.pointerId,
        startX: event.clientX,
        lastX: event.clientX,
        lastTime: performance.now(),
        vx: 0,
        dragging: false,
        railWidth,
        startCenter: activeBox.center,
        minLeft: firstBox.left,
        maxRight: lastBox.left + lastBox.width,
        items: measuredItems,
        currentLeft: activeBox.left,
        currentWidth: activeBox.width,
      }
    },
    [disabled, options, value],
  )

  const handlePointerMove = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      const session = dragRef.current
      const rail = railRef.current
      if (!session || session.pointerId !== event.pointerId || !rail) return

      const deltaX = event.clientX - session.startX
      if (!session.dragging) {
        if (Math.abs(deltaX) <= SEGMENTED_DRAG_THRESHOLD_PX) return
        session.dragging = true
        rail.dataset.dragging = 'true'
        try {
          rail.setPointerCapture?.(event.pointerId)
        } catch {
          // Ignore synthetic pointers in unit tests
        }
      }

      const now = performance.now()
      const dt = Math.max(1, now - session.lastTime)
      session.vx = (event.clientX - session.lastX) / dt
      session.lastX = event.clientX
      session.lastTime = now

      const targetCenter = session.startCenter + deltaX
      const items = session.items
      let width = session.currentWidth

      const first = items[0]
      const last = items[items.length - 1]
      if (first && last) {
        if (targetCenter <= first.center) {
          width = first.width
        } else if (targetCenter >= last.center) {
          width = last.width
        } else {
          for (let i = 0; i < items.length - 1; i++) {
            const leftItem = items[i]
            const rightItem = items[i + 1]
            if (!leftItem || !rightItem) continue
            if (targetCenter >= leftItem.center && targetCenter <= rightItem.center) {
              const span = Math.max(1, rightItem.center - leftItem.center)
              const t = (targetCenter - leftItem.center) / span
              width = leftItem.width + (rightItem.width - leftItem.width) * t
              break
            }
          }
        }
      }

      const clampedLeft = Math.max(
        session.minLeft,
        Math.min(session.maxRight - width, targetCenter - width / 2),
      )
      session.currentLeft = clampedLeft
      session.currentWidth = width
      applyThumbGeometry(clampedLeft, width, session.railWidth)
    },
    [applyThumbGeometry],
  )

  const finishDrag = useCallback(
    (event: PointerEvent<HTMLDivElement>, cancelled: boolean) => {
      const session = dragRef.current
      const rail = railRef.current
      if (!session || session.pointerId !== event.pointerId) return
      dragRef.current = null

      const wasDragging = session.dragging
      if (rail) {
        delete rail.dataset.dragging
        try {
          if (rail.hasPointerCapture?.(event.pointerId)) {
            rail.releasePointerCapture?.(event.pointerId)
          }
        } catch {
          // Safe cleanup for synthetic pointers
        }
      }

      if (!wasDragging) return

      suppressClickRef.current = true
      setTimeout(() => {
        suppressClickRef.current = false
      }, 80)

      const enabledItems = session.items.filter(item => !item.disabled)
      let target = session.items.find(item => item.id === value) ?? enabledItems[0]

      if (!cancelled && enabledItems.length > 0) {
        const projectedCenter =
          session.currentLeft + session.currentWidth / 2 + session.vx * 85
        let best = enabledItems[0]
        let bestDist = best ? Math.abs(best.center - projectedCenter) : Number.POSITIVE_INFINITY
        for (const candidate of enabledItems) {
          const dist = Math.abs(candidate.center - projectedCenter)
          if (dist < bestDist) {
            best = candidate
            bestDist = dist
          }
        }
        if (best) target = best
      }

      if (target) {
        applyThumbGeometry(target.left, target.width, session.railWidth)
        if (target.id !== value) {
          onValueChange(target.id)
        }
      }
    },
    [applyThumbGeometry, onValueChange, value],
  )

  const handleClickCapture = useCallback((event: MouseEvent<HTMLDivElement>) => {
    if (!suppressClickRef.current) return
    event.preventDefault()
    event.stopPropagation()
    suppressClickRef.current = false
  }, [])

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
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={e => finishDrag(e, false)}
      onPointerCancel={e => finishDrag(e, true)}
      onClickCapture={handleClickCapture}
      onKeyDown={handleKeyDown}
    >
      <span
        ref={thumbRef}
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
              if (!itemDisabled && !suppressClickRef.current) onValueChange(option.id)
            }}
          >
            {option.icon}
            {option.label ? <span>{option.label}</span> : null}
          </button>
        )
      })}
      <div
        ref={overlayRef}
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
