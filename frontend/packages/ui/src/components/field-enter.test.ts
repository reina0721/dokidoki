import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DkField from './DkField.vue'

function pressEnter(listener?: () => void, composing = false, type: 'text' | 'textarea' = 'text') {
  const field = mount(DkField, { props: { type }, attrs: listener ? { onEnter: listener } : {} })
  const input = document.createElement(type === 'textarea' ? 'textarea' : 'input')
  field.get('md-filled-text-field').element.appendChild(input)
  const key = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true, bubbles: true, composed: true, isComposing: composing })
  input.dispatchEvent(key)
  field.unmount()
  return key.defaultPrevented
}

describe('field Enter and implicit activation', () => {
  it('consumes the native default when Enter invokes a supplied action', () => {
    const action = vi.fn()
    expect(pressEnter(action)).toBe(true)
    expect(action).toHaveBeenCalledTimes(1)
  })
  it('preserves the native submit default without a listener and the IME and textarea defaults', () => {
    expect(pressEnter()).toBe(false)
    const action = vi.fn()
    expect(pressEnter(action, true)).toBe(false)
    expect(pressEnter(action, false, 'textarea')).toBe(false)
    expect(action).not.toHaveBeenCalled()
  })
})
