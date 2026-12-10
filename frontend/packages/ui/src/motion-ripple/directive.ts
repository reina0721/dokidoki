import type { Directive } from 'vue'
import { attachRippleEngine, type RippleOptions } from './ripple-engine.ts'

export type RippleDirectiveBindingValue = boolean | RippleOptions | undefined

interface RippleBinding {
  options: RippleOptions
  detach: () => void
}

const hosts = new WeakMap<HTMLElement, RippleBinding>()

function detach(el: HTMLElement) {
  hosts.get(el)?.detach()
  hosts.delete(el)
}

function update(el: HTMLElement, value: RippleDirectiveBindingValue) {
  if (value === false || (typeof value === 'object' && value.disabled)) {
    detach(el)
    return
  }
  const options = typeof value === 'object' ? value : {}
  const binding = hosts.get(el)
  if (binding) {
    binding.options = options
    el.classList.toggle('dk-ripple-host--unbounded', Boolean(options.unbounded))
  } else {
    const cleanup = attachRippleEngine(el, () => hosts.get(el)?.options ?? options)
    hosts.set(el, { options, detach: cleanup })
  }
}

export const vRipple: Directive<HTMLElement, RippleDirectiveBindingValue> = {
  mounted(el, binding) { update(el, binding.value) },
  updated(el, binding) { update(el, binding.value) },
  beforeUnmount: detach,
}
