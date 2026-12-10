import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import DkButton from '../components/DkButton.vue'
import DkCheckbox from '../components/DkCheckbox.vue'
import DkField from '../components/DkField.vue'
import DkIconButton from '../components/DkIconButton.vue'
import DkSelect from '../components/DkSelect.vue'
import DkSwitch from '../components/DkSwitch.vue'
import DkTabs from '../components/DkTabs.vue'

describe('@dokidoki/ui @material/web boolean custom-element attribute hygiene', () => {
  it('passes readonly and maxlength using the Material field attribute names', async () => {
    const wrapper = mount(DkField, {
      props: { label: 'Email', modelValue: '', disabled: false, readonly: false, required: true, maxlength: 10 },
    })
    const el = wrapper.find('md-filled-text-field').element
    expect(el.hasAttribute('disabled')).toBe(false)
    expect(el.hasAttribute('readonly')).toBe(false)
    expect(el.getAttribute('maxlength')).toBe('10')
    expect(el.hasAttribute('error')).toBe(false)
    expect(el.hasAttribute('required')).toBe(true)

    await wrapper.setProps({ disabled: true, readonly: true, error: 'Required' })
    expect(el.hasAttribute('disabled')).toBe(true)
    expect(el.hasAttribute('readonly')).toBe(true)
    expect(el.hasAttribute('error')).toBe(true)

    await wrapper.setProps({ disabled: false, readonly: false, error: undefined })
    expect(el.hasAttribute('disabled')).toBe(false)
    expect(el.hasAttribute('readonly')).toBe(false)
    expect(el.hasAttribute('error')).toBe(false)
  })

  it('omits disabled attribute on DkButton and DkIconButton when enabled', async () => {
    const btn = mount(DkButton, {
      props: { variant: 'filled', disabled: false, loading: false },
      slots: { default: 'Sign In' },
    })
    const btnEl = btn.find('md-filled-button').element
    expect(btnEl.hasAttribute('disabled')).toBe(false)

    await btn.setProps({ loading: true })
    expect(btnEl.hasAttribute('disabled')).toBe(true)

    await btn.setProps({ loading: false })
    expect(btnEl.hasAttribute('disabled')).toBe(false)

    const iconBtn = mount(DkIconButton, {
      props: { icon: 'x', label: 'Close', disabled: false },
    })
    expect(iconBtn.find('md-icon-button').element.hasAttribute('disabled')).toBe(false)
  })

  it('omits false boolean attributes on DkCheckbox and DkSwitch', async () => {
    const cb = mount(DkCheckbox, {
      props: { modelValue: false, indeterminate: false, disabled: false },
    })
    const cbEl = cb.find('md-checkbox').element
    expect(cbEl.hasAttribute('checked')).toBe(false)
    expect(cbEl.hasAttribute('indeterminate')).toBe(false)
    expect(cbEl.hasAttribute('disabled')).toBe(false)

    await cb.setProps({ modelValue: true })
    expect(cbEl.hasAttribute('checked')).toBe(true)
    await cb.setProps({ modelValue: false })
    expect(cbEl.hasAttribute('checked')).toBe(false)

    const sw = mount(DkSwitch, {
      props: { modelValue: false, disabled: false },
    })
    const swEl = sw.find('md-switch').element
    expect(swEl.hasAttribute('selected')).toBe(false)
    expect(swEl.hasAttribute('disabled')).toBe(false)

    await sw.setProps({ modelValue: true })
    expect(swEl.hasAttribute('selected')).toBe(true)
  })
})

describe('Material selection controls', () => {
  it('preserves the empty select option, disabled options and localized selected text', async () => {
    const wrapper = mount(DkSelect, {
      attachTo: document.body,
      props: {
        modelValue: 'a', placeholder: 'All', label: 'Filter',
        options: [{ value: 'a', label: 'Apple' }, { value: 'b', label: 'Banana', disabled: true }],
      },
    })
    const select = wrapper.get('md-filled-select')
    expect(select.attributes('label')).toBe('Filter')
    expect(select.attributes('display-text')).toBe('Apple')
    expect(wrapper.findAll('md-select-option').map(opt => opt.text())).toEqual(['All', 'Apple', 'Banana'])
    expect(wrapper.findAll('md-select-option')[2]!.attributes()).toHaveProperty('disabled')
    await wrapper.setProps({ options: [{ value: 'a', label: '苹果' }] })
    expect(select.attributes('display-text')).toBe('苹果')
    await wrapper.setProps({ modelValue: '' })
    expect(select.attributes('display-text')).toBe('All')
    await wrapper.setProps({ options: [{ value: '', label: 'Any' }] })
    expect(wrapper.findAll('md-select-option')).toHaveLength(1)
    expect(select.attributes('display-text')).toBe('Any')
    wrapper.unmount()
  })

  it('maps active tab IDs to Material indices when the tab order changes', async () => {
    const a = { id: 'a', label: 'First' }
    const b = { id: 'b', label: 'Second', badge: 0 }
    const wrapper = mount(DkTabs, { props: { items: [a, b], modelValue: 'b' } })
    const tabs = wrapper.get('md-tabs')
    expect(tabs.attributes('active-tab-index')).toBe('1')
    expect(wrapper.findAll('md-secondary-tab')[1]!.text()).toContain('0')
    await wrapper.setProps({ items: [b, a] })
    expect(tabs.attributes('active-tab-index')).toBe('0')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    await wrapper.setProps({ modelValue: 'removed' })
    await wrapper.findAll('md-secondary-tab')[0]!.trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([['b']])
  })
})
