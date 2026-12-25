import { afterEach, describe, expect, it } from 'vitest'
import { reconcileOrphanedOverlayLocks } from '../composables/useOverlaySafetyGuard.ts'

describe('useOverlaySafetyGuard scroll & pointer lock invariant', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    document.body.removeAttribute('style')
    document.body.removeAttribute('data-scroll-locked')
    document.documentElement.removeAttribute('style')
  })

  it('scrubs orphaned body/html overflow and pointer-events locks when no modal surface is open', () => {
    document.body.style.overflow = 'hidden'
    document.body.style.pointerEvents = 'none'
    document.body.style.paddingRight = '15px'
    document.body.setAttribute('data-scroll-locked', '1')
    document.documentElement.style.overflow = 'hidden'

    expect(reconcileOrphanedOverlayLocks(document)).toBe(true)
    expect(document.body.style.overflow).toBe('')
    expect(document.body.style.pointerEvents).toBe('')
    expect(document.body.style.paddingRight).toBe('')
    expect(document.body.hasAttribute('data-scroll-locked')).toBe(false)
    expect(document.documentElement.style.overflow).toBe('')
  })

  it('preserves active locks while a modal dialog or drawer surface is genuinely open', () => {
    const dialog = document.createElement('div')
    dialog.setAttribute('data-dk-modal-surface', 'drawer')
    dialog.setAttribute('data-state', 'open')
    document.body.appendChild(dialog)
    document.body.style.overflow = 'hidden'

    expect(reconcileOrphanedOverlayLocks(document)).toBe(false)
    expect(document.body.style.overflow).toBe('hidden')

    dialog.setAttribute('data-state', 'closed')
    expect(reconcileOrphanedOverlayLocks(document)).toBe(true)
    expect(document.body.style.overflow).toBe('')
  })
})
