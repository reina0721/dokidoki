import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DkAvatar from '../components/DkAvatar.vue'
import DkButton from '../components/DkButton.vue'
import DkDataTable from '../components/DkDataTable.vue'
import DkAsyncBoundary from '../feedback/DkAsyncBoundary.vue'
import DkBanner from '../feedback/DkBanner.vue'
import DkLinearProgress from '../feedback/DkLinearProgress.vue'
import DkSkeleton from '../feedback/DkSkeleton.vue'
import DkGrid from '../layout/DkGrid.vue'
import DkSection from '../layout/DkSection.vue'
import DkStack from '../layout/DkStack.vue'
import DkCellMeta from '../typography/DkCellMeta.vue'
import DkCodeBlock from '../typography/DkCodeBlock.vue'
import DkKbd from '../typography/DkKbd.vue'
import DkKeyValue from '../typography/DkKeyValue.vue'
import DkText from '../typography/DkText.vue'
import DkRouteProgress from './DkRouteProgress.vue'
import DkStageTransition from './DkStageTransition.vue'

describe('7-Layer Design System typography, layout, motion, and async feedback primitives', () => {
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

      await wrapper.setProps({ active: true })
      vi.advanceTimersByTime(40)
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)
      await wrapper.setProps({ active: false })
      vi.advanceTimersByTime(200)
      expect(wrapper.find('.dk-route-progress').exists()).toBe(false)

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

  it('holds DkLinearProgress for minDwellMs and completes with smooth fade-out even on 15ms fast refreshes', async () => {
    vi.useFakeTimers()
    try {
      document.documentElement.dataset.reducedMotion = 'false'
      const wrapper = mount(DkLinearProgress, {
        props: { active: false, minDwellMs: 220, completeMs: 170 },
      })
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(false)

      await wrapper.setProps({ active: true })
      expect(wrapper.find('.dk-linear-progress').attributes('data-phase')).toBe('running')

      // Request resolves after only 15ms: progress does NOT vanish abruptly on frame 1
      vi.advanceTimersByTime(15)
      await wrapper.setProps({ active: false })
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(true)
      expect(wrapper.find('.dk-linear-progress').attributes('data-phase')).toBe('running')

      // Reaches minDwellMs -> enters completing sweep
      vi.advanceTimersByTime(210)
      await wrapper.vm.$nextTick()
      expect(wrapper.find('.dk-linear-progress').attributes('data-phase')).toBe('completing')

      // Completes fade-out -> unmounts cleanly
      vi.advanceTimersByTime(180)
      await wrapper.vm.$nextTick()
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('never pops fake skeletons when refreshing an already-resolved empty table (total: 0)', async () => {
    vi.useFakeTimers()
    try {
      document.documentElement.dataset.reducedMotion = 'false'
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
          emptyTitle: 'No wiki entries',
        },
      })

      // 1. True cold boot (never resolved yet): 6 column-aligned skeleton rows
      expect(wrapper.findAll('.dk-table__skeleton-row')).toHaveLength(6)
      expect(wrapper.findAll('.dk-table__skeleton-row')[0]!.findAll('.dk-table__td')).toHaveLength(5)
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(false)

      // 2. Cold boot resolves to 0 records (total: 0) -> EmptyState shown
      await wrapper.setProps({
        rows: [],
        loading: false,
        pageMeta: { page: 1, pageSize: 20, total: 0, hasMore: false },
      })
      expect(wrapper.findAll('.dk-table__skeleton-row')).toHaveLength(0)
      expect(wrapper.text()).toContain('No wiki entries')

      // 3. Operator clicks Refresh on empty table -> EmptyState stays stable, ZERO skeletons pop over total: 0!
      await wrapper.setProps({ loading: true })
      expect(wrapper.findAll('.dk-table__skeleton-row')).toHaveLength(0)
      expect(wrapper.find('.dk-table__header').exists()).toBe(false)
      expect(wrapper.text()).toContain('No wiki entries')
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(true)

      // 4. Warm page transition with retained rows: linear progress in sticky header + inert stale rowgroup
      await wrapper.setProps({
        rows: [{ id: '1', uid: 1, username: 'alice', status: 'ok' }],
        loading: true,
        stale: true,
        pageMeta: { page: 1, pageSize: 20, total: 1, hasMore: false },
      })
      expect(wrapper.find('.dk-table__skeleton-row').exists()).toBe(false)
      expect(wrapper.find('.dk-table__header .dk-linear-progress').exists()).toBe(true)
      const body = wrapper.find('.dk-table__body')
      expect(body.classes()).toContain('dk-table__body--stale')
      expect(body.attributes('inert')).toBeDefined()

      // 5. Settled state: rowgroup unlocks immediately and progress sweeps out cleanly
      await wrapper.setProps({ loading: false, stale: false })
      expect(wrapper.find('.dk-table__body').classes()).not.toContain('dk-table__body--stale')
      expect(wrapper.find('.dk-table__body').attributes('inert')).toBeUndefined()
      vi.advanceTimersByTime(420)
      await wrapper.vm.$nextTick()
      expect(wrapper.find('.dk-linear-progress').exists()).toBe(false)
    } finally {
      vi.useRealTimers()
    }
  })

  it('orchestrates DkAsyncBoundary across cold skeleton, empty warm refresh, and ready content', async () => {
    const wrapper = mount(DkAsyncBoundary, {
      props: {
        loading: true,
        empty: true,
        hasData: false,
        resolved: false,
        emptyTitle: 'Nothing queued',
      },
      slots: { default: '<p class="ready-payload">42 items</p>' },
    })
    expect(wrapper.find('.dk-skeleton-queue').exists()).toBe(true)

    await wrapper.setProps({ loading: false, resolved: true })
    expect(wrapper.find('.dk-skeleton-queue').exists()).toBe(false)
    expect(wrapper.text()).toContain('Nothing queued')

    // Warm refresh on resolved empty boundary keeps EmptyState instead of flashing skeleton
    await wrapper.setProps({ loading: true })
    expect(wrapper.find('.dk-skeleton-queue').exists()).toBe(false)
    expect(wrapper.text()).toContain('Nothing queued')

    await wrapper.setProps({ loading: false, empty: false, hasData: true })
    expect(wrapper.find('.ready-payload').text()).toBe('42 items')
  })

  it('renders L2 typography, L3 layout, L5 banner, and L6 optical button/avatar primitives cleanly', () => {
    expect(mount(DkSkeleton, { props: { variant: 'queue' } }).attributes('aria-hidden')).toBe('true')
    expect(mount(DkText, { props: { variant: 'card-title', tabular: true }, slots: { default: 'Title' } }).text()).toBe('Title')
    expect(mount(DkCellMeta, { props: { primary: 'Entry A', secondary: 'wiki-a', monoSecondary: true } }).text()).toContain('wiki-a')
    expect(mount(DkKeyValue, { props: { items: [{ key: 'rev', label: 'Revision', value: 'r12', mono: true }] } }).text()).toContain('r12')
    expect(mount(DkCodeBlock, { props: { code: 'diff --git' } }).text()).toContain('diff --git')
    expect(mount(DkKbd, { slots: { default: 'Ctrl K' } }).text()).toBe('Ctrl K')
    expect(mount(DkStack, { props: { gap: 'md' }, slots: { default: '<span>A</span>' } }).classes()).toContain('dk-stack--gap-md')
    expect(mount(DkGrid, { props: { cols: 2 }, slots: { default: '<span>1</span>' } }).classes()).toContain('dk-grid--cols-2')
    expect(mount(DkSection, { props: { title: 'Governance', busy: true } }).find('.dk-linear-progress').exists()).toBe(true)
    expect(mount(DkBanner, { props: { tone: 'warning', title: 'Stale base' } }).text()).toContain('Stale base')
    expect(mount(DkAvatar, { props: { name: 'Sakura' } }).text()).toBe('S')

    // Optical icon size parity: sm button keeps 14px in both normal and loading states
    const normalBtn = mount(DkButton, { props: { size: 'sm', icon: 'check', loading: false }, slots: { default: 'Save' } })
    const loadingBtn = mount(DkButton, { props: { size: 'sm', icon: 'check', loading: true }, slots: { default: 'Save' } })
    expect(normalBtn.find('svg').attributes('width')).toBe('14')
    expect(loadingBtn.find('svg').attributes('width')).toBe('14')
  })
})
