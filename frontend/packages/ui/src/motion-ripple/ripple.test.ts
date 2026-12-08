import { describe, expect, it, vi } from 'vitest'
import { attachRippleEngine, isReducedMotionActive } from './ripple-engine.ts'

describe('@dokidoki/ui KIRAKIRA v-ripple engine', () => {
  it('spawns a single wave on pointerdown and removes DOM nodes cleanly on pointerup (zero idle residue)', async () => {
    vi.useFakeTimers()
    try {
      const el = document.createElement('button')
      el.getBoundingClientRect = () => ({
        left: 0,
        top: 0,
        right: 120,
        bottom: 40,
        width: 120,
        height: 40,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      })
      document.body.appendChild(el)

      const detach = attachRippleEngine(el, () => ({ exitDurationMs: 120 }))
      expect(el.querySelectorAll('.dk-ripple-wave')).toHaveLength(0)

      el.dispatchEvent(new PointerEvent('pointerdown', { button: 0, clientX: 40, clientY: 20 }))
      expect(el.querySelectorAll('.dk-ripple-wave')).toHaveLength(1)

      el.dispatchEvent(new PointerEvent('pointerup', { button: 0 }))
      await vi.advanceTimersByTimeAsync(800)
      expect(el.querySelectorAll('.dk-ripple-wave')).toHaveLength(0)

      detach()
      el.remove()
    } finally {
      vi.useRealTimers()
    }
  })

  it('respects document data-reduced-motion downgrade', () => {
    document.documentElement.dataset.reducedMotion = 'true'
    expect(isReducedMotionActive()).toBe(true)
    document.documentElement.dataset.reducedMotion = 'false'
    expect(isReducedMotionActive()).toBe(false)
  })
})
