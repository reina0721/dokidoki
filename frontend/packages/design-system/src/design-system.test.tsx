import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  Button,
  ColorPicker,
  DEFAULT_SEED_HEX,
  PRESET_THEME_PALETTES,
  SoftIconButton,
  THEME_PREF_WEB_STORAGE_FULL_KEY,
  TextField,
  ThumbCard,
  ToastStack,
  contrastRatio,
  deriveThemePalette,
  getThemeBootInlineScript,
  hexToHsv,
  hsvToHex,
  useToastQueue,
} from './index.ts'

afterEach(() => {
  cleanup()
})

describe('design-system clean-white optics, tactile physics, and custom controls', () => {
  it('keeps light canvas 100% pure #ffffff across all palettes and preserves luminous #f06e8e primary', () => {
    const sakuraLight = deriveThemePalette('#f06e8e', false)
    expect(sakuraLight.canvasHex).toBe('#ffffff')
    expect(sakuraLight.accentHex).toBe('#f06e8e')
    expect(sakuraLight.onAccentHex).toBe('#ffffff')

    // Switching to Chino Blue or any custom color MUST NOT tint the #ffffff light canvas
    for (const preset of PRESET_THEME_PALETTES) {
      const light = deriveThemePalette(preset.hex, false)
      const dark = deriveThemePalette(preset.hex, true)
      expect(light.canvasHex).toBe('#ffffff')
      expect(light.cssVariables['--dkf-bg']).toBe('#ffffff')
      expect(dark.canvasHex).toBe('#141416')
      expect(contrastRatio(light.accentHex, light.onAccentHex)).toBeGreaterThanOrEqual(2.5)
    }

    // Extreme bright yellow #ffff00 flips onAccentHex to dark ink instead of turning muddy brown
    const neonYellow = deriveThemePalette('#ffff00', false)
    expect(neonYellow.onAccentHex).toBe('#18181b')
    expect(contrastRatio(neonYellow.accentHex, neonYellow.onAccentHex)).toBeGreaterThanOrEqual(10)
  })

  it('roundtrips HSV <-> HEX accurately and drives custom 2D ColorPicker without native <input type="color">', () => {
    const hsv = hexToHsv('#f06e8e')
    expect(hsvToHex(hsv)).toBe('#f06e8e')

    const onChange = vi.fn()
    const { container } = render(<ColorPicker value="#f06e8e" onValueChange={onChange} />)
    expect(container.querySelector('input[type="color"]')).toBeNull()

    const hexInput = screen.getByTestId('color-picker-hex-input')
    fireEvent.change(hexInput, { target: { value: '4581e1' } })
    expect(onChange).toHaveBeenCalledWith('#4581e1')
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

    // Clicking nested button must not set press state on parent card
    fireEvent.pointerDown(nested, { button: 0, pointerId: 1, pointerType: 'mouse', clientX: 20, clientY: 20 })
    expect(card.dataset.dkfPressed).toBeUndefined()
    expect(nested.dataset.dkfPressed).toBe('true')
    fireEvent.pointerUp(nested, { pointerId: 1, pointerType: 'mouse' })

    // Touch pointer scrolling > 8px within 70ms must cancel ripple without spawning a wave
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
      <Button variant="filled" shape="capsule" onAsyncClick={task}>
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

  it('protects CJK IME composition Enter and manages 3-layer damped ToastStack lifecycle', () => {
    const onSubmit = vi.fn()
    render(<TextField value="sakura" onValueChange={() => {}} onSubmitEnter={onSubmit} placeholder="Search" />)
    const input = screen.getByPlaceholderText('Search')
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })
    expect(onSubmit).not.toHaveBeenCalled()
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 13 })
    expect(onSubmit).toHaveBeenCalledWith('sakura')

    function ToastHarness() {
      const { items, pushToast, dismissToast } = useToastQueue()
      return (
        <div>
          <Button onClick={() => pushToast(`Msg ${items.length + 1}`, 'success')}>Push</Button>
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
  })
})
