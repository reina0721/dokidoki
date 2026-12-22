import { useEffect, useRef } from 'react'

export type RippleTone = 'neutral' | 'tinted' | 'success' | 'warning' | 'danger' | 'on-accent'

export interface RippleOptions {
  readonly disabled?: boolean
  readonly tone?: RippleTone
  readonly centered?: boolean
}

export interface RippleTelemetryEvent {
  readonly pointerType: string
  readonly tone: RippleTone
  readonly radiusPx: number
  readonly cancelledByScroll: boolean
  readonly timestamp: number
}

const telemetryListeners = new Set<(event: RippleTelemetryEvent) => void>()

export function subscribeRippleTelemetry(listener: (event: RippleTelemetryEvent) => void): () => void {
  telemetryListeners.add(listener)
  return () => {
    telemetryListeners.delete(listener)
  }
}

function emitRippleTelemetry(event: RippleTelemetryEvent): void {
  if (telemetryListeners.size === 0) return
  for (const listener of telemetryListeners) {
    listener(event)
  }
}

const EASE_OUT_MAX = 'cubic-bezier(0, 0, 0, 1)'
const SPREAD_DURATION_MS = 920
const FADE_DURATION_MS = 460
const TOUCH_HOLD_DELAY_MS = 70
const TOUCH_SCROLL_CANCEL_PX = 8

export function isReducedMotionPreferred(doc?: Document): boolean {
  const targetDoc = doc ?? (typeof document !== 'undefined' ? document : undefined)
  if (!targetDoc) return false
  if (targetDoc.documentElement.dataset.reducedMotion === 'true') return true
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches
  }
  return false
}

function isNestedInteractiveTarget(target: EventTarget | null, host: HTMLElement): boolean {
  if (!(target instanceof Element)) return false
  const interactive = target.closest(
    'button, a, input, select, textarea, [role="button"], [role="switch"], [role="tab"], [data-dkf-nested-action="true"]',
  )
  return Boolean(interactive && interactive !== host && host.contains(interactive))
}

function ensureRippleLayer(host: HTMLElement): HTMLElement {
  for (const child of host.children) {
    if (child instanceof HTMLElement && child.classList.contains('dkf-ripple-layer')) {
      return child
    }
  }
  const layer = host.ownerDocument.createElement('span')
  layer.className = 'dkf-ripple-layer'
  layer.setAttribute('aria-hidden', 'true')
  host.prepend(layer)
  return layer
}

function computeEnvelopeRadius(rect: DOMRect, clientX: number, clientY: number): number {
  const d1 = Math.hypot(clientX - rect.left, clientY - rect.top)
  const d2 = Math.hypot(rect.right - clientX, clientY - rect.top)
  const d3 = Math.hypot(clientX - rect.left, rect.bottom - clientY)
  const d4 = Math.hypot(rect.right - clientX, rect.bottom - clientY)
  return Math.max(d1, d2, d3, d4) + 2
}

/**
 * Attaches KIRAKIRA-Cerasus-inspired feathered multi-wave WAAPI water ripples:
 * - Expands organically from `scale(0)` -> `scale(1)` over `920ms cubic-bezier(0, 0, 0, 1)`.
 * - Does not speed-jump on release; fades smoothly over `460ms` while sustaining spread velocity.
 * - Includes a `70ms` touch scroll guard (`> 8px` cancels) so scrolling feeds on touchscreens never misfires ripples.
 * - Blocks nested child button clicks from bubbling ripples or press states onto outer cards.
 */
