import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  AlertDialog,
  Button,
  CapsuleSlider,
  Checkbox,
  CheckboxGroup,
  ColorPicker,
  DEFAULT_SEED_HEX,
  PRESET_THEME_PALETTES,
  Pagination,
  ProgressBar,
  ProgressRing,
  SoftIconButton,
  Spoiler,
  THEME_PREF_WEB_STORAGE_FULL_KEY,
  TagInput,
  TextField,
  ThumbCard,
  ToastStack,
  applyDerivedThemeToElement,
  buildPaginationWindow,
  contrastRatio,
  deriveThemePalette,
  fireConfetti,
  formatHexWithAlpha,
  getThemeBootInlineScript,
  hexToHsv,
  hsvToHex,
  parseHexWithAlpha,
  resolveTransitionOriginFromEvent,
  runThemeCircleViewTransition,
  useToastQueue,
} from './index.ts'

afterEach(() => {
  cleanup()
})

describe('design-system clean-white optics, 7-family component arsenal, and tactile physics', () => {
  it('keeps light canvas 100% pure #ffffff across all palettes and derives luminous semantic tones', () => {
    const sakuraLight = deriveThemePalette('#f06e8e', false)
    expect(sakuraLight.canvasHex).toBe('#ffffff')
    expect(sakuraLight.accentHex).toBe('#f06e8e')
    expect(sakuraLight.onAccentHex).toBe('#ffffff')
    expect(sakuraLight.cssVariables['--dkf-success']).toBe('#10b981')
    expect(sakuraLight.cssVariables['--dkf-warning']).toBe('#f59e0b')
    expect(sakuraLight.cssVariables['--dkf-danger']).toBe('#ef4444')

    for (const preset of PRESET_THEME_PALETTES) {
      const light = deriveThemePalette(preset.hex, false)
      const dark = deriveThemePalette(preset.hex, true)
      expect(light.canvasHex).toBe('#ffffff')
      expect(light.cssVariables['--dkf-bg']).toBe('#ffffff')
      expect(dark.canvasHex).toBe('#141416')
      expect(contrastRatio(light.accentHex, light.onAccentHex)).toBeGreaterThanOrEqual(2.5)
    }

    const neonYellow = deriveThemePalette('#ffff00', false)
    expect(neonYellow.onAccentHex).toBe('#18181b')
    expect(contrastRatio(neonYellow.accentHex, neonYellow.onAccentHex)).toBeGreaterThanOrEqual(10)
  })

  it('roundtrips HSV/Alpha <-> HEXA and drives custom 2D ColorPicker without native <input type="color">', () => {
    const hsv = hexToHsv('#f06e8e')
    expect(hsvToHex(hsv)).toBe('#f06e8e')
    expect(parseHexWithAlpha('#f06e8e80')).toEqual({ hex: '#f06e8e', alpha: 0.5 })
    expect(formatHexWithAlpha('#f06e8e', 0.5)).toBe('#f06e8e80')

    const onChange = vi.fn()
    const { container } = render(<ColorPicker enableAlpha value="#f06e8ecc" onValueChange={onChange} />)
    expect(container.querySelector('input[type="color"]')).toBeNull()
    expect(screen.getByTestId('color-picker-alpha')).toBeTruthy()

    const hexInput = screen.getByTestId('color-picker-hex-input')
    fireEvent.change(hexInput, { target: { value: '4581e180' } })
    expect(onChange).toHaveBeenCalledWith('#4581e180')
  })

  it('produces zero-FOUC inline boot script synchronized with v2 storage key', () => {
    const script = getThemeBootInlineScript()
    expect(script).toContain(DEFAULT_SEED_HEX)
    expect(script).toContain(THEME_PREF_WEB_STORAGE_FULL_KEY)
    expect(script).toContain('coloredDock')
  })

  it('isolates nested action buttons inside ThumbCard and cancels touch-scroll ripples (> 8px move)', () => {
    render(
      <ThumbCard
        data-testid="thumb-card"
        cover={<div>Cover</div>}
        title="Anime PV"
        creator="Kira"
        viewsText="1.2万"
        topRightAction={
          <SoftIconButton label="Watch later" data-testid="nested-watch-later">
            ★
          </SoftIconButton>
        }
      />,
    )

    const card = screen.getByTestId('thumb-card')
    const nested = screen.getByTestId('nested-watch-later')

    fireEvent.pointerDown(nested, { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 20, clientY: 20 })
    expect(card.dataset.dkfPressed).toBeUndefined()
    expect(nested.dataset.dkfPressed).toBe('true')
    fireEvent.pointerUp(nested, { pointerId: 1, pointerType: 'mouse' })

    fireEvent.pointerDown(card, { button: 0, pointerId: 9, pointerType: 'touch', clientX: 50, clientY: 50 })
    fireEvent.pointerMove(card, { pointerId: 9, pointerType: 'touch', clientX: 50, clientY: 75 })
    expect(card.querySelectorAll('.dkf-ripple-wave')).toHaveLength(0)
  })

  it('locks async Button against double-clicks while preserving label node for zero width jump', async () => {
    let resolveTask: () => void = () => {}
    const task = vi.fn(
      () =>
        new Promise<void>(resolve => {
          resolveTask = resolve
        }),
    )

    render(
      <Button variant="primary" shape="capsule" onAsyncClick={task}>
        换一换
      </Button>,
    )

    const btn = screen.getByRole('button', { name: '换一换' })
    fireEvent.click(btn)
    fireEvent.click(btn)
    expect(task).toHaveBeenCalledTimes(1)
    expect(btn.getAttribute('aria-busy')).toBe('true')

    await act(async () => {
      resolveTask()
    })
    await waitFor(() => {
      expect(btn.getAttribute('aria-busy')).toBeNull()
    })
  })

  it('protects CJK IME composition Enter on TextField/TagInput and handles 4-tone ToastStack with Undo action', () => {
    const onSubmit = vi.fn()
    render(<TextField value="sakura" onValueChange={() => {}} onSubmitEnter={onSubmit} placeholder="Search" />)
    const input = screen.getByPlaceholderText('Search')
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })
    expect(onSubmit).not.toHaveBeenCalled()
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 13 })
    expect(onSubmit).toHaveBeenCalledWith('sakura')

    const onTags = vi.fn()
    render(<TagInput tags={['动画']} onTagsChange={onTags} testId="unit-tags" />)
    const tagEntry = screen.getByTestId('unit-tags-entry')
    fireEvent.change(tagEntry, { target: { value: '水彩' } })
    fireEvent.keyDown(tagEntry, { key: 'Enter', keyCode: 229 })
    expect(onTags).not.toHaveBeenCalled()
    fireEvent.keyDown(tagEntry, { key: 'Enter', keyCode: 13 })
    expect(onTags).toHaveBeenCalledWith(['动画', '水彩'])

    const onUndo = vi.fn()
    function ToastHarness() {
      const { items, pushToast, dismissToast } = useToastQueue()
      return (
        <div>
          <Button
            onClick={() =>
              pushToast(`Msg ${items.length + 1}`, 'danger', {
                action: { label: '撤销', onClick: onUndo },
              })
            }
          >
            Push
          </Button>
          <ToastStack items={items} onDismiss={dismissToast} />
        </div>
      )
    }

    render(<ToastHarness />)
    const pushBtn = screen.getByRole('button', { name: 'Push' })
    fireEvent.click(pushBtn)
    fireEvent.click(pushBtn)
    fireEvent.click(pushBtn)
    expect(screen.getAllByTestId('toast-card')).toHaveLength(3)
    fireEvent.click(screen.getAllByTestId('toast-action-btn')[0]!)
    expect(onUndo).toHaveBeenCalledTimes(1)
  })

  it('synchronizes CheckboxGroup select-all / indeterminate linkage cleanly', () => {
    function GroupHarness() {
      const [vals, setVals] = useState<string[]>(['a'])
      return (
        <CheckboxGroup value={vals} allValues={['a', 'b']} onValueChange={setVals}>
          <Checkbox parent label="Select all" testId="cb-parent" />
          <Checkbox value="a" label="Item A" testId="cb-a" />
          <Checkbox value="b" label="Item B" testId="cb-b" />
        </CheckboxGroup>
      )
    }

    render(<GroupHarness />)
    const parent = screen.getByTestId('cb-parent')
    expect(parent.hasAttribute('data-indeterminate')).toBe(true)

    fireEvent.click(parent)
    expect(parent.hasAttribute('data-checked')).toBe(true)

    fireEvent.click(parent)
    expect(parent.hasAttribute('data-checked')).toBe(false)
    expect(parent.hasAttribute('data-indeterminate')).toBe(false)
  })

  it('computes constant-width Pagination windows and clamps inline jump input', () => {
    expect(buildPaginationWindow(1, 1, 7)).toEqual([1])
    expect(buildPaginationWindow(2, 5, 7)).toEqual([1, 2, 3, 4, 5])
    expect(buildPaginationWindow(2, 99, 7)).toEqual([1, 2, 3, 4, 5, 'right-ellipsis', 99])
    expect(buildPaginationWindow(50, 99, 7)).toEqual([1, 'left-ellipsis', 49, 50, 51, 'right-ellipsis', 99])
    expect(buildPaginationWindow(98, 99, 7)).toEqual([1, 'left-ellipsis', 95, 96, 97, 98, 99])

    const onPage = vi.fn()
    render(<Pagination page={5} totalPages={99} onPageChange={onPage} testId="pg" />)
    fireEvent.click(screen.getByTestId('pg-thumb'))
    const jumpInput = screen.getByTestId('pg-jump-input')
    fireEvent.change(jumpInput, { target: { value: '500' } })
    fireEvent.keyDown(jumpInput, { key: 'Enter' })
    expect(onPage).toHaveBeenCalledWith(99)
  })

  it('supports CapsuleSlider keyboard steps/reset, indeterminate Progress, Spoiler toggle, and reduced-motion confetti skip', () => {
    const onCapsule = vi.fn()
    render(<CapsuleSlider value={50} resetValue={80} step={5} onValueChange={onCapsule} testId="cap" />)
    const cap = screen.getByTestId('cap')
    fireEvent.keyDown(cap, { key: 'ArrowRight' })
    expect(onCapsule).toHaveBeenCalledWith(55)
    fireEvent.pointerDown(cap, { button: 1 })
    expect(onCapsule).toHaveBeenCalledWith(80)

    render(
      <>
        <ProgressBar value={null} testId="pb-ind" />
        <ProgressRing value={64} testId="pr-det" />
        <Spoiler testId="sp">隐藏剧情</Spoiler>
      </>,
    )
    expect(screen.getByTestId('pb-ind').dataset.indeterminate).toBe('true')
    expect(screen.getByTestId('pr-det').getAttribute('aria-valuenow')).toBe('64')

    const sp = screen.getByTestId('sp')
    expect(sp.dataset.revealed).toBe('false')
    fireEvent.click(sp)
    expect(sp.dataset.revealed).toBe('true')

    document.documentElement.dataset.reducedMotion = 'true'
    fireConfetti()
    expect(document.querySelectorAll('canvas')).toHaveLength(0)
    document.documentElement.dataset.reducedMotion = 'false'
  })

  it('places initial focus on the safe Cancel button when AlertDialog opens', async () => {
    render(
      <AlertDialog
        open
        onOpenChange={() => {}}
        title="Delete draft?"
        description="Cannot be undone"
        testId="unit-alert"
        onConfirm={() => {}}
      />,
    )

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByTestId('unit-alert-cancel'))
    })
  })

  it('compiles dual-theme palette stylesheet once and flips Day <-> Night in O(1) with zero inline style vars', () => {
    const root = document.documentElement
    root.style.setProperty('--dkf-accent', '#f06e8e')

    applyDerivedThemeToElement(root, '#4581e1', false)
    const styleEl = document.head.querySelector<HTMLStyleElement>('style[data-dkf-palette="true"]')
    expect(styleEl).not.toBeNull()
    expect(styleEl?.textContent).toContain(":root[data-seed][data-theme='light']")
    expect(styleEl?.textContent).toContain(":root[data-seed][data-theme='dark']")
    expect(root.style.getPropertyValue('--dkf-accent')).toBe('')
    expect(root.style.getPropertyValue('--dkf-bg')).toBe('')
    expect(root.dataset.seed).toBe('#4581e1')
    expect(root.dataset.theme).toBe('light')

    const initialSheetText = styleEl?.textContent
    applyDerivedThemeToElement(root, '#4581e1', true)
    expect(root.dataset.theme).toBe('dark')
    expect(styleEl?.textContent).toBe(initialSheetText)
    expect(root.style.getPropertyValue('--dkf-bg')).toBe('')
  })

  it('runs multi-cycle circular ViewTransitions with zero fill:forwards residue, explicit none clipPath on bottom layer, and keyboard origin fallback', async () => {
    const root = document.documentElement
    const animateCalls: Array<{
      readonly keyframes: Keyframe[] | PropertyIndexedKeyframes
      readonly options: KeyframeAnimationOptions
      readonly cancel: ReturnType<typeof vi.fn>
    }> = []

    const docWithVT = document as unknown as {
      startViewTransition?: (cb: () => void) => {
        ready: Promise<void>
        finished: Promise<void>
        updateCallbackDone: Promise<void>
        skipTransition: () => void
      }
    }
    const origAnimate = root.animate
    const origStartVT = docWithVT.startViewTransition

    root.animate = vi.fn((keyframes: Keyframe[] | PropertyIndexedKeyframes | null, options?: number | KeyframeAnimationOptions) => {
      const cancel = vi.fn()
      animateCalls.push({
        keyframes: keyframes ?? {},
        options: typeof options === 'object' && options ? options : {},
        cancel,
      })
      return {
        finished: Promise.resolve(),
        cancel,
      } as unknown as Animation
    })

    docWithVT.startViewTransition = vi.fn((cb: () => void) => {
      cb()
      return {
        ready: Promise.resolve(),
        finished: Promise.resolve(),
        updateCallbackDone: Promise.resolve(),
        skipTransition: vi.fn(),
      }
    })

    try {
      // Cycle 1: Light -> Dark (shrink)
      await runThemeCircleViewTransition(true, () => {
        root.dataset.theme = 'dark'
      }, { x: 1200, y: 40 })

      // Cycle 2: Dark -> Light (spread) — previously broken by zombie fill:'forwards'
      await runThemeCircleViewTransition(false, () => {
        root.dataset.theme = 'light'
      }, { x: 1200, y: 40 })

      expect(animateCalls).toHaveLength(4)
      for (const call of animateCalls) {
        expect(call.options.fill).toBeUndefined()
        expect(call.cancel).toHaveBeenCalledTimes(1)
      }

      // Cycle 2 bottom layer (::view-transition-old(root)) MUST explicitly pin clipPath to 'none'
      const cycle2Bottom = animateCalls[2]
      const cycle2Top = animateCalls[3]
      expect(cycle2Bottom?.options.pseudoElement).toBe('::view-transition-old(root)')
      expect(cycle2Bottom?.keyframes).toMatchObject({ clipPath: ['none', 'none'], zIndex: ['1', '1'] })
      expect(cycle2Top?.options.pseudoElement).toBe('::view-transition-new(root)')
      expect(cycle2Top?.options.easing).toBe('cubic-bezier(0.22, 1, 0.36, 1)')
      expect(cycle2Top?.options.duration).toBe(420)

      // Keyboard activation (detail: 0, clientX: 0, clientY: 0) resolves to element center instead of (0,0)
      const btn = document.createElement('button')
      btn.getBoundingClientRect = () => ({ left: 200, top: 100, width: 40, height: 40, right: 240, bottom: 140, x: 200, y: 100, toJSON: () => ({}) })
      expect(resolveTransitionOriginFromEvent({ clientX: 0, clientY: 0, detail: 0, currentTarget: btn })).toEqual({
        x: 220,
        y: 120,
      })
    } finally {
      root.animate = origAnimate
      docWithVT.startViewTransition = origStartVT
      delete root.dataset.vtRunning
    }
  })
})
