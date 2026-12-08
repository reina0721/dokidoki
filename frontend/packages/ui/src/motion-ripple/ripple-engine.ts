export const DK_EASINGS = {
  outMax: 'cubic-bezier(0, 1, 0, 1)',
  outSmooth: 'cubic-bezier(0.16, 1, 0.3, 1)',
  inOutSmooth: 'cubic-bezier(0.4, 0, 0.2, 1)',
  exit: 'cubic-bezier(0.3, 0, 1, 1)',
} as const

export interface RippleOptions {
  disabled?: boolean
  unbounded?: boolean
  centered?: boolean
  color?: string
  enterDurationMs?: number
  exitDurationMs?: number
}

export function isReducedMotionActive(): boolean {
  if (typeof document !== 'undefined' && document.documentElement.dataset.reducedMotion === 'true') {
    return true
  }
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches
  }
  return false
}

interface ActiveRipple {
  readonly wave: HTMLSpanElement
  readonly startedAt: number
  readonly expandAnim: Animation | null
  readonly enterMs: number
  released: boolean
}

const activeMap = new WeakMap<HTMLElement, Set<ActiveRipple>>()

/**
 * KIRAKIRA-tuned four-phase WAAPI ripple engine:
 * pointerdown (origin-locked rapid expansion via ease-out-max) ->
 * holding (sustained MD3 pressed state layer) ->
 * pointerup (< 140ms tap boosts remainder velocity 1.8x) ->
 * smooth opacity fade & immediate DOM cleanup (0 idle nodes).
 */
export function attachRippleEngine(el: HTMLElement, getOptions: () => RippleOptions): () => void {
  const opts0 = getOptions()
  el.classList.add('dk-ripple-host')
  if (opts0.unbounded) {
    el.classList.add('dk-ripple-host--unbounded')
  }

  const set = new Set<ActiveRipple>()
  activeMap.set(el, set)

  const spawn = (clientX: number | null, clientY: number | null) => {
    const opts = getOptions()
    if (opts.disabled) return

    const rect = el.getBoundingClientRect()
    if (rect.width === 0 && rect.height === 0) return

    const x = opts.centered || clientX === null ? rect.width / 2 : clientX - rect.left
    const y = opts.centered || clientY === null ? rect.height / 2 : clientY - rect.top

    const dx = Math.max(x, rect.width - x)
    const dy = Math.max(y, rect.height - y)
    const radius = Math.hypot(dx, dy) * 1.05
    const diameter = Math.max(radius * 2, 24)

    const wave = document.createElement('span')
    wave.className = 'dk-ripple-wave'
    wave.setAttribute('aria-hidden', 'true')
    if (opts.color) {
      wave.style.backgroundColor = opts.color
    }

    const reduced = isReducedMotionActive()
    const computedStyle = typeof getComputedStyle === 'function' ? getComputedStyle(el) : null
    const baseOpacity = Number.parseFloat(computedStyle?.getPropertyValue('--dk-ripple-opacity') || '') || 0.14

    if (reduced) {
      wave.style.left = '0'
      wave.style.top = '0'
      wave.style.width = '100%'
      wave.style.height = '100%'
      wave.style.borderRadius = 'inherit'
    } else {
      wave.style.width = `${diameter}px`
      wave.style.height = `${diameter}px`
      wave.style.left = `${x - diameter / 2}px`
      wave.style.top = `${y - diameter / 2}px`
    }

    el.appendChild(wave)

    const dynamicEnterMs =
      opts.enterDurationMs ??
      Math.min(520, Math.max(280, Math.round(220 + radius * 1.1)))

    let expandAnim: Animation | null = null
    if (typeof wave.animate === 'function') {
      expandAnim = reduced
        ? wave.animate([{ opacity: 0 }, { opacity: baseOpacity }], {
            duration: 120,
            easing: 'ease-out',
            fill: 'forwards',
          })
        : wave.animate(
            [
              { transform: 'scale(0.08)', opacity: baseOpacity * 0.7 },
              { transform: 'scale(1)', opacity: baseOpacity },
            ],
            {
              duration: dynamicEnterMs,
              easing: DK_EASINGS.outMax,
              fill: 'forwards',
            },
          )
    } else {
      wave.style.opacity = String(baseOpacity)
    }

    const record: ActiveRipple = {
      wave,
      startedAt: performance.now(),
      expandAnim,
      released: false,
      enterMs: dynamicEnterMs,
    }
    set.add(record)
  }

  const releaseAll = () => {
    const opts = getOptions()
    const exitMs = isReducedMotionActive() ? 120 : (opts.exitDurationMs ?? 220)
    const now = performance.now()

    for (const record of set) {
      if (record.released) continue
      record.released = true

      const elapsed = now - record.startedAt
      if (record.expandAnim && elapsed < 140 && record.expandAnim.playState === 'running') {
        // Fast-tap completion boost so quick clicks stay crisp without cutting off prematurely
        record.expandAnim.playbackRate = 1.8
      }

      const fadeAndCleanup = () => {
        const removeNow = () => {
          record.wave.remove()
          set.delete(record)
        }
        if (typeof record.wave.animate === 'function') {
          let cleaned = false
          const finishOnce = () => {
            if (cleaned) return
            cleaned = true
            clearTimeout(safetyTimer)
            removeNow()
          }
          const safetyTimer = setTimeout(finishOnce, exitMs + 60)
          const fadeAnim = record.wave.animate(
            [{ opacity: getComputedStyle(record.wave).opacity || '0.14' }, { opacity: 0 }],
            { duration: exitMs, easing: DK_EASINGS.exit, fill: 'forwards' },
          )
          fadeAnim.onfinish = finishOnce
          fadeAnim.oncancel = finishOnce
        } else {
          removeNow()
        }
      }

      if (record.expandAnim && record.expandAnim.playState === 'running') {
        let startedFade = false
        const triggerFade = () => {
          if (startedFade) return
          startedFade = true
          clearTimeout(expandGuard)
          fadeAndCleanup()
        }
        const remainingMs = Math.max(40, Math.round((record.enterMs - elapsed) / (elapsed < 140 ? 1.8 : 1)))
        const expandGuard = setTimeout(triggerFade, remainingMs + 40)
        record.expandAnim.finished.then(triggerFade, triggerFade)
      } else {
        fadeAndCleanup()
      }
    }
  }

  const onPointerDown = (ev: PointerEvent) => {
    if (ev.button !== 0 && ev.pointerType === 'mouse') return
    spawn(ev.clientX, ev.clientY)
  }

  const onKeyDown = (ev: KeyboardEvent) => {
    if ((ev.key === 'Enter' || ev.key === ' ') && !ev.repeat) {
      spawn(null, null)
    }
  }

  el.addEventListener('pointerdown', onPointerDown)
  el.addEventListener('pointerup', releaseAll)
  el.addEventListener('pointercancel', releaseAll)
  el.addEventListener('pointerleave', releaseAll)
  el.addEventListener('keydown', onKeyDown)
  el.addEventListener('keyup', releaseAll)
  el.addEventListener('blur', releaseAll)

  return () => {
    el.removeEventListener('pointerdown', onPointerDown)
    el.removeEventListener('pointerup', releaseAll)
    el.removeEventListener('pointercancel', releaseAll)
    el.removeEventListener('pointerleave', releaseAll)
    el.removeEventListener('keydown', onKeyDown)
    el.removeEventListener('keyup', releaseAll)
    el.removeEventListener('blur', releaseAll)
    for (const record of set) {
      record.expandAnim?.cancel()
      record.wave.remove()
    }
    set.clear()
    activeMap.delete(el)
  }
}
