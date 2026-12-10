import type { ObjectDirective } from 'vue'
import { observePreference } from '../motion-ripple/motion-preference.ts'

type MaterialElement = HTMLElement & { updateComplete?: Promise<boolean> }
interface FieldBinding {
  style: HTMLStyleElement
  searchStyle?: HTMLStyleElement
  stopMotion?: () => void
}
const bindings = new WeakMap<HTMLElement, FieldBinding>()

const fieldStyles = `
  .active-indicator {
    inset: 0;
    border-radius: inherit;
    overflow: clip;
  }
  .active-indicator::after {
    opacity: 1;
    transform: scaleX(0);
    transition: transform 250ms cubic-bezier(.19, 1, .22, 1);
  }
  .focused .active-indicator::after {
    transform: scaleX(1);
  }
  .background {
    box-shadow: var(--dk-filled-surface-inset-shadow, none);
  }
`

// Material's icon-size token makes the trailing slot square. Search actions need
// their intrinsic width so adding a clear button leaves the search button in place.
const searchStyles = `
  :host(.dk-field__md--search) [has-end] .icon.trailing {
    width: max-content;
  }
  :host(.dk-field__md--search) .icon.trailing ::slotted(.dk-field__trailing) {
    position: static;
  }
  :host(.dk-field__md--search) [has-end] input::-webkit-search-cancel-button {
    display: none;
    appearance: none;
  }
`

// Material Web 2.5 gives the indicator no public clipping or animation part.
// Clip only this decoration, so supporting text, trailing actions and menus can overflow.
export const vFilledFieldShape: ObjectDirective<MaterialElement> = {
  async mounted(host) {
    if (!host.matches('md-filled-text-field, md-filled-select')) return
    const registry = host.ownerDocument.defaultView?.customElements
    if (!registry) return
    const style = host.ownerDocument.createElement('style')
    const binding: FieldBinding = { style }
    bindings.set(host, binding)
    await registry.whenDefined(host.localName)
    await host.updateComplete
    const field = host.shadowRoot?.querySelector<MaterialElement>('md-filled-field')
    if (!field) return
    await field.updateComplete
    const root = field.shadowRoot
    if (!root || bindings.get(host) !== binding) return
    if (host.localName === 'md-filled-text-field') {
      binding.searchStyle = host.ownerDocument.createElement('style')
      binding.searchStyle.textContent = searchStyles
      host.shadowRoot!.append(binding.searchStyle)
    }
    root.append(style)
    binding.stopMotion = observePreference(host.ownerDocument, reduced => {
      // Material skips its Web Animations label transition when either label has no layout box.
      style.textContent = reduced ? fieldStyles + '.label.hidden { display: none; }' : fieldStyles
      if (reduced) root.querySelector('.label.floating')?.getAnimations().forEach(animation => animation.finish())
    })
  },
  beforeUnmount(host) {
    const binding = bindings.get(host)
    binding?.stopMotion?.()
    binding?.searchStyle?.remove()
    binding?.style.remove()
    bindings.delete(host)
  },
}
