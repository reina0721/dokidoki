import type { Directive } from 'vue'
import { attachRippleEngine, type RippleOptions } from './ripple-engine.ts'

export type RippleDirectiveBindingValue = boolean | RippleOptions | undefined
type RippleBindingValue = RippleDirectiveBindingValue

interface RippleElement extends HTMLElement {
  __dkRippleCleanup?: () => void
  __dkRippleOpts?: RippleOptions
}

function parseBinding(val: RippleBindingValue): RippleOptions {
  if (val === false) return { disabled: true }
  if (val === true || val === undefined) return { disabled: false }
  return val
}

export const vRipple: Directive<RippleElement, RippleBindingValue> = {
  mounted(el, binding) {
    el.__dkRippleOpts = parseBinding(binding.value)
    el.__dkRippleCleanup = attachRippleEngine(el, () => el.__dkRippleOpts ?? {})
  },
  updated(el, binding) {
    el.__dkRippleOpts = parseBinding(binding.value)
    el.classList.toggle('dk-ripple-host--unbounded', Boolean(el.__dkRippleOpts.unbounded))
  },
  beforeUnmount(el) {
    el.__dkRippleCleanup?.()
    delete el.__dkRippleCleanup
    delete el.__dkRippleOpts
  },
}
