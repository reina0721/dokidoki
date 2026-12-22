import { isReducedMotionPreferred } from './ripple.ts'

export interface ThemeTransitionOrigin {
  readonly x: number
  readonly y: number
}

const TRANSITION_LOCK_CSS = `
*,
*::before,
*::after {
  -webkit-transition: none !important;
  transition: none !important;
}

::view-transition {
  pointer-events: none !important;
}

::view-transition-group(root),
::view-transition-old(root),
::view-transition-new(root),
::view-transition-old(*),
::view-transition-new(*) {
  animation: none !important;
  transition: none !important;
  mix-blend-mode: normal !important;
}
`

function lockAllCssTransitions(doc: Document): () => void {
  if (typeof CSSStyleSheet !== 'undefined' && Array.isArray(doc.adoptedStyleSheets)) {
    try {
      const sheet = new CSSStyleSheet()
      sheet.replaceSync(TRANSITION_LOCK_CSS)
      doc.adoptedStyleSheets = [...doc.adoptedStyleSheets, sheet]
      return () => {
        doc.adoptedStyleSheets = doc.adoptedStyleSheets.filter(s => s !== sheet)
      }
    } catch {
      // Fallback to <style> injection below
    }
  }

  const styleEl = doc.createElement('style')
  styleEl.setAttribute('data-dkf-vt-lock', 'true')
  styleEl.textContent = TRANSITION_LOCK_CSS
  doc.head.appendChild(styleEl)
  return () => {
    styleEl.remove()
  }
}

/**
 * KIRAKIRA-Cerasus asymmetric circular Day/Night ViewTransition with dual anti-flash locks:
 * 1. Injects a global `transition: none !important` stylesheet prior to `startViewTransition`
 *    and forces synchronous style/layout flush inside `update` so buttons, tabs, and inputs
 *    never lag in bright white inside the dark circle.
 * 2. Uses `fill: 'forwards'` on pseudo-element `clipPath` + `zIndex` WAAPI animations and waits
 *    for `vt.finished` + 1 rAF before releasing the transition lock, eliminating end-frame secondary flash.
 */
export async function runThemeCircleViewTransition(
  toDark: boolean,
  applyDomChange: () => void,
  origin?: ThemeTransitionOrigin,
): Promise<void> {
  if (typeof document === 'undefined' || typeof window === 'undefined') {
    applyDomChange()
    return
  }

  const doc = document
  const root = doc.documentElement
  const startVT = (doc as Document & {
    startViewTransition?: (cb: () => void) => { ready: Promise<void>; finished: Promise<void> }
  }).startViewTransition

  if (!startVT || isReducedMotionPreferred(doc)) {
    const unlock = lockAllCssTransitions(doc)
    applyDomChange()
    void root.offsetHeight
    requestAnimationFrame(() => unlock())
    return
  }

  const vw = window.innerWidth
  const vh = window.innerHeight
  const x = origin?.x ?? vw / 2
  const y = origin?.y ?? vh / 2
  const endRadius = Math.hypot(Math.max(x, vw - x), Math.max(y, vh - y))

  const unlock = lockAllCssTransitions(doc)
  let released = false
  const safeRelease = () => {
    if (released) return
    released = true
    requestAnimationFrame(() => {
      unlock()
    })
  }

  try {
    const vt = startVT.call(doc, () => {
      applyDomChange()
      // Force synchronous style resolution before the browser snapshots ::view-transition-new(root)
      void root.offsetHeight
      void getComputedStyle(root).backgroundColor
    })

    await vt.ready

    const isSpread = !toDark
    const circleFrames = isSpread
      ? [`circle(0px at ${x}px ${y}px)`, `circle(${endRadius}px at ${x}px ${y}px)`]
      : [`circle(${endRadius}px at ${x}px ${y}px)`, `circle(0px at ${x}px ${y}px)`]

    const topPseudo = isSpread ? '::view-transition-new(root)' : '::view-transition-old(root)'
    const bottomPseudo = isSpread ? '::view-transition-old(root)' : '::view-transition-new(root)'

    const bottomPin = root.animate(
      { zIndex: ['1', '1'] },
      { duration: 340, fill: 'forwards', pseudoElement: bottomPseudo },
    )
    const clipAnim = root.animate(
      {
        clipPath: circleFrames,
        zIndex: ['2147483647', '2147483647'],
      },
      {
        duration: 340,
        easing: 'cubic-bezier(0.75, 0, 0, 1)',
        fill: 'forwards',
        pseudoElement: topPseudo,
      },
    )

    await Promise.all([clipAnim.finished, bottomPin.finished, vt.finished])
  } catch {
    // Gracefully absorb aborted transition on rapid double-click
  } finally {
    safeRelease()
  }
}
