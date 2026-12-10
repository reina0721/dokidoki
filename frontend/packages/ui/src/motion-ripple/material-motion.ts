import type { ObjectDirective } from 'vue'

import { observePreference } from './motion-preference.ts'
import { trackPress } from './press.ts'

const bindings = new WeakMap<HTMLElement, () => void>()
const sheets = new WeakMap<Document, CSSStyleSheet>()

// Material 2.5 exposes quick mode for overlays, but no timing token for its
// ripple, tab indicator or internal transitions. Reuse the original pressed
// layer so disabled controls and keyboard feedback retain Material semantics.
function reducedMotionSheet(doc: Document) {
  let sheet = sheets.get(doc)
  if (sheet) return sheet
  sheet = new CSSStyleSheet()
  sheet.replaceSync(`
    :host, *, *::before, *::after {
      transition-duration: 0s !important;
      animation-duration: 0s !important;
      animation-iteration-count: 1 !important;
    }
    :host(md-ripple) .surface::after {
      inset: 0 !important;
      width: 100% !important;
      height: 100% !important;
      transform: none !important;
      background: var(--md-ripple-pressed-color, currentColor) !important;
    }
    :host(md-secondary-tab) .indicator { transform: none !important; }
  `)
  sheets.set(doc, sheet)
  return sheet
}

export const vMaterialMotion: ObjectDirective<HTMLElement> = {
  beforeMount(host, binding) {
    let revision = 0
    const activeRoots = new Set<ShadowRoot>()
    const doc = host.ownerDocument
    let sheet: CSSStyleSheet | undefined
    const stopPress = binding.arg === 'button' ? trackPress(host) : undefined

    function clear() {
      revision++
      for (const root of activeRoots) {
        root.adoptedStyleSheets = root.adoptedStyleSheets.filter(item => item !== sheet)
      }
      activeRoots.clear()
    }

    async function apply(element: HTMLElement, current: number) {
      const registry = doc.defaultView?.customElements
      if (!registry) return
      await registry.whenDefined(element.localName)
      if (current !== revision) return
      await (element as HTMLElement & { updateComplete?: Promise<boolean> }).updateComplete
      const root = element.shadowRoot
      if (current !== revision || !root || activeRoots.has(root)) return
      sheet ??= reducedMotionSheet(doc)
      root.adoptedStyleSheets = [...root.adoptedStyleSheets, sheet]
      activeRoots.add(root)
      for (const child of root.querySelectorAll<HTMLElement>('*')) {
        if (child.localName.startsWith('md-')) void apply(child, current)
      }
    }

    const stop = observePreference(doc, reduced => {
      if (host.matches('md-dialog, md-filled-select')) host.toggleAttribute('quick', reduced)
      clear()
      if (reduced) void apply(host, revision)
    })
    bindings.set(host, () => { stopPress?.(); stop(); clear() })
  },
  beforeUnmount(host) {
    bindings.get(host)?.()
    bindings.delete(host)
  },
}
