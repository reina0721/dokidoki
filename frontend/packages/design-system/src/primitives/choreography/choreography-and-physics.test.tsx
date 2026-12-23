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
  HoldButton,
  LIGHT_CANVAS_HEX,
  MorphSwap,
  NumberField,
  SharedStageElement,
  Slider,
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
})
