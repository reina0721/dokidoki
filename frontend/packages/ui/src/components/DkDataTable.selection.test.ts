import { mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import DkCheckbox from './DkCheckbox.vue'
import DkDataTable from './DkDataTable.vue'

it('names the page selector and each virtual row selector by its stable key', async () => {
  const height = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(240)
  const table = mount(DkDataTable, {
    attachTo: document.body,
    global: { stubs: { DkCheckbox: true } },
    props: {
      rows: [{ id: 'case-a' }, { id: 'case-b' }],
      columns: [{ key: 'id', label: 'Case' }],
      selectable: true,
    },
  })
  try {
    await vi.waitFor(() => expect(table.findAllComponents(DkCheckbox)).toHaveLength(3))
    expect(table.findAllComponents(DkCheckbox).map(control => control.props('ariaLabel'))).toEqual([
      'Select all rows on this page', 'Select row case-a', 'Select row case-b',
    ])
  } finally {
    table.unmount()
    height.mockRestore()
  }
})
