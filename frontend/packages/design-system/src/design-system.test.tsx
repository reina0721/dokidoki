import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  Accordion,
  AlertDialog,
  AlertModal,
  Breadcrumb,
  Button,
  CapsuleSlider,
  CheckCard,
  Checkbox,
  CheckboxGroup,
  ColorPicker,
  Combobox,
  CopyButton,
  DEFAULT_SEED_HEX,
  DatePicker,
  DesignSystemLinkProvider,
  Dialog,
  Field,
  ImageCropper,
  MediaImage,
  PRESET_THEME_PALETTES,
  Pagination,
  PaletteCard,
  ProgressBar,
  ProgressRing,
  RichCommentBox,
  Segmented,
  ShadingIcon,
  Slider,
  SoftIconButton,
  Spoiler,
  THEME_PREF_WEB_STORAGE_FULL_KEY,
  Tag,
  TagInput,
  TextField,
  ThemeSchemeCard,
  ThumbCard,
  TimecodePicker,
  ToastStack,
  applyDerivedThemeToElement,
  buildPaginationWindow,
  contrastRatio,
  deriveOklabColorRamp,
  deriveThemePalette,
  fireConfetti,
  formatHexWithAlpha,
  formatTimecode,
  getDelegatedRippleDocumentCount,
  getThemeBootInlineScript,
  hexToHsl,
  hexToHsv,
  hexToRgbBytes,
  hslToHex,
  hsvToHex,
  parseHexWithAlpha,
  parseTimecode,
  resolveTransitionOriginFromEvent,
  rgbBytesToHex,
  runThemeCircleViewTransition,
  useAlertQueue,
  useConfirmQueue,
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

  it('roundtrips RGB / HSL / HSB / 4-digit HEXA and supports keyboard & multi-space ColorPicker commits', () => {
    expect(rgbBytesToHex(hexToRgbBytes('#f06e8e'))).toBe('#f06e8e')
    expect(hslToHex(hexToHsl('#4581e1'))).toBe('#4581e1')
    expect(parseHexWithAlpha('#f08c')).toEqual({ hex: '#ff0088', alpha: 0.8 })

    const onChange = vi.fn()
    const onCommit = vi.fn()
    render(
      <ColorPicker
        enableAlpha
        value="#f06e8ecc"
        onValueChange={onChange}
        onValueCommit={onCommit}
      />,
    )

    // Keyboard arrow on Hue rail triggers both live preview and commit
    const hueSlider = screen.getByTestId('color-picker-hue')
    fireEvent.keyDown(hueSlider, { key: 'ArrowRight', shiftKey: true })
    expect(onChange).toHaveBeenCalled()
    expect(onCommit).toHaveBeenCalled()

    // Switch color model to RGB and verify R/G/B channel inputs mount cleanly
    fireEvent.click(screen.getByTestId('color-picker-model-rgb'))
    expect(screen.getByTestId('color-picker-ch-r')).toBeTruthy()
    expect(screen.getByTestId('color-picker-ch-g')).toBeTruthy()
    expect(screen.getByTestId('color-picker-ch-b')).toBeTruthy()
  })

  it('bridges <Field> label click-to-focus and error invalid propagation across TextField, Combobox, and TimecodePicker', () => {
    render(
      <div>
        <Field label="Creator Handle" error="Reserved handle">
          <TextField value="admin" onValueChange={() => {}} testId="fld-text" />
        </Field>
        <Field label="Chapter Timecode" error="Out of range">
          <TimecodePicker valueSeconds={65} onValueSecondsChange={() => {}} testId="fld-tc" />
        </Field>
        <Field label="Co-Creator">
          <Combobox
            items={[{ value: 'a', label: '@AoiSynth' }]}
            value={null}
            onValueChange={() => {}}
            testId="fld-combo"
          />
        </Field>
      </div>,
    )

    const textInput = screen.getByTestId('fld-text')
    expect(textInput.getAttribute('aria-invalid')).toBe('true')
    expect(textInput.closest('.dkf-field')?.getAttribute('data-invalid')).toBe('true')

    const tcTrigger = screen.getByTestId('fld-tc')
    expect(tcTrigger.getAttribute('aria-invalid')).toBe('true')
    expect(tcTrigger.getAttribute('data-invalid')).toBe('true')

    fireEvent.click(screen.getByText('Creator Handle'))
    expect(document.activeElement).toBe(textInput)

    fireEvent.click(screen.getByText('Chapter Timecode'))
    expect(document.activeElement).toBe(tcTrigger)

    fireEvent.click(screen.getByText('Co-Creator'))
    expect(document.activeElement).toBe(screen.getByTestId('fld-combo-input'))
  })

  it('parses/formats media timecodes and operates TimecodePicker, DatePicker, and ImageCropper', () => {
    expect(formatTimecode(135, false)).toBe('02:15')
    expect(formatTimecode(3723, true)).toBe('01:02:03')
    expect(parseTimecode('02:15')).toBe(135)
    expect(parseTimecode('01:02:03')).toBe(3723)

    const onSecs = vi.fn()
    render(<TimecodePicker valueSeconds={10} onValueSecondsChange={onSecs} testId="unit-tc" />)
    const tcBtn = screen.getByTestId('unit-tc')
    fireEvent.keyDown(tcBtn, { key: 'ArrowUp', shiftKey: true })
    expect(onSecs).toHaveBeenCalledWith(20)

    const onDate = vi.fn()
    render(<DatePicker value="2026-12-22" onValueChange={onDate} testId="unit-dp" />)
    fireEvent.click(screen.getByTestId('unit-dp'))
    fireEvent.click(screen.getByTestId('unit-dp-day-25'))
    expect(onDate).toHaveBeenCalledWith('2026-12-25')

    const onCrop = vi.fn()
    render(
      <ImageCropper defaultAspectPreset="16:9" onCropChange={onCrop} testId="unit-cropper">
        <div>Scene</div>
      </ImageCropper>,
    )
    expect(screen.getByTestId('unit-cropper-handle-se')).toBeTruthy()
    fireEvent.click(screen.getByTestId('unit-cropper-aspect-1:1'))
    expect(onCrop).toHaveBeenCalled()
    const box = screen.getByTestId('unit-cropper-box')
    fireEvent.keyDown(box, { key: 'ArrowRight' })
    expect(onCrop).toHaveBeenCalledTimes(2)
  })

  it('supports inline editable Tag, multi-delimiter TagInput paste, CopyButton dual stack, bipolar Slider touch long-press reset, and RichCommentBox preview', () => {
    vi.useFakeTimers()
    try {
      const onTagEdit = vi.fn()
      render(
        <Tag editable onEditCommit={onTagEdit} testId="edit-tag">
          水彩
        </Tag>,
      )
      fireEvent.click(screen.getByTestId('edit-tag'))
      const editInput = screen.getByTestId('edit-tag-input')
      fireEvent.change(editInput, { target: { value: '透明水彩' } })
      fireEvent.keyDown(editInput, { key: 'Enter', keyCode: 229 })
      expect(onTagEdit).not.toHaveBeenCalled()
      fireEvent.keyDown(editInput, { key: 'Enter', keyCode: 13 })
      expect(onTagEdit).toHaveBeenCalledWith('透明水彩')

      const onBatchTags = vi.fn()
      render(<TagInput tags={['动画']} onTagsChange={onBatchTags} testId="paste-tags" />)
      const entry = screen.getByTestId('paste-tags-entry')
      fireEvent.paste(entry, {
        clipboardData: { getData: () => '水彩, 音MAD，原创曲\n动画' },
      })
      expect(onBatchTags).toHaveBeenCalledWith(['动画', '水彩', '音MAD', '原创曲'])

      render(<CopyButton text="https://dokidoki.moe" label="复制" copiedLabel="已复制完整链接" testId="unit-copy" />)
      const copyCells = screen.getByTestId('unit-copy').querySelectorAll('.dkf-copy-btn__cell')
      expect(copyCells).toHaveLength(2)

      // Bipolar Slider with 500ms touch long-press reset
      const onPitch = vi.fn()
      const { container } = render(
        <Slider
          value={8}
          min={-24}
          max={24}
          origin={0}
          resetValue={0}
          onValueChange={onPitch}
          testId="unit-bipolar"
        />,
      )
      expect(container.querySelector('.dkf-slider__bipolar-fill')).not.toBeNull()
      expect(container.querySelector('.dkf-slider__origin-tick')).not.toBeNull()

      const control = container.querySelector('.dkf-slider__control')!
      fireEvent.pointerDown(control, { button: 0, pointerType: 'touch', clientX: 80, clientY: 10 })
      act(() => {
        vi.advanceTimersByTime(520)
      })
      expect(onPitch).toHaveBeenCalledWith(0)

      // RichCommentBox spoiler & timecode preview rendering
      const onJump = vi.fn()
      render(
        <RichCommentBox
          value="空降 02:15 看 ||隐藏彩蛋|| **高能**"
          onValueChange={() => {}}
          onTimecodeClick={onJump}
          testId="unit-rich"
        />,
      )
      fireEvent.click(screen.getByTestId('unit-rich-mode-preview'))
      const preview = screen.getByTestId('unit-rich-preview')
      expect(preview.querySelector('.dkf-spoiler')?.textContent).toBe('隐藏彩蛋')
      fireEvent.click(screen.getByRole('button', { name: '02:15' }))
      expect(onJump).toHaveBeenCalledWith(135)
    } finally {
      vi.useRealTimers()
    }
  })

  it('drives AlertModal & Confirm queues with outside-click pendulum swing parity and Promise settlement', async () => {
    const outcomes: string[] = []
    function FeedbackHarness() {
      const { currentAlert, showAlert, acknowledgeCurrent } = useAlertQueue()
      const { currentConfirm, confirm, settleCurrent } = useConfirmQueue()
      return (
        <div>
          <Button
            testId="open-alert-q"
            onClick={() => {
              void showAlert({
                title: 'DokiDoki 提示您',
                description: '没有内容。',
                acknowledgeLabel: '了然',
              }).then(() => outcomes.push('alert-acked'))
            }}
          >
            Alert
          </Button>
          <Button
            testId="open-confirm-q"
            onClick={() => {
              void confirm({
                title: '确认移除？',
                description: '不可恢复',
                confirmLabel: '确认',
                cancelLabel: '取消',
              }).then(ok => outcomes.push(ok ? 'confirm-yes' : 'confirm-no'))
            }}
          >
            Confirm
          </Button>
          <AlertModal
            open={Boolean(currentAlert)}
            onAcknowledge={acknowledgeCurrent}
            title={currentAlert?.title}
            description={currentAlert?.description ?? ''}
            acknowledgeLabel={currentAlert?.acknowledgeLabel}
            testId="unit-swing-alert"
          />
          <AlertDialog
            open={Boolean(currentConfirm)}
            onOpenChange={open => {
              if (!open && currentConfirm) settleCurrent(false, currentConfirm.id)
            }}
            title={currentConfirm?.title ?? ''}
            description={currentConfirm?.description ?? ''}
            confirmLabel={currentConfirm?.confirmLabel}
            cancelLabel={currentConfirm?.cancelLabel}
            onConfirm={() => {
              if (currentConfirm) settleCurrent(true, currentConfirm.id)
            }}
            testId="unit-swing-confirm"
          />
        </div>
      )
    }

    render(<FeedbackHarness />)
    fireEvent.click(screen.getByTestId('open-alert-q'))
    const alertPopup = screen.getByTestId('unit-swing-alert')
    const alertBackdrop = screen.getByTestId('unit-swing-alert-backdrop')
    expect(alertPopup.getAttribute('data-swing-count')).toBe('0')

    fireEvent.pointerDown(alertBackdrop, { button: 0 })
    expect(alertPopup.getAttribute('data-swing-count')).toBe('1')
    expect(alertPopup.getAttribute('data-swing-parity')).toBe('odd')

    fireEvent.pointerDown(alertBackdrop, { button: 0 })
    expect(alertPopup.getAttribute('data-swing-count')).toBe('2')
    expect(alertPopup.getAttribute('data-swing-parity')).toBe('even')

    fireEvent.click(screen.getByTestId('unit-swing-alert-ack'))
    await waitFor(() => {
      expect(outcomes).toEqual(['alert-acked'])
    })

    // Confirm queue: backdrop click swings without dismissing; confirm resolves true
    fireEvent.click(screen.getByTestId('open-confirm-q'))
    const confirmPopup = screen.getByTestId('unit-swing-confirm')
    fireEvent.pointerDown(screen.getByTestId('unit-swing-confirm-backdrop'), { button: 0 })
    expect(confirmPopup.getAttribute('data-swing-count')).toBe('1')
    fireEvent.click(screen.getByTestId('unit-swing-confirm-confirm'))
    await waitFor(() => {
      expect(outcomes).toEqual(['alert-acked', 'confirm-yes'])
    })
  })

  it('renders floating Button emblems, dual-layer Segmented overlay, universal ripple hosts, Checkbox stroke, TextField shake, ShadingIcon, and 10-step OKLab ramp', () => {
    const { container } = render(
      <div>
        <Button variant="primary" testId="btn-default">普通</Button>
        <Button variant="primary" severity="warning" testId="btn-warn">警告</Button>
        <Button variant="primary" severity="danger" testId="btn-danger">危险</Button>
        <Button variant="secondary" loading testId="btn-busy">加载</Button>
        <Segmented
          ariaLabel="布局"
          value="grid"
          onValueChange={() => {}}
          testId="unit-seg"
          options={[
            { id: 'grid', label: '网格' },
            { id: 'list', label: '列表' },
          ]}
        />
        <Pagination page={2} totalPages={8} onPageChange={() => {}} testId="unit-pg-ripple" />
        <Accordion items={[{ id: 'a1', title: '折叠项', content: '详情' }]} testId="unit-acc-ripple" />
        <Checkbox checked label="勾选描边" testId="unit-cb-stroke" />
        <TextField value="bad" invalid="非法输入" onValueChange={() => {}} testId="unit-shake-tf" />
        <ShadingIcon preset="sparkles" />
      </div>,
    )

    expect(screen.getByTestId('btn-default').querySelectorAll('.dkf-btn__emblem')).toHaveLength(0)
    expect(screen.getByTestId('btn-warn').querySelectorAll('.dkf-btn__emblem')).toHaveLength(5)
    expect(screen.getByTestId('btn-danger').querySelectorAll('.dkf-btn__emblem')).toHaveLength(5)
    expect(screen.getByTestId('btn-busy').querySelector('.dkf-btn__loading-bar')).not.toBeNull()

    expect(screen.getByTestId('unit-seg').querySelector('.dkf-segmented__overlay')).not.toBeNull()
    expect(screen.getByTestId('unit-seg-grid').hasAttribute('data-dkf-ripple-host')).toBe(true)
    expect(screen.getByTestId('unit-pg-ripple-prev').hasAttribute('data-dkf-ripple-host')).toBe(true)
    expect(screen.getByTestId('unit-acc-ripple-trigger-a1').hasAttribute('data-dkf-ripple-host')).toBe(true)
    expect(screen.getByTestId('unit-cb-stroke').querySelector('.dkf-checkbox__stroke')).not.toBeNull()
    expect(container.querySelector('.dkf-shading-icon')).not.toBeNull()

    const shakeInput = screen.getByTestId('unit-shake-tf')
    fireEvent.keyDown(shakeInput, { key: 'Enter', keyCode: 13 })
    expect(shakeInput.closest('.dkf-field')?.getAttribute('data-dkf-shake')).toBe('odd')

    const ramp = deriveOklabColorRamp('#f06e8e', false)
    expect(ramp).toHaveLength(10)
    expect(ramp[0]?.step).toBe(5)
    expect(ramp[9]?.step).toBe(90)
    expect(ramp[0]?.onHex).toBe('#18181b')
    expect(ramp[9]?.onHex).toBe('#ffffff')
  })

  it('drives 60 buttons and removable editable Tags via a single O(1) document ripple engine', () => {
    render(
      <div>
        {Array.from({ length: 60 }, (_, idx) => (
          <Button key={idx} size="sm" testId={`mass-btn-${idx}`}>
            Btn {idx}
          </Button>
        ))}
        <Tag editable removable testId="unit-combo-tag" onEditCommit={() => {}} onRemove={() => {}}>
          可改可删
        </Tag>
      </div>,
    )

    expect(getDelegatedRippleDocumentCount()).toBe(1)

    const comboTag = screen.getByTestId('unit-combo-tag')
    const tagAction = comboTag.querySelector<HTMLButtonElement>('.dkf-tag__action')
    const tagRemove = comboTag.querySelector<HTMLButtonElement>('.dkf-tag__remove')
    expect(tagAction?.hasAttribute('data-dkf-ripple')).toBe(true)
    expect(tagRemove?.hasAttribute('data-dkf-ripple')).toBe(true)

    const btn = screen.getByTestId('mass-btn-42')
    vi.spyOn(btn, 'getBoundingClientRect').mockReturnValue({
      x: 0,
      y: 0,
      width: 96,
      height: 32,
      top: 0,
      left: 0,
      right: 96,
      bottom: 32,
      toJSON: () => ({}),
    })
    fireEvent.pointerDown(btn, { button: 0, pointerId: 11, pointerType: 'mouse', clientX: 40, clientY: 16 })
    expect(btn.dataset.dkfPressed).toBe('true')
    expect(btn.querySelectorAll('.dkf-ripple-wave').length).toBeGreaterThanOrEqual(1)
    fireEvent.pointerUp(btn, { pointerId: 11, pointerType: 'mouse' })
  })

  it('guards unsavedChanges Dialog with pendulum swing on outside backdrop click', () => {
    const onOpenChange = vi.fn()
    render(
      <Dialog open unsavedChanges onOpenChange={onOpenChange} title="未保存草稿" testId="unit-unsaved-dlg">
        <div>编辑内容</div>
      </Dialog>,
    )

    const dlg = screen.getByTestId('unit-unsaved-dlg')
    const backdrop = screen.getByTestId('unit-unsaved-dlg-backdrop')
    fireEvent.pointerDown(backdrop, { button: 0 })
    expect(onOpenChange).not.toHaveBeenCalled()
    expect(dlg.getAttribute('data-swing-count')).toBe('1')
    expect(dlg.getAttribute('data-swing-parity')).toBe('odd')
  })

  it('handles MediaImage loading/spoiler/error states and routes internal links via DesignSystemLinkProvider', () => {
    const spaClicks: string[] = []

    render(
      <DesignSystemLinkProvider
        renderLink={({ href, children, className, onClick, ...rest }) => (
          <a
            {...rest}
            href={href}
            className={className}
            data-spa-bridge="true"
            onClick={e => {
              e.preventDefault()
              spaClicks.push(href)
              onClick?.(e)
            }}
          >
            {children}
          </a>
        )}
      >
        <MediaImage src="https://cdn.example/demo.webp" alt="示范图" spoiler testId="unit-media" />
        <Button href="/dev/components" testId="unit-spa-btn">
          站内跳转
        </Button>
        <Button href="https://example.com" testId="unit-ext-btn">
          外部链接
        </Button>
        <Breadcrumb items={[{ id: 'home', label: '首页', href: '/' }, { id: 'now', label: '当前' }]} />
      </DesignSystemLinkProvider>,
    )

    // 1. MediaImage lifecycle: loading -> loaded -> reveal spoiler -> error fallback
    const mediaRoot = screen.getByTestId('unit-media')
    expect(mediaRoot.getAttribute('data-state')).toBe('loading')
    expect(mediaRoot.getAttribute('data-spoiler-hidden')).toBe('true')
    const img = mediaRoot.querySelector('img')!
    fireEvent.load(img)
    expect(mediaRoot.getAttribute('data-state')).toBe('loaded')
    fireEvent.click(screen.getByTestId('unit-media-reveal'))
    expect(mediaRoot.getAttribute('data-spoiler-hidden')).toBeNull()
    fireEvent.error(img)
    expect(mediaRoot.getAttribute('data-state')).toBe('error')

    // 2. SPA link bridge intercepts internal hrefs, leaves external https:// as native <a>
    const spaBtn = screen.getByTestId('unit-spa-btn')
    const extBtn = screen.getByTestId('unit-ext-btn')
    expect(spaBtn.getAttribute('data-spa-bridge')).toBe('true')
    expect(extBtn.getAttribute('data-spa-bridge')).toBeNull()
    fireEvent.click(spaBtn)
    fireEvent.click(screen.getByRole('link', { name: '首页' }))
    expect(spaClicks).toEqual(['/dev/components', '/'])
  })

  it('delegates composite card ripples strictly inside __stage surfaces and uses overlay layers for opaque media', () => {
    const mockRect = (el: Element, top: number, height: number) => {
      vi.spyOn(el, 'getBoundingClientRect').mockReturnValue({
        x: 0,
        y: top,
        width: 160,
        height,
        top,
        left: 0,
        right: 160,
        bottom: top + height,
        toJSON: () => ({}),
      })
    }

    render(
      <div>
        <PaletteCard
          title="珊瑚红"
          subtitle="奈津惠"
          accentHex="#f45b69"
          selected={false}
          data-testid="unit-palette-card"
        />
        <ThemeSchemeCard
          mode="dark"
          label="深色"
          selected={false}
          testId="unit-scheme-card"
          onSelect={() => {}}
        />
        <CheckCard
          checked={false}
          onCheckedChange={() => {}}
          cover={<div style={{ width: '100%', height: '100%' }} />}
          title="分镜封面"
          testId="unit-check-card"
        />
        <ThumbCard
          layout="tile"
          cover={<div style={{ width: '100%', height: '100%' }} />}
          title="星夜歌会"
          creator="星野"
          viewsText="12.8万"
          testId="unit-thumb-tile"
          topRightAction={
            <SoftIconButton label="收藏" testId="unit-thumb-nested-btn">
              <span>★</span>
            </SoftIconButton>
          }
          onClick={() => {}}
        />
      </div>,
    )

    // 1. PaletteCard mounts underlay ripple inside .dkf-palette-card__stage (never on outer button)
    const paletteBtn = screen.getByTestId('unit-palette-card')
    const paletteStage = paletteBtn.querySelector('.dkf-palette-card__stage')!
    mockRect(paletteStage, 0, 100)
    fireEvent.pointerDown(paletteStage, { button: 0, pointerId: 31, pointerType: 'mouse', clientX: 80, clientY: 50 })
    expect(paletteBtn.querySelector(':scope > .dkf-ripple-layer')).toBeNull()
    expect(paletteStage.querySelector(':scope > .dkf-ripple-layer:not(.dkf-ripple-layer--overlay)')).not.toBeNull()
    fireEvent.pointerUp(paletteStage, { pointerId: 31, pointerType: 'mouse' })

    // 2. ThemeSchemeCard clicking directly on caption text still mounts overlay ripple strictly inside __stage
    const schemeBtn = screen.getByTestId('unit-scheme-card')
    const schemeStage = schemeBtn.querySelector('.dkf-scheme-card__stage')!
    const schemeCaption = schemeBtn.querySelector('.dkf-card-caption')!
    mockRect(schemeStage, 0, 100)
    fireEvent.pointerDown(schemeCaption, { button: 0, pointerId: 32, pointerType: 'mouse', clientX: 80, clientY: 118 })
    expect(schemeBtn.querySelector(':scope > .dkf-ripple-layer')).toBeNull()
    expect(schemeStage.querySelector(':scope > .dkf-ripple-layer.dkf-ripple-layer--overlay')).not.toBeNull()
    fireEvent.pointerUp(schemeCaption, { pointerId: 32, pointerType: 'mouse' })

    // 3. CheckCard mounts overlay ripple strictly inside .dkf-check-card__stage
    const checkBtn = screen.getByTestId('unit-check-card')
    const checkStage = checkBtn.querySelector('.dkf-check-card__stage')!
    mockRect(checkStage, 0, 100)
    fireEvent.pointerDown(checkStage, { button: 0, pointerId: 33, pointerType: 'mouse', clientX: 60, clientY: 50 })
    expect(checkBtn.querySelector(':scope > .dkf-ripple-layer')).toBeNull()
    expect(checkStage.querySelector(':scope > .dkf-ripple-layer.dkf-ripple-layer--overlay')).not.toBeNull()
    fireEvent.pointerUp(checkStage, { pointerId: 33, pointerType: 'mouse' })

    // 4. ThumbCard mounts overlay ripple while nested SoftIconButton remains strictly isolated
    const thumbTile = screen.getByTestId('unit-thumb-tile')
    const nestedBtn = screen.getByTestId('unit-thumb-nested-btn')
    mockRect(thumbTile, 0, 140)
    mockRect(nestedBtn, 8, 32)
    fireEvent.pointerDown(nestedBtn, { button: 0, pointerId: 34, pointerType: 'mouse', clientX: 16, clientY: 20 })
    expect(thumbTile.querySelector(':scope > .dkf-ripple-layer')).toBeNull()
    fireEvent.pointerUp(nestedBtn, { pointerId: 34, pointerType: 'mouse' })

    fireEvent.pointerDown(thumbTile, { button: 0, pointerId: 35, pointerType: 'mouse', clientX: 80, clientY: 70 })
    expect(thumbTile.querySelector(':scope > .dkf-ripple-layer.dkf-ripple-layer--overlay')).not.toBeNull()
    fireEvent.pointerUp(thumbTile, { pointerId: 35, pointerType: 'mouse' })
  })
})
