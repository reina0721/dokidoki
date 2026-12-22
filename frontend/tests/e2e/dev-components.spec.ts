import { expect, test } from '@playwright/test'

test.describe('DokiDoki /dev/components Full-Arsenal Interactive Playground', () => {
  test('renders all 7 component families on pure #ffffff canvas with 0px block borders and zero <input type="color">', async ({
    page,
  }) => {
    await page.goto('/dev/components')
    await expect(page.getByTestId('dev-components-stage')).toBeVisible()

    for (const sectionId of [
      'section-actions',
      'section-forms',
      'section-selection',
      'section-navigation',
      'section-overlays',
      'section-feedback',
      'section-display',
    ]) {
      await expect(page.getByTestId(sectionId)).toBeVisible()
    }

    const optics = await page.evaluate(() => {
      const bodyBg = getComputedStyle(document.body).backgroundColor
      const confettiBtnBorder = getComputedStyle(
        document.querySelector('[data-testid="playground-confetti-btn"]') as HTMLElement,
      ).borderTopWidth
      const textareaBorder = getComputedStyle(
        (document.querySelector('[data-testid="playground-textarea"]') as HTMLElement).parentElement!,
      ).borderTopWidth
      const paginationBorder = getComputedStyle(
        document.querySelector('[data-testid="playground-pagination-99"] .dkf-pagination__rail') as HTMLElement,
      ).borderTopWidth
      const nativeColorCount = document.querySelectorAll('input[type="color"]').length
      return { bodyBg, confettiBtnBorder, textareaBorder, paginationBorder, nativeColorCount }
    })

    expect(optics.bodyBg).toBe('rgb(255, 255, 255)')
    expect(optics.confettiBtnBorder).toBe('0px')
    expect(optics.textareaBorder).toBe('0px')
    expect(optics.paginationBorder).toBe('0px')
    expect(optics.nativeColorCount).toBe(0)
  })

  test('verifies async width lock, indeterminate checkbox linkage, pagination inline jump, safe AlertDialog focus, and Lightbox zoom', async ({
    page,
  }) => {
    await page.goto('/dev/components', { waitUntil: 'networkidle' })

    // 1. Async button width lock (0px jump)
    const asyncBtn = page.getByTestId('playground-async-btn')
    await expect(asyncBtn).toBeVisible()
    const beforeBox = await asyncBtn.boundingBox()
    await asyncBtn.click()
    const busyBox = await asyncBtn.boundingBox()
    expect(beforeBox).not.toBeNull()
    expect(busyBox).not.toBeNull()
    expect(Math.abs((busyBox?.width ?? 0) - (beforeBox?.width ?? 0))).toBeLessThanOrEqual(0.5)

    // 2. Password reveal toggle & TagInput Enter creation
    const pwdField = page.getByTestId('playground-password-field')
    await expect(pwdField).toHaveAttribute('type', 'password')
    const tagEntry = page.getByTestId('playground-tag-input-entry')
    await tagEntry.fill('独立动画')
    await tagEntry.press('Enter')
    await expect(page.getByTestId('playground-tag-input')).toContainText('独立动画')

    // 3. CheckboxGroup indeterminate -> checked -> unchecked linkage
    const parentCb = page.getByTestId('playground-checkbox-parent')
    await expect(parentCb).toHaveAttribute('data-indeterminate', '')
    await parentCb.click()
    await expect(parentCb).toHaveAttribute('data-checked', '')
    await parentCb.click()
    await expect(parentCb).not.toHaveAttribute('data-checked')

    // 4. Pagination active thumb click -> inline numeric jump
    const pgThumb = page.getByTestId('playground-pagination-99-thumb')
    await expect(pgThumb).toContainText('5')
    await pgThumb.click()
    const jumpInput = page.getByTestId('playground-pagination-99-jump-input')
    await jumpInput.fill('42')
    await jumpInput.press('Enter')
    await expect(pgThumb).toContainText('42')

    // 5. AlertDialog opens with safe Cancel button focused, Escape closes cleanly
    await page.getByTestId('open-alert-dialog-btn').click()
    await expect(page.getByTestId('playground-alert-dialog')).toBeVisible()
    await expect(page.getByTestId('playground-alert-dialog-cancel')).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('playground-alert-dialog')).toBeHidden()

    // 6. Right-click ContextMenu 0ms instant open + Escape dismiss
    await page.getByTestId('playground-context-stage').click({ button: 'right' })
    await expect(page.getByTestId('playground-context-menu')).toBeVisible()
    await page.keyboard.press('Escape')

    // 7. Lightbox open, zoom to 150%, and Escape dismiss
    await page.getByTestId('open-lightbox-btn').click()
    const lb = page.getByTestId('playground-lightbox')
    await expect(lb).toBeVisible()
    await page.getByTestId('playground-lightbox-zoom-in').click()
    await expect(lb).toContainText('150%')
    await page.keyboard.press('Escape')
    await expect(lb).toBeHidden()
  })

  test('renders cleanly on 390x844 mobile viewport with damped bottom drawer and zero horizontal overflow', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toBeVisible()

    const noOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    )
    expect(noOverflow).toBe(true)

    await page.getByTestId('open-bottom-drawer-btn').click()
    await expect(page.getByTestId('playground-bottom-drawer')).toBeVisible()
    await expect(page.getByTestId('playground-bottom-drawer-grabber')).toBeVisible()
  })

  test('verifies 38px co-linear toolbar heights, 0px CopyButton CLS, Toast hover pause & multi-line spacing, ImageCropper, TimecodePicker, and RichCommentBox with zero console errors', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })

    // 1. Co-linear 38px toolbar baseline audit (<= 1px height & vertical-center delta)
    const toolbarAudit = await page.evaluate(() => {
      const ids = [
        'colinear-btn',
        'colinear-select',
        'colinear-combobox',
        'colinear-segmented',
        'colinear-timecode',
      ]
      const boxes = ids.map(id => {
        const el = document.querySelector(`[data-testid="${id}"]`) as HTMLElement
        const r = el.getBoundingClientRect()
        return { id, h: r.height, cy: r.top + r.height / 2 }
      })
      const tfEl = (document.querySelector('[data-testid="colinear-textfield"]') as HTMLElement)
        .closest('.dkf-field')!
      const tfRect = tfEl.getBoundingClientRect()
      boxes.push({ id: 'colinear-textfield', h: tfRect.height, cy: tfRect.top + tfRect.height / 2 })
      return boxes
    })

    const baseCy = toolbarAudit[0]!.cy
    for (const item of toolbarAudit) {
      expect(Math.abs(item.h - 38)).toBeLessThanOrEqual(1)
      expect(Math.abs(item.cy - baseCy)).toBeLessThanOrEqual(1)
    }

    // 2. CopyButton dual-layer stack locks layout width (0px CLS between short and long labels)
    const copyBtn = page.getByTestId('playground-copy-btn')
    const copyWidthBefore = await copyBtn.evaluate(el => (el as HTMLElement).offsetWidth)
    await copyBtn.click()
    const copyWidthAfter = await copyBtn.evaluate(el => (el as HTMLElement).offsetWidth)
    expect(Math.abs(copyWidthAfter - copyWidthBefore)).toBeLessThanOrEqual(0.5)

    // 3. TimecodePicker flyout wheel + RichCommentBox live Spoiler/Timecode preview
    await page.getByTestId('playground-timecode-picker').click()
    await expect(page.getByTestId('playground-timecode-picker-popup')).toBeVisible()
    await page.keyboard.press('Escape')

    await page.getByTestId('playground-rich-comment-mode-preview').click()
    await expect(page.getByTestId('playground-rich-comment-preview').locator('.dkf-spoiler')).toBeVisible()

    // 4. ImageCropper aspect switch & canvas export + 3-mode card layout switch
    await page.getByTestId('playground-image-cropper-aspect-1:1').click()
    await page.getByTestId('playground-image-cropper-confirm').click()
    await expect(page.getByTestId('playground-crop-preview')).toBeVisible()

    await page.getByTestId('playground-card-layout-switch-tile').click()
    await expect(page.getByTestId('playground-thumb-card-1')).toHaveAttribute('data-layout', 'tile')

    // 5. Burst 3 multi-line toasts, hover region, verify progress animation pauses & cards do not overlap
    await page.getByTestId('burst-toasts-btn').click()
    await expect
      .poll(() => page.locator('[data-testid="toast-stack-region"] .dkf-toast-card').count())
      .toBe(3)

    const region = page.getByTestId('toast-stack-region')
    await region.hover()
    await page.waitForTimeout(320)

    const toastHoverAudit = await page.evaluate(() => {
      const cards = [...document.querySelectorAll('[data-testid="toast-stack-region"] .dkf-toast-card')]
      const playStates = cards.map(c => {
        const bar = c.querySelector('.dkf-toast-card__progress')
        return bar ? getComputedStyle(bar).animationPlayState : 'missing'
      })
      const rects = cards
        .map(c => c.getBoundingClientRect())
        .sort((a, b) => a.top - b.top)
      let hasOverlap = false
      for (let i = 0; i < rects.length - 1; i++) {
        if (rects[i]!.bottom > rects[i + 1]!.top + 2) {
          hasOverlap = true
        }
      }
      return { playStates, hasOverlap }
    })

    expect(toastHoverAudit.playStates.every(s => s === 'paused')).toBe(true)
    expect(toastHoverAudit.hasOverlap).toBe(false)

    // 6. Extreme Multilingual Stress Mode produces zero horizontal page overflow and zero console errors
    await page.getByTestId('playground-stress-switch').click()
    const stressOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    )
    expect(stressOverflow).toBe(true)
    expect(errors).toEqual([])
  })

  test('verifies /dev hub, AlertModal pendulum swing, semantic colored-glow Toasts, floating Button emblems, and dynamic OKLab ripples', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-hub-stage')).toBeVisible()

    // 1. Pure white canvas, 10 OKLab ramp swatches, and ShadingIcon inside status stage
    const hubAudit = await page.evaluate(() => ({
      bodyBg: getComputedStyle(document.body).backgroundColor,
      rampCount: document.querySelectorAll('[data-testid="dev-hub-oklab-ramp"] .dkf-dev-ramp-swatch').length,
      shadingCount: document.querySelectorAll('.dkf-shading-icon').length,
      overflow: document.documentElement.scrollWidth > window.innerWidth,
    }))
    expect(hubAudit.bodyBg).toBe('rgb(255, 255, 255)')
    expect(hubAudit.rampCount).toBe(10)
    expect(hubAudit.shadingCount).toBeGreaterThanOrEqual(2)
    expect(hubAudit.overflow).toBe(false)

    // 2. AlertModal outside-click pendulum swing (odd -> even re-trigger without closing)
    await page.getByTestId('dev-hub-alert-info').click()
    const alertModal = page.getByTestId('shell-alert-modal')
    await expect(alertModal).toBeVisible()

    await page.mouse.click(36, 36)
    await expect(alertModal).toHaveAttribute('data-swing-count', '1')
    await expect(alertModal).toHaveAttribute('data-swing-parity', 'odd')
    const swingNames = await alertModal.evaluate(el =>
      el
        .getAnimations()
        .map(a => (a as CSSAnimation).animationName ?? '')
        .filter(Boolean),
    )
    expect(swingNames.some(name => name.startsWith('dkf-alert-swing'))).toBe(true)

    await page.mouse.click(36, 36)
    await expect(alertModal).toHaveAttribute('data-swing-count', '2')
    await expect(alertModal).toHaveAttribute('data-swing-parity', 'even')
    await page.getByTestId('shell-alert-modal-ack').click()
    await expect(alertModal).toBeHidden()

    // 3. Semantic colored-glow Toasts render distinct computed text ink & glow per severity
    await page.getByTestId('dev-hub-toast-success').click()
    await page.getByTestId('dev-hub-toast-warning').click()
    await page.getByTestId('dev-hub-toast-danger').click()
    await expect
      .poll(() => page.locator('[data-testid="toast-stack-region"] .dkf-toast-card').count())
      .toBe(3)

    const toastSemantics = await page.evaluate(() => {
      const cards = [...document.querySelectorAll('[data-testid="toast-stack-region"] .dkf-toast-card')]
      return cards.map(card => {
        const desc = card.querySelector('.dkf-toast-card__desc')
        return {
          tone: card.getAttribute('data-tone'),
          ink: desc ? getComputedStyle(desc).color : '',
          shadow: getComputedStyle(card).boxShadow,
        }
      })
    })
    const uniqueInks = new Set(toastSemantics.map(t => t.ink))
    const uniqueShadows = new Set(toastSemantics.map(t => t.shadow))
    expect(uniqueInks.size).toBe(3)
    expect(uniqueShadows.size).toBe(3)

    // 4. Form validation headshake
    await page.getByTestId('dev-hub-trigger-shake').click()
    await expect(page.getByTestId('dev-hub-shake-input').locator('..')).toHaveAttribute('data-dkf-shake', 'odd')

    // 5. Dynamic OKLab water ripples across Segmented, Pagination & Accordion + palette hue tracking
    const pinkRipple = await page.evaluate(() =>
      getComputedStyle(document.documentElement).getPropertyValue('--dkf-ripple-tinted').trim(),
    )
    await page.getByTestId('dev-hub-ripple-segmented-b').click()
    await expect(page.getByTestId('dev-hub-ripple-tone')).not.toHaveText('—')
    await page.getByTestId('dev-hub-ripple-accordion-trigger-r1').click()
    await page.getByTestId('dev-hub-palette-blue').click()
    const blueRipple = await page.evaluate(() =>
      getComputedStyle(document.documentElement).getPropertyValue('--dkf-ripple-tinted').trim(),
    )
    expect(blueRipple).not.toBe(pinkRipple)
    // Verify RGB channels flipped from pink (R > B) to blue (B > R)
    const parseRgb = (s: string) => {
      const nums = s.match(/\d+/g)?.map(Number) ?? [0, 0, 0]
      return { r: nums[0] ?? 0, g: nums[1] ?? 0, b: nums[2] ?? 0 }
    }
    const pinkCh = parseRgb(pinkRipple)
    const blueCh = parseRgb(blueRipple)
    expect(pinkCh.r).toBeGreaterThan(pinkCh.b)
    expect(blueCh.b).toBeGreaterThan(blueCh.r)

    // 6. Mobile 390x844 overflow check on /dev
    await page.setViewportSize({ width: 390, height: 844 })
    const mobileOverflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    )
    expect(mobileOverflow).toBe(false)

    // 7. Navigate into /dev/components and assert 5 floating vector emblems on warning & danger primary buttons + dual-layer Segmented overlay
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.getByTestId('dev-hub-goto-components').click()
    await expect(page.getByTestId('dev-components-stage')).toBeVisible()
    await expect(
      page.getByTestId('playground-warning-emblem-btn').locator('.dkf-btn__decoration .dkf-btn__emblem'),
    ).toHaveCount(5)
    await expect(
      page.getByTestId('playground-danger-emblem-btn').locator('.dkf-btn__decoration .dkf-btn__emblem'),
    ).toHaveCount(5)
    await expect(page.locator('.dkf-segmented .dkf-segmented__overlay').first()).toBeVisible()
    expect(errors).toEqual([])
  })
})
