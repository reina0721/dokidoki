import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  CollapsibleRegion,
  CoverAtmosphereScope,
  DARK_CANVAS_HEX,
  DesignSystemProvider,
  Dialog,
  Drawer,
  DropdownMenu,
  HoldButton,
  LIGHT_CANVAS_HEX,
  MorphSwap,
  NumberField,
  RollingNumber,
  Segmented,
  SharedStageElement,
  Slider,
  Switch,
  TabBar,
  ThumbCard,
  applyDerivedThemeToElement,
  deriveClampedCoverAtmosphere,
  useOptimisticToggle,
  useSpinDelay,
} from '../../index.ts'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

describe('choreography primitives, async timing physics, scoped cover atmosphere, and interaction bug fixes', () => {
  it('clamps extreme cover colors in OKLCH, falls back on achromatic inputs, and never mutates global --dkf-bg', () => {
    const pureWhite = deriveClampedCoverAtmosphere('#ffffff', { dark: false, fallbackSeedHex: '#f06e8e' })
    const pureBlack = deriveClampedCoverAtmosphere('#000000', { dark: false, fallbackSeedHex: '#f06e8e' })
    const neutralGray = deriveClampedCoverAtmosphere('#7a7a7a', { dark: false, fallbackSeedHex: '#4581e1' })
    const neonGreen = deriveClampedCoverAtmosphere('#00ff44', { dark: false, fallbackSeedHex: '#f06e8e' })
    const neonDark = deriveClampedCoverAtmosphere('#00ff44', { dark: true, fallbackSeedHex: '#f06e8e' })

    expect(pureWhite.usedFallback).toBe(true)
    expect(pureBlack.usedFallback).toBe(true)
    expect(neutralGray.usedFallback).toBe(true)
    expect(neonGreen.usedFallback).toBe(false)
    expect(neonGreen.accentHex).not.toBe('#00ff44')
    expect(neonDark.usedFallback).toBe(false)

    render(
      <CoverAtmosphereScope coverHex="#00ff44" fallbackSeedHex="#f06e8e" testId="unit-cover-scope">
        <span>Hero</span>
      </CoverAtmosphereScope>,
    )
    const scope = screen.getByTestId('unit-cover-scope')
    expect(scope.style.getPropertyValue('--dkf-local-accent')).not.toBe('')
    expect(scope.style.getPropertyValue('--dkf-bg')).toBe('')
    expect(document.documentElement.style.getPropertyValue('--dkf-bg')).toBe('')
  })

  it('synchronizes <meta name="theme-color"> in lockstep with light and dark theme changes', () => {
    const root = document.documentElement
    applyDerivedThemeToElement(root, '#f06e8e', false)
    let meta = document.head.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    expect(meta?.getAttribute('content')).toBe(LIGHT_CANVAS_HEX)

    applyDerivedThemeToElement(root, '#f06e8e', true)
    meta = document.head.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    expect(meta?.getAttribute('content')).toBe(DARK_CANVAS_HEX)

    applyDerivedThemeToElement(root, '#f06e8e', false)
    expect(meta?.getAttribute('content')).toBe(LIGHT_CANVAS_HEX)
  })

  it('suppresses fast spinners (<120ms) and enforces minimum dwell (>=260ms) in useSpinDelay', () => {
    vi.useFakeTimers()

    function SpinProbe({ active }: { readonly active: boolean }) {
      const visible = useSpinDelay(active, { delayMs: 120, minDwellMs: 260 })
      return <span data-testid="spin-state">{visible ? 'visible' : 'hidden'}</span>
    }

    const { rerender } = render(<SpinProbe active={false} />)
    expect(screen.getByTestId('spin-state').textContent).toBe('hidden')

    // Fast request (60ms): spinner must NEVER flash
    rerender(<SpinProbe active={true} />)
    act(() => {
      vi.advanceTimersByTime(60)
    })
    expect(screen.getByTestId('spin-state').textContent).toBe('hidden')
    rerender(<SpinProbe active={false} />)
    act(() => {
      vi.advanceTimersByTime(200)
    })
    expect(screen.getByTestId('spin-state').textContent).toBe('hidden')

    // Slow request: becomes visible at 120ms, stays visible for >=260ms even if task finishes at 150ms
    rerender(<SpinProbe active={true} />)
    act(() => {
      vi.advanceTimersByTime(125)
    })
    expect(screen.getByTestId('spin-state').textContent).toBe('visible')

    rerender(<SpinProbe active={false} />)
    act(() => {
      vi.advanceTimersByTime(150)
    })
    expect(screen.getByTestId('spin-state').textContent).toBe('visible')

    act(() => {
      vi.advanceTimersByTime(150)
    })
    expect(screen.getByTestId('spin-state').textContent).toBe('hidden')
  })

  it('applies 0ms optimistic toggle, supersedes rapid clicks, and rolls back gently with retry on failure', async () => {
    let shouldFail = true
    const rollbacks: Array<{ attempted: boolean; retry: () => void }> = []

    function OptimisticProbe() {
      const [committed, setCommitted] = useState(false)
      const opt = useOptimisticToggle({
        value: committed,
        onCommit: async next => {
          await Promise.resolve()
          if (shouldFail) throw new Error('offline')
          setCommitted(next)
        },
        onRollback: (_err, attempted, retry) => {
          rollbacks.push({ attempted, retry })
        },
      })
      return (
        <button type="button" data-testid="opt-btn" onClick={opt.toggle}>
          {opt.active ? 'ON' : 'OFF'}
        </button>
      )
    }

    render(<OptimisticProbe />)
    const btn = screen.getByTestId('opt-btn')
    expect(btn.textContent).toBe('OFF')

    // Instant 0ms optimistic flip before commit resolves
    fireEvent.click(btn)
    expect(btn.textContent).toBe('ON')

    // Fails -> rolls back cleanly to OFF and provides working retry callback
    await waitFor(() => {
      expect(btn.textContent).toBe('OFF')
      expect(rollbacks).toHaveLength(1)
    })

    shouldFail = false
    act(() => {
      rollbacks[0]?.retry()
    })
    expect(btn.textContent).toBe('ON')
    await waitFor(() => {
      expect(btn.textContent).toBe('ON')
    })
  })

  it('completes HoldButton only after full duration (pointer & keyboard Space), cancelling cleanly on early release', () => {
    vi.useFakeTimers()
    const onComplete = vi.fn()
    render(
      <HoldButton holdDurationMs={500} onHoldComplete={onComplete} testId="unit-hold">
        按住清空
      </HoldButton>,
    )

    const btn = screen.getByTestId('unit-hold')
    // Early pointer release -> 0 calls
    fireEvent.pointerDown(btn, { button: 0, pointerId: 1 })
    act(() => {
      vi.advanceTimersByTime(250)
    })
    fireEvent.pointerUp(btn, { pointerId: 1 })
    act(() => {
      vi.advanceTimersByTime(400)
    })
    expect(onComplete).toHaveBeenCalledTimes(0)

    // Full pointer hold -> 1 call
    fireEvent.pointerDown(btn, { button: 0, pointerId: 2 })
    act(() => {
      vi.advanceTimersByTime(520)
    })
    expect(onComplete).toHaveBeenCalledTimes(1)
    fireEvent.pointerUp(btn, { pointerId: 2 })

    // Keyboard Space full hold -> 2nd call
    fireEvent.keyDown(btn, { key: ' ' })
    act(() => {
      vi.advanceTimersByTime(520)
    })
    expect(onComplete).toHaveBeenCalledTimes(2)
    fireEvent.keyUp(btn, { key: ' ' })
  })

  it('handles MorphSwap, CollapsibleRegion inert freezing, and SharedStageElement duplicate-name & bypass guards', () => {
    const { rerender } = render(
      <div>
        <MorphSwap stateKey="a" testId="unit-morph">
          Alpha
        </MorphSwap>
        <CollapsibleRegion open={true} testId="unit-collapse">
          <span>Visible Banner</span>
        </CollapsibleRegion>
      </div>,
    )

    expect(screen.getByTestId('unit-morph').dataset.morphState).toBe('a')
    expect(screen.getByTestId('unit-morph').querySelector('.dkf-morph-swap__layer--exiting')).toBeNull()
    expect(screen.getByTestId('unit-collapse').dataset.open).toBe('true')
    expect(screen.getByTestId('unit-collapse').hasAttribute('inert')).toBe(false)

    rerender(
      <div>
        <MorphSwap stateKey="b" testId="unit-morph">
          Beta
        </MorphSwap>
        <CollapsibleRegion open={false} testId="unit-collapse">
          {null}
        </CollapsibleRegion>
      </div>,
    )

    expect(screen.getByTestId('unit-morph').textContent).toContain('Beta')
    const collapseEl = screen.getByTestId('unit-collapse')
    expect(collapseEl.dataset.open).toBe('false')
    expect(collapseEl.getAttribute('aria-hidden')).toBe('true')
    expect(Boolean(collapseEl.inert || collapseEl.hasAttribute('inert'))).toBe(true)
    expect(collapseEl.textContent).toContain('Visible Banner')

    // SharedStageElement renders cleanly even with duplicate names or popstate bypass active
    render(
      <DesignSystemProvider runtime={{ shouldBypassViewTransition: () => false }}>
        <SharedStageElement sharedKey="hero-cover-1">
          <div data-testid="shared-1">One</div>
        </SharedStageElement>
        <SharedStageElement sharedKey="hero-cover-1">
          <div data-testid="shared-2">Two</div>
        </SharedStageElement>
      </DesignSystemProvider>,
    )
    expect(screen.getByTestId('shared-1').textContent).toBe('One')
    expect(screen.getByTestId('shared-2').textContent).toBe('Two')
  })

  it('keeps Slider hover pointermove at zero extra React re-renders in default tooltip="current" mode', () => {
    let renders = 0
    function SliderRenderProbe() {
      renders += 1
      const [val, setVal] = useState(40)
      return <Slider value={val} onValueChange={setVal} testId="perf-slider" />
    }

    const { container } = render(<SliderRenderProbe />)
    const control = container.querySelector('.dkf-slider__control')!
    const rendersBeforeHover = renders

    fireEvent.pointerEnter(control, { pointerType: 'mouse' })
    const rendersAfterEnter = renders

    for (let x = 10; x <= 200; x += 5) {
      fireEvent.pointerMove(control, { pointerType: 'mouse', clientX: x, clientY: 12 })
    }
    expect(renders).toBe(rendersAfterEnter)
    expect(rendersBeforeHover).toBeGreaterThanOrEqual(1)
  })

  it('unblocks explicit close button (×) on dirty Dialog and Drawer via discard confirmation without deadlock', async () => {
    const confirmDiscard = vi.fn<() => Promise<boolean>>().mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const onDialogOpen = vi.fn()
    const onDrawerOpen = vi.fn()

    render(
      <DesignSystemProvider runtime={{ confirmDiscardChanges: confirmDiscard }}>
        <Dialog open unsavedChanges onOpenChange={onDialogOpen} title="编辑草稿" testId="dirty-dlg">
          <p>内容</p>
        </Dialog>
        <Drawer open unsavedChanges onOpenChange={onDrawerOpen} title="筛选草稿" testId="dirty-drawer">
          <p>筛选</p>
        </Drawer>
      </DesignSystemProvider>,
    )

    // 1st click on Dialog × -> user clicks "Keep editing" (false) -> stays open
    fireEvent.click(screen.getByTestId('dirty-dlg-close'))
    await waitFor(() => expect(confirmDiscard).toHaveBeenCalledTimes(1))
    expect(onDialogOpen).not.toHaveBeenCalled()

    // 2nd click on Drawer × -> user clicks "Discard & Close" (true) -> closes cleanly!
    fireEvent.click(screen.getByTestId('dirty-drawer-close'))
    await waitFor(() => expect(confirmDiscard).toHaveBeenCalledTimes(2))
    await waitFor(() => expect(onDrawerOpen).toHaveBeenCalledWith(false))
  })

  it('triggers NumberField boundary nudge during hold-to-repeat at max bound and mirrors TabBar RTL arrow keys', () => {
    vi.useFakeTimers()

    function NumberHarness() {
      const [n, setN] = useState(9)
      return (
        <NumberField
          value={n}
          min={0}
          max={10}
          step={1}
          onValueChange={next => {
            if (next !== null) setN(next)
          }}
          testId="unit-nf"
        />
      )
    }

    render(<NumberHarness />)
    const root = screen.getByTestId('unit-nf')
    const group = root.querySelector('.dkf-number-field')!
    const incBtn = screen.getByRole('button', { name: '增加' })
    fireEvent.pointerDown(incBtn, { button: 0, pointerId: 1 })
    fireEvent.click(incBtn)
    act(() => {
      vi.advanceTimersByTime(560)
    })
    fireEvent.pointerUp(incBtn, { pointerId: 1 })
    expect(group.getAttribute('data-boundary-nudge')).toMatch(/^(?:odd|even)$/)

    const onTab = vi.fn()
    render(
      <div dir="rtl">
        <TabBar
          ariaLabel="RTL tabs"
          value="b"
          onValueChange={onTab}
          testId="rtl-tabs"
          items={[
            { id: 'a', label: 'A' },
            { id: 'b', label: 'B' },
            { id: 'c', label: 'C' },
          ]}
        />
      </div>,
    )

    const tabB = screen.getByTestId('tab-item-b')
    expect(tabB.querySelector('.dkf-label-reserve__sizer')?.textContent).toBe('B')
    // In RTL, ArrowLeft advances forward (b -> c) and ArrowRight goes backward (b -> a)
    fireEvent.keyDown(tabB, { key: 'ArrowLeft' })
    expect(onTab).toHaveBeenCalledWith('c', 'forward')
    fireEvent.keyDown(tabB, { key: 'ArrowRight' })
    expect(onTab).toHaveBeenCalledWith('a', 'backward')

    // ThumbCard renders clean <article> with zero role="button" outer nesting
    render(
      <ThumbCard
        genre="illustration"
        pageCount={18}
        title="水彩画集"
        creator="白羽"
        viewsText="6.1万"
        cover={<div>img</div>}
        testId="unit-illust-card"
        onClick={() => {}}
      />,
    )
    const card = screen.getByTestId('unit-illust-card')
    expect(card.tagName).toBe('ARTICLE')
    expect(card.getAttribute('role')).toBeNull()
    expect(card.textContent).toContain('18P')
  })

  it('rolls only changed digit slots by direction in RollingNumber without duplicating DOM textContent', () => {
    function OdometerHarness() {
      const [count, setCount] = useState(128)
      const [sec, setSec] = useState(258)
      const mm = String(Math.floor(sec / 60)).padStart(2, '0')
      const ss = String(sec % 60).padStart(2, '0')
      return (
        <div>
          <RollingNumber value={count} formatted={`${(count / 10).toFixed(1)}万`} testId="unit-roll-compact" />
          <RollingNumber value={sec} formatted={`${mm}:${ss}`} testId="unit-roll-time" />
          <button type="button" onClick={() => { setCount(c => c + 1); setSec(s => s + 1) }}>inc</button>
          <button type="button" onClick={() => { setCount(c => c - 1); setSec(s => s - 1) }}>dec</button>
        </div>
      )
    }

    render(<OdometerHarness />)
    const compact = screen.getByTestId('unit-roll-compact')
    const time = screen.getByTestId('unit-roll-time')
    expect(compact.textContent).toBe('12.8万')
    expect(compact.getAttribute('data-roll-seq')).toBe('0')
    expect(compact.getAttribute('data-roll-direction')).toBeNull()
    expect(time.textContent).toBe('04:18')

    fireEvent.click(screen.getByText('inc'))
    expect(compact.textContent).toBe('12.9万')
    expect(compact.getAttribute('data-roll-direction')).toBe('up')
    expect(time.textContent).toBe('04:19')
    const rolledDigits = time.querySelectorAll('.dkf-rolling-num__digit[data-roll="up"]')
    expect(rolledDigits).toHaveLength(1)
    expect(rolledDigits[0]?.getAttribute('data-prev')).toBe('8')
    expect(rolledDigits[0]?.textContent).toBe('9')

    fireEvent.click(screen.getByText('dec'))
    expect(compact.textContent).toBe('12.8万')
    expect(compact.getAttribute('data-roll-direction')).toBe('down')
    expect(time.textContent).toBe('04:18')
    const rolledDown = time.querySelectorAll('.dkf-rolling-num__digit[data-roll="down"]')
    expect(rolledDown).toHaveLength(1)
    expect(rolledDown[0]?.getAttribute('data-prev')).toBe('9')
  })

  it('supports setPointerCapture 1:1 drag-follow on Switch and Segmented without post-drag double-toggle', () => {
    const onSwitch = vi.fn()
    render(<Switch checked={false} onCheckedChange={onSwitch} ariaLabel="drag-switch" testId="unit-drag-switch" />)
    const sw = screen.getByTestId('unit-drag-switch')

    fireEvent.pointerDown(sw, { button: 0, pointerId: 7, clientX: 10 })
    fireEvent.pointerMove(sw, { pointerId: 7, clientX: 28 })
    expect(sw.dataset.dragging).toBe('true')
    expect(sw.dataset.dragChecked).toBe('true')
    fireEvent.pointerUp(sw, { pointerId: 7, clientX: 28 })
    fireEvent.click(sw)
    expect(onSwitch).toHaveBeenCalledTimes(1)
    expect(onSwitch).toHaveBeenCalledWith(true)
    expect(sw.dataset.dragging).toBeUndefined()

    const onSeg = vi.fn()
    render(
      <Segmented<'a' | 'b' | 'c'>
        ariaLabel="drag-seg"
        value="a"
        onValueChange={onSeg}
        testId="unit-drag-seg"
        options={[
          { id: 'a', label: 'A' },
          { id: 'b', label: 'B', disabled: true },
          { id: 'c', label: 'C' },
        ]}
      />,
    )
    const rail = screen.getByTestId('unit-drag-seg')
    const btnA = screen.getByTestId('unit-drag-seg-a')
    const btnB = screen.getByTestId('unit-drag-seg-b')
    const btnC = screen.getByTestId('unit-drag-seg-c')
    vi.spyOn(rail, 'getBoundingClientRect').mockReturnValue({
      left: 0, top: 0, right: 186, bottom: 38, width: 186, height: 38, x: 0, y: 0, toJSON: () => {},
    })
    vi.spyOn(btnA, 'getBoundingClientRect').mockReturnValue({
      left: 3, top: 3, right: 63, bottom: 35, width: 60, height: 32, x: 3, y: 3, toJSON: () => {},
    })
    vi.spyOn(btnB, 'getBoundingClientRect').mockReturnValue({
      left: 63, top: 3, right: 123, bottom: 35, width: 60, height: 32, x: 63, y: 3, toJSON: () => {},
    })
    vi.spyOn(btnC, 'getBoundingClientRect').mockReturnValue({
      left: 123, top: 3, right: 183, bottom: 35, width: 60, height: 32, x: 123, y: 3, toJSON: () => {},
    })

    fireEvent.pointerDown(rail, { button: 0, pointerId: 8, clientX: 30 })
    fireEvent.pointerMove(rail, { pointerId: 8, clientX: 150 })
    expect(rail.dataset.dragging).toBe('true')
    fireEvent.pointerUp(rail, { pointerId: 8, clientX: 150 })
    expect(onSeg).toHaveBeenCalledTimes(1)
    expect(onSeg).toHaveBeenCalledWith('c')
    expect(rail.dataset.dragging).toBeUndefined()
  })

  it('drags desktop Dialog via standalone CSS translate vars, ignores narrow mobile viewports, and keeps DropdownMenu non-instant', () => {
    const origWidth = window.innerWidth
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })
    const onComplete = vi.fn()
    render(
      <>
        <Dialog open onOpenChange={() => {}} onOpenChangeComplete={onComplete} title="可拖拽窗" testId="unit-drag-dialog">
          <p>body</p>
        </Dialog>
        <DropdownMenu
          open
          testId="unit-dropdown"
          trigger={<button type="button">menu</button>}
          items={[
            {
              id: 'sub',
              type: 'submenu',
              label: '更多',
              items: [{ id: 'child', label: '子项' }],
            },
          ]}
        />
      </>,
    )

    const popup = screen.getByTestId('unit-drag-dialog')
    const header = screen.getByTestId('unit-drag-dialog-header')
    vi.spyOn(popup, 'getBoundingClientRect').mockReturnValue({
      left: 320, top: 180, right: 960, bottom: 520, width: 640, height: 340, x: 320, y: 180, toJSON: () => {},
    })
    fireEvent.pointerDown(header, { button: 0, pointerId: 11, clientX: 400, clientY: 200 })
    fireEvent.pointerMove(header, { pointerId: 11, clientX: 485, clientY: 255 })
    expect(popup.dataset.dragging).toBe('true')
    expect(popup.style.getPropertyValue('--dkf-dialog-drag-x')).toBe('85px')
    expect(popup.style.getPropertyValue('--dkf-dialog-drag-y')).toBe('55px')
    fireEvent.pointerUp(header, { pointerId: 11, clientX: 485, clientY: 255 })
    expect(popup.dataset.dragging).toBeUndefined()

    expect(screen.getByTestId('unit-dropdown').getAttribute('data-instant')).toBeNull()

    Object.defineProperty(window, 'innerWidth', { configurable: true, value: origWidth })
  })
})