export function attachRipple(host: HTMLElement, options: RippleOptions = {}): () => void {
  if (options.disabled) {
    host.removeAttribute('data-dkf-ripple-host')
    host.removeAttribute('data-dkf-ripple-tone')
    delete host.dataset.dkfPressed
    return () => {}
  }

  const resolvedTone: RippleTone = options.tone ?? 'tinted'
  host.setAttribute('data-dkf-ripple-host', '')
  host.setAttribute('data-dkf-ripple-tone', resolvedTone)

  const abort = new AbortController()
  const activeWaves = new Set<HTMLElement>()
  let pendingTouchTimer: ReturnType<typeof setTimeout> | null = null
  let pendingTouchOrigin: { pointerId: number; x: number; y: number } | null = null

  const spawnWave = (clientX: number, clientY: number, pointerType: string) => {
    if (isReducedMotionPreferred(host.ownerDocument)) return
    const rect = host.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return

    const cx = options.centered ? rect.left + rect.width / 2 : clientX
    const cy = options.centered ? rect.top + rect.height / 2 : clientY
    const radius = computeEnvelopeRadius(rect, cx, cy)
    const size = radius * 2
    const left = cx - rect.left - radius
    const top = cy - rect.top - radius

    emitRippleTelemetry({
      pointerType,
      tone: resolvedTone,
      radiusPx: Math.round(radius),
      cancelledByScroll: false,
      timestamp: Date.now(),
    })

    const layer = ensureRippleLayer(host)
    const wave = host.ownerDocument.createElement('span')
    wave.className = 'dkf-ripple-wave'
    wave.style.width = `${size}px`
    wave.style.height = `${size}px`
    wave.style.left = `${left}px`
    wave.style.top = `${top}px`
    layer.appendChild(wave)
    activeWaves.add(wave)

    if (typeof wave.animate === 'function') {
      wave.animate(
        [{ transform: 'scale(0)' }, { transform: 'scale(1)' }],
        {
          duration: SPREAD_DURATION_MS,
          easing: EASE_OUT_MAX,
          fill: 'forwards',
        },
      )
    }
  }

  const fadeAllActiveWaves = () => {
    delete host.dataset.dkfPressed
    for (const wave of activeWaves) {
      if (wave.dataset.fading === 'true') continue
      wave.dataset.fading = 'true'
      activeWaves.delete(wave)
      if (typeof wave.animate === 'function') {
        const fade = wave.animate(
          [{ opacity: 1 }, { opacity: 0 }],
          {
            duration: FADE_DURATION_MS,
            easing: EASE_OUT_MAX,
            fill: 'forwards',
          },
        )
        fade.finished.then(
          () => wave.remove(),
          () => wave.remove(),
        )
      } else {
        wave.remove()
      }
    }
  }

  const cancelPendingTouch = () => {
    if (pendingTouchTimer !== null) {
      clearTimeout(pendingTouchTimer)
      pendingTouchTimer = null
    }
    pendingTouchOrigin = null
  }

  host.addEventListener(
    'pointerdown',
    (event: PointerEvent) => {
      if (event.button !== 0) return
      if (host.matches(':disabled, [disabled], [aria-disabled="true"]')) return
      if (isNestedInteractiveTarget(event.target, host)) return

      cancelPendingTouch()

      if (event.pointerType === 'touch') {
        pendingTouchOrigin = {
          pointerId: event.pointerId,
          x: event.clientX,
          y: event.clientY,
        }
        pendingTouchTimer = setTimeout(() => {
          if (!pendingTouchOrigin) return
          const { x, y } = pendingTouchOrigin
          pendingTouchTimer = null
          pendingTouchOrigin = null
          host.dataset.dkfPressed = 'true'
          spawnWave(x, y, 'touch')
        }, TOUCH_HOLD_DELAY_MS)
        return
      }

      host.dataset.dkfPressed = 'true'
      spawnWave(event.clientX, event.clientY, event.pointerType || 'mouse')
    },
    { signal: abort.signal },
  )

  host.addEventListener(
    'pointermove',
    (event: PointerEvent) => {
      if (!pendingTouchOrigin || event.pointerId !== pendingTouchOrigin.pointerId) return
      const dist = Math.hypot(event.clientX - pendingTouchOrigin.x, event.clientY - pendingTouchOrigin.y)
      if (dist > TOUCH_SCROLL_CANCEL_PX) {
        emitRippleTelemetry({
          pointerType: 'touch',
          tone: resolvedTone,
          radiusPx: 0,
          cancelledByScroll: true,
          timestamp: Date.now(),
        })
        cancelPendingTouch()
        fadeAllActiveWaves()
      }
    },
    { signal: abort.signal },
  )

  const handleRelease = (event: PointerEvent) => {
    if (pendingTouchOrigin && event.pointerId === pendingTouchOrigin.pointerId) {
      const { x, y } = pendingTouchOrigin
      cancelPendingTouch()
      if (event.type === 'pointerup') {
        spawnWave(x, y, event.pointerType || 'touch')
      }
    }
    fadeAllActiveWaves()
  }

  host.addEventListener('pointerup', handleRelease, { signal: abort.signal })
  host.addEventListener('pointerleave', fadeAllActiveWaves, { signal: abort.signal })
  host.addEventListener(
    'pointercancel',
    () => {
      cancelPendingTouch()
      fadeAllActiveWaves()
    },
    { signal: abort.signal },
  )

  return () => {
    cancelPendingTouch()
    abort.abort()
    delete host.dataset.dkfPressed
    for (const wave of activeWaves) wave.remove()
    activeWaves.clear()
  }
}

/**
 * Convenience hook binding `attachRipple` to any interactive HTML element ref cleanly.
 */
export function useRippleRef<T extends HTMLElement = HTMLElement>(options: RippleOptions = {}) {
  const ref = useRef<T | null>(null)
  const { disabled, tone, centered } = options

  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled, tone, centered })
  }, [centered, disabled, tone])

  return ref
}
