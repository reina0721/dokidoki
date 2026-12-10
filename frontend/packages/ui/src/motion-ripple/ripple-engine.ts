import './ripple.css'
import { observePreference } from './motion-preference.ts'
import { trackPress } from './press.ts'

export const DK_EASINGS = {
  outMax: 'cubic-bezier(0, 1, 0, 1)',
  outSmooth: 'cubic-bezier(0.16, 1, 0.3, 1)',
  inOutSmooth: 'cubic-bezier(0.4, 0, 0.2, 1)',
  exit: 'cubic-bezier(0.3, 0, 1, 1)',
} as const

export interface RippleOptions {
  disabled?: boolean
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

function cancelAnimation(animation: Animation | undefined) {
  if (!animation) return
  void animation.finished.catch(() => {})
  animation.cancel()
}

export function attachRippleEngine(el: HTMLElement, getOptions: () => RippleOptions): () => void {
  el.setAttribute('data-dk-ripple-host', '')

  let clip: HTMLSpanElement | undefined
  let wave: HTMLSpanElement | undefined
  let expansion: Animation | undefined
  let fade: Animation | undefined
  let cleanupTimer: ReturnType<typeof setTimeout> | undefined
  let stopPreference: (() => void) | undefined
  let restorePosition: (() => void) | undefined
  let reduced = false
  let released = false

  function clear() {
    stopPreference?.()
    stopPreference = undefined
    clearTimeout(cleanupTimer)
    cancelAnimation(expansion)
    cancelAnimation(fade)
    expansion = undefined
    fade = undefined
    clip?.remove()
    restorePosition?.()
    restorePosition = undefined
    clip = undefined
    wave = undefined
  }

  function setStaticPress() {
    if (!wave) return
    cancelAnimation(expansion)
    expansion = undefined
    wave.classList.add('dk-ripple-wave--static')
    wave.style.inset = '0'
    wave.style.width = '100%'
    wave.style.height = '100%'
    wave.style.borderRadius = 'inherit'
  }

  function spawn(event: PointerEvent | KeyboardEvent) {
    const options = getOptions()
    const rect = el.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    clear()
    released = false
    const style = getComputedStyle(el)
    if (style.position === 'static') {
      const value = el.style.position, priority = el.style.getPropertyPriority('position')
      el.style.setProperty('position', 'relative', 'important')
      restorePosition = () => {
        if (el.style.position === 'relative' && el.style.getPropertyPriority('position') === 'important') {
          el.style.setProperty('position', value, priority)
        }
      }
    }
    const opacity = Number.parseFloat(style.getPropertyValue('--dk-ripple-opacity')) || 0.14
    clip = el.ownerDocument.createElement('span')
    clip.className = 'dk-ripple-clip'
    clip.setAttribute('aria-hidden', 'true')
    wave = el.ownerDocument.createElement('span')
    wave.className = 'dk-ripple-wave'
    wave.style.opacity = String(opacity)
    if (options.color) wave.style.backgroundColor = options.color
    clip.append(wave)
    el.append(clip)
    stopPreference = observePreference(el.ownerDocument, active => {
      reduced = active
      if (active) {
        if (released) clear()
        else setStaticPress()
      }
    })
    if (reduced) return

    const atPointer = !options.centered && 'clientX' in event
    const width = el.clientWidth || rect.width, height = el.clientHeight || rect.height
    const x = atPointer ? Math.min(width, Math.max(0, (event.clientX - rect.left) * (el.offsetWidth || rect.width) / rect.width - el.clientLeft)) : width / 2
    const y = atPointer ? Math.min(height, Math.max(0, (event.clientY - rect.top) * (el.offsetHeight || rect.height) / rect.height - el.clientTop)) : height / 2
    const radius = Math.hypot(Math.max(x, width - x), Math.max(y, height - y))
    wave.style.width = wave.style.height = (radius * 2) + 'px'
    wave.style.left = (x - radius) + 'px'
    wave.style.top = (y - radius) + 'px'
    const duration = options.enterDurationMs ?? (Number.parseFloat(style.getPropertyValue('--dk-ripple-enter-duration')) || 420)
    expansion = wave.animate?.([{ transform: 'scale(0)' }, { transform: 'scale(1)' }], {
      duration, easing: DK_EASINGS.outMax, fill: 'forwards',
    })
  }

  function release() {
    if (!wave || released) return
    released = true
    if (reduced || typeof wave.animate !== 'function') {
      clear()
      return
    }
    const duration = getOptions().exitDurationMs ??
      (Number.parseFloat(getComputedStyle(el).getPropertyValue('--dk-ripple-exit-duration')) || 220)
    const ending = wave
    fade = ending.animate([{ opacity: ending.style.opacity }, { opacity: 0 }], {
      duration, easing: DK_EASINGS.exit, fill: 'forwards',
    })
    const finish = () => { if (wave === ending) clear() }
    fade.onfinish = finish
    cleanupTimer = setTimeout(finish, duration + 60)
  }

  const stop = trackPress(el, { disabled: () => getOptions().disabled, start: spawn, end: release })
  return () => {
    stop()
    clear()
    el.removeAttribute('data-dk-ripple-host')
  }
}
