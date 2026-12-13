import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DkDataTable from '../components/DkDataTable.vue'
import DkLinearProgress from '../feedback/DkLinearProgress.vue'
import DkSkeleton from '../feedback/DkSkeleton.vue'
import DkRouteProgress from './DkRouteProgress.vue'
import DkStageTransition from './DkStageTransition.vue'

describe('Layer 2 & Layer 3 motion and async feedback primitives', () => {
  it('computes directional stage transitions from ordered keys while keeping initial mount still', async () => {
    const order = ['overview', 'retention', 'revenue'] as const
    const wrapper = mount(DkStageTransition, {
      props: { stageKey: 'overview', order },
      slots: { default: '<p>Stage body</p>' },
    })
    expect(wrapper.find('.dk-stage').attributes('data-dk-stage-dir')).toBe('initial')

    await wrapper.setProps({ stageKey: 'revenue' })
    expect(wrapper.find('.dk-stage').attributes('data-dk-stage-dir')).toBe('forward')

    await wrapper.setProps({ stageKey: 'retention' })
    expect(wrapper.find('.dk-stage').attributes('data-dk-stage-dir')).toBe('backward')

    await wrapper.setProps({ stageKey: 'unlisted' })
    expect(wrapper.find('.dk-stage').attributes('data-dk-stage-dir')).toBe('neutral')
  })

  it('suppresses route progress bar flashes for sub-threshold navigations and sweeps on slow routes', async () => {
    vi.useFakeTimers()
    try {
      document.documentElement.dataset.reducedMotion = 'false'
      const wrapper = mount(DkRouteProgress, { props: { active: false, delayMs: 90 } })
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)

      // Fast navigation finishing in 40ms never flashes the progress bar
      await wrapper.setProps({ active: true })
      vi.advanceTimersByTime(40)
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)
      await wrapper.setProps({ active: false })
      vi.advanceTimersByTime(200)
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)

      // Slow navigation exceeding 90ms shows running phase and sweeps through completing phase
      await wrapper.setProps({ active: true })
      vi.advanceTimersByTime(100)
      await wrapper.vm.$nextTick()
      expect(wrapper.find('.dk-route-progress').attributes('data-phase')).toBe('running')

      await wrapper.setProps({ active: false })
      expect(wrapper.find('.dk-route-progress').attributes('data-phase')).toBe('completing')
      vi.advanceTimersByTime(200)
      await wrapper.vm.$nextTick()
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('renders column-aligned cold skeletons when empty and header progress + inert stale body on warm page turns', async () => {
    const columns = [
      { key: 'uid', label: 'UID', width: '96px' },
      { key: 'username', label: 'User' },
      { key: 'status', label: 'Status', align: 'right' as const },
    ]
    const wrapper = mount(DkDataTable, {
      props: {
        rows: [],
        columns,
        loading: true,
        stale: false,
        selectable: true,
        rowActionLabel: 'Inspect',
      },
    })

    // Cold load: 6 structured skeleton rows, each with action + checkbox + 3 data columns = 5 cells
    const skeletonRows = wrapper.findAll('.dk-table__skeleton-row')
    expect(skeletonRows).toHaveLength(6)
    expect(skeletonRows[0]!.findAll('.dk-table__td')).toHaveLength(5)
    expect(wrapper.findComponent(DkLinearProgress).exists()).toBe(false)

    // Warm page transition with retained rows: linear progress in sticky header + inert stale rowgroup
    await wrapper.setProps({
      rows: [{ id: '1', uid: 1, username: 'alice', status: 'ok' }],
      loading: true,
      stale: true,
    })
    expect(wrapper.find('.dk-table__skeleton-row').exists()).toBe(false)
    expect(wrapper.findComponent(DkLinearProgress).exists()).toBe(true)
    const body = wrapper.find('.dk-table__body')
    expect(body.classes()).toContain('dk-table__body--stale')
    expect(body.attributes('inert')).toBeDefined()

    // Settled state: progress disappears and rowgroup unlocks
    await wrapper.setProps({ loading: false, stale: false })
    expect(wrapper.findComponent(DkLinearProgress).exists()).toBe(false)
    expect(wrapper.find('.dk-table__body').classes()).not.toContain('dk-table__body--stale')
    expect(wrapper.find('.dk-table__body').attributes('inert')).toBeUndefined()
  })

  it('marks DkSkeleton decorative variants aria-hidden', () => {
    for (const variant of ['line', 'stat', 'detail', 'queue', 'card'] as const) {
      const w = mount(DkSkeleton, { props: { variant } })
      expect(w.attributes('aria-hidden')).toBe('true')
    }
  })
})
