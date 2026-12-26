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
      'section-choreography',
      'section-temporal',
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
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    // 1. Async button width lock (0px layout shift while aria-busy="true", independent of press scale return)
    const asyncBtn = page.getByTestId('playground-async-btn')
    await expect(asyncBtn).toBeVisible()
    const beforeWidth = await asyncBtn.evaluate(el => (el as HTMLElement).offsetWidth)
    await asyncBtn.click()
    await expect(asyncBtn).toHaveAttribute('aria-busy', 'true')
    const busyWidth = await asyncBtn.evaluate(el => (el as HTMLElement).offsetWidth)
    expect(beforeWidth).toBeGreaterThan(0)
    expect(Math.abs(busyWidth - beforeWidth)).toBeLessThanOrEqual(0.5)

    // 2. Password reveal toggle & TagInput Enter creation
    const pwdField = page.getByTestId('playground-password-field')
    await expect(pwdField).toHaveAttribute('type', 'password')
    const tagEntry = page.getByTestId('playground-tag-input-entry')
    await tagEntry.click()
    await tagEntry.fill('独立动画')
    await expect(tagEntry).toHaveValue('独立动画')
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

    // 7. Lightbox open, filmstrip optical clearance, overlay thumbnail ripple, zoom to 150%, and Escape dismiss
    await page.getByTestId('open-lightbox-btn').click()
    const lb = page.getByTestId('playground-lightbox')
    await expect(lb).toBeVisible()
    const filmstripTopGap = await page.evaluate(() => {
      const strip = document.querySelector('.dkf-lightbox__filmstrip')?.getBoundingClientRect()
      const activeThumb = document.querySelector('.dkf-lightbox__thumb[data-active="true"]')?.getBoundingClientRect()
      return strip && activeThumb ? activeThumb.top - strip.top : -1
    })
    expect(filmstripTopGap).toBeGreaterThanOrEqual(3)

    const secondThumb = page.getByTestId('playground-lightbox-thumb-1')
    const thumbBox = await secondThumb.boundingBox()
    expect(thumbBox).not.toBeNull()
    await page.mouse.move(thumbBox!.x + thumbBox!.width / 2, thumbBox!.y + thumbBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(45)
    const lbThumbRipple = await secondThumb.evaluate(el => {
      const layer = el.querySelector<HTMLElement>(':scope > .dkf-ripple-layer--overlay')
      return {
        hasOverlay: layer !== null,
        zIndex: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : 0,
      }
    })
    await page.mouse.up()
    expect(lbThumbRipple.hasOverlay).toBe(true)
    expect(lbThumbRipple.zIndex).toBeGreaterThanOrEqual(3)

    await page.getByTestId('playground-lightbox-zoom-in').click()
    await expect(lb).toContainText('150%')
    await page.keyboard.press('Escape')
    await expect(lb).toBeHidden()

    // 8. CheckCard overlay ripple stays strictly inside __stage without leaking into caption
    const checkCard = page.getByTestId('playground-checkcard-sakura-train')
    await checkCard.scrollIntoViewIfNeeded()
    const ccBox = await checkCard.locator('.dkf-check-card__stage').boundingBox()
    expect(ccBox).not.toBeNull()
    await page.mouse.move(ccBox!.x + ccBox!.width / 2, ccBox!.y + ccBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(45)
    const checkCardRipple = await checkCard.evaluate(el => {
      const directLayer = el.querySelector(':scope > .dkf-ripple-layer') !== null
      const stage = el.querySelector<HTMLElement>('.dkf-check-card__stage')
      const layer = stage?.querySelector<HTMLElement>(':scope > .dkf-ripple-layer--overlay') ?? null
      return {
        directLayer,
        hasOverlay: layer !== null,
        zIndex: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : 0,
      }
    })
    await page.mouse.up()
    expect(checkCardRipple.directLayer).toBe(false)
    expect(checkCardRipple.hasOverlay).toBe(true)
    expect(checkCardRipple.zIndex).toBeGreaterThanOrEqual(3)

    // 8. Checkbox/Radio rows preserve unclipped 8px hover/focus halos & ColorPicker plane keeps overflow: visible for corner thumbs
    const rowOverflows = await page.evaluate(() => {
      const cbRow = document.querySelector('.dkf-checkbox-row')
      const radioRow = document.querySelector('.dkf-radio-row')
      return {
        cbOverflowX: cbRow ? getComputedStyle(cbRow).overflowX : 'missing',
        cbOverflowY: cbRow ? getComputedStyle(cbRow).overflowY : 'missing',
        radioOverflowX: radioRow ? getComputedStyle(radioRow).overflowX : 'missing',
        radioOverflowY: radioRow ? getComputedStyle(radioRow).overflowY : 'missing',
      }
    })
    expect(rowOverflows.cbOverflowX).not.toMatch(/clip|hidden/)
    expect(rowOverflows.cbOverflowY).not.toMatch(/clip|hidden/)
    expect(rowOverflows.radioOverflowX).not.toMatch(/clip|hidden/)
    expect(rowOverflows.radioOverflowY).not.toMatch(/clip|hidden/)

    await page.getByTestId('playground-alpha-picker-trigger').click()
    const pickerPlane = page.getByTestId('color-picker-plane')
    await expect(pickerPlane).toBeVisible()
    const planeOverflow = await pickerPlane.evaluate(el => getComputedStyle(el).overflow)
    expect(planeOverflow).toBe('visible')
    await page.keyboard.press('Escape')
  })

  test('renders cleanly on 390x844 mobile viewport with damped bottom drawer and zero horizontal overflow', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')
    const stage = page.getByTestId('dev-components-stage')
    await expect(stage).toBeVisible()
    await expect(stage).toHaveAttribute('data-hydrated', 'true')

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
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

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
    const tileCard = page.getByTestId('playground-thumb-card-1')
    await expect(tileCard).toHaveAttribute('data-layout', 'tile')
    await tileCard.scrollIntoViewIfNeeded()
    const tileBox = await tileCard.boundingBox()
    expect(tileBox).not.toBeNull()
    await page.mouse.move(tileBox!.x + tileBox!.width / 2, tileBox!.y + tileBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(45)
    const tileRipple = await tileCard.evaluate(el => {
      const layer = el.querySelector<HTMLElement>(':scope > .dkf-ripple-layer--overlay')
      return {
        hasOverlay: layer !== null,
        zIndex: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : 0,
      }
    })
    await page.mouse.up()
    expect(tileRipple.hasOverlay).toBe(true)
    expect(tileRipple.zIndex).toBeGreaterThanOrEqual(3)

    // 5. Burst 3 multi-line toasts, hover region, verify progress animation pauses & cards do not overlap
    await page.getByTestId('burst-toasts-btn').click()
    await expect
      .poll(() => page.locator('[data-testid="toast-stack-region"] .dkf-toast-card').count())
      .toBe(3)

    const region = page.getByTestId('toast-stack-region')
    await region.hover()

    await expect
      .poll(async () =>
        page.evaluate(() => {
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
          return {
            allPaused: playStates.length === 3 && playStates.every(s => s === 'paused'),
            hasOverlap,
          }
        }),
      )
      .toEqual({ allPaused: true, hasOverlap: false })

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

    // 2. Risk-tiered AlertModal: L1 success soft-dismiss (vibrant non-grayscale backdrop) vs L2 mandatory pendulum swing (outside click + Escape)
    // Also verify Exit Payload Retention on EVERY frame of [data-ending-style] (zero template fallback flash, zero root-swap animation kill)
    await page.getByTestId('dev-hub-alert-success').click()
    const alertModal = page.getByTestId('shell-alert-modal')
    await expect(alertModal).toBeVisible()
    await expect(alertModal).toHaveAttribute('data-dismissible', 'true')
    const softBackdropFilter = await page
      .getByTestId('shell-alert-modal-backdrop')
      .evaluate(el => getComputedStyle(el).backdropFilter)
    expect(softBackdropFilter).not.toContain('grayscale')

    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="shell-alert-modal"]') as HTMLElement | null
      const samples: Array<{ title: string; desc: string; severity: string | null; dismissible: string | null; ending: boolean }> = []
      ;(window as unknown as { __dkfExitLog?: typeof samples }).__dkfExitLog = samples
      if (!el) return
      const record = () => {
        if (!el.isConnected) return
        if (el.hasAttribute('data-ending-style')) {
          samples.push({
            title: el.querySelector('.dkf-alert-modal__title')?.textContent?.trim() ?? '',
            desc: el.querySelector('.dkf-alert-modal__desc')?.textContent?.trim() ?? '',
            severity: el.getAttribute('data-severity'),
            dismissible: el.getAttribute('data-dismissible'),
            ending: true,
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(el, { attributes: true, subtree: true, childList: true, characterData: true })
      const tick = () => {
        record()
        if (el.isConnected) {
          requestAnimationFrame(tick)
        } else {
          mo.disconnect()
        }
      }
      requestAnimationFrame(tick)
    })
    await page.mouse.click(36, 36)
    await expect(alertModal).toBeHidden()
    const softExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfExitLog?: Array<{ title: string; desc: string; severity: string | null; dismissible: string | null; ending: boolean }> }).__dkfExitLog ?? [],
    )
    expect(softExitSamples.length).toBeGreaterThan(0)
    for (const s of softExitSamples) {
      expect(s.title).toBe('投稿发布成功')
      expect(s.desc.length).toBeGreaterThan(6)
      expect(s.severity).toBe('success')
      expect(s.dismissible).toBe('true')
    }

    await page.getByTestId('dev-hub-alert-mandatory').click()
    await expect(alertModal).toBeVisible()
    await expect(alertModal).toHaveAttribute('data-dismissible', 'false')
    const blockingBackdropFilter = await page
      .getByTestId('shell-alert-modal-backdrop')
      .evaluate(el => getComputedStyle(el).backdropFilter)
    expect(blockingBackdropFilter).toContain('grayscale')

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

    await page.keyboard.press('Escape')
    await expect(alertModal).toBeVisible()
    await expect(alertModal).toHaveAttribute('data-swing-count', '3')
    await expect(alertModal).toHaveAttribute('data-swing-parity', 'odd')

    // Mandatory L2 alert MUST play [data-ending-style] with original title & dismissible="false" (never root-swap unmount)
    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="shell-alert-modal"]') as HTMLElement | null
      const samples: Array<{ title: string; desc: string; severity: string | null; dismissible: string | null }> = []
      ;(window as unknown as { __dkfMandatoryExitLog?: typeof samples }).__dkfMandatoryExitLog = samples
      if (!el) return
      const record = () => {
        if (!el.isConnected) return
        if (el.hasAttribute('data-ending-style')) {
          samples.push({
            title: el.querySelector('.dkf-alert-modal__title')?.textContent?.trim() ?? '',
            desc: el.querySelector('.dkf-alert-modal__desc')?.textContent?.trim() ?? '',
            severity: el.getAttribute('data-severity'),
            dismissible: el.getAttribute('data-dismissible'),
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(el, { attributes: true, subtree: true, childList: true, characterData: true })
      const tick = () => {
        record()
        if (el.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })
    await page.getByTestId('shell-alert-modal-ack').click()
    await expect(alertModal).toBeHidden()
    const mandatoryExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfMandatoryExitLog?: Array<{ title: string; desc: string; severity: string | null; dismissible: string | null }> }).__dkfMandatoryExitLog ?? [],
    )
    expect(mandatoryExitSamples.length).toBeGreaterThan(0)
    for (const s of mandatoryExitSamples) {
      expect(s.title).toContain('恢复码')
      expect(s.desc.length).toBeGreaterThan(6)
      expect(s.dismissible).toBe('false')
    }

    // Global Confirm AlertDialog MUST retain danger severity & original title during [data-ending-style]
    await page.getByTestId('dev-hub-confirm-btn').click()
    const confirmModal = page.getByTestId('shell-confirm-dialog')
    await expect(confirmModal).toBeVisible()
    await expect(confirmModal).toHaveAttribute('data-severity', 'danger')
    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="shell-confirm-dialog"]') as HTMLElement | null
      const samples: Array<{ title: string; desc: string; severity: string | null }> = []
      ;(window as unknown as { __dkfConfirmExitLog?: typeof samples }).__dkfConfirmExitLog = samples
      if (!el) return
      const record = () => {
        if (!el.isConnected) return
        if (el.hasAttribute('data-ending-style')) {
          samples.push({
            title: el.querySelector('.dkf-alert-modal__title')?.textContent?.trim() ?? '',
            desc: el.querySelector('.dkf-alert-modal__desc')?.textContent?.trim() ?? '',
            severity: el.getAttribute('data-severity'),
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(el, { attributes: true, subtree: true, childList: true, characterData: true })
      const tick = () => {
        record()
        if (el.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })
    await page.getByTestId('shell-confirm-dialog-cancel').click()
    await expect(confirmModal).toBeHidden()
    const confirmExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfConfirmExitLog?: Array<{ title: string; desc: string; severity: string | null }> }).__dkfConfirmExitLog ?? [],
    )
    expect(confirmExitSamples.length).toBeGreaterThan(0)
    for (const s of confirmExitSamples) {
      expect(s.severity).toBe('danger')
      expect(s.title.length).toBeGreaterThan(0)
      expect(s.title).not.toMatch(/DokiDoki (?:提示您|Notice)/)
      expect(s.desc.length).toBeGreaterThan(4)
    }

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

  test('verifies Dialog nested TagInput Portal + unsavedChanges guard, landscape-phone AlertModal/Drawer scroll, 24-item Menu containment, O(1) ripples, MediaImage spoiler, and SPA soft navigation', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    // 1. SPA Soft Navigation continuity across /dev -> /dev/components -> /dev -> / (zero hard reloads)
    await page.setViewportSize({ width: 1280, height: 620 })
    await page.goto('/dev', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-hub-ripple-delegation-count')).toHaveText('1')

    // Verify RTL toggle mirrors CapsuleSlider fill bar from right edge natively via CSS
    await page.getByTestId('dev-hub-dir-toggle-rtl').click()
    const rtlClip = await page
      .getByTestId('dev-hub-rtl-slider-stage')
      .locator('.dkf-capsule-slider__layer--fill')
      .evaluate(el => getComputedStyle(el).clipPath)
    expect(rtlClip).toMatch(/inset\(0(?:px)? 0(?:%|px) 0(?:px)? 28%\)/)
    await page.getByTestId('dev-hub-dir-toggle-ltr').click()

    await page.evaluate(() => {
      ;(window as unknown as { __dkfSpaAlive?: string }).__dkfSpaAlive = 'yes'
    })
    await page.getByTestId('dev-hub-goto-components').click()
    await expect(page.getByTestId('dev-components-stage')).toBeVisible()
    expect(
      await page.evaluate(() => (window as unknown as { __dkfSpaAlive?: string }).__dkfSpaAlive),
    ).toBe('yes')

    await page.getByTestId('playground-goto-dev-hub').click()
    await expect(page.getByTestId('dev-hub-stage')).toBeVisible()
    expect(
      await page.evaluate(() => (window as unknown as { __dkfSpaAlive?: string }).__dkfSpaAlive),
    ).toBe('yes')

    await page.getByTestId('dev-hub-goto-components').click()
    await expect(page.getByTestId('dev-components-stage')).toBeVisible()
    expect(
      await page.evaluate(() => (window as unknown as { __dkfSpaAlive?: string }).__dkfSpaAlive),
    ).toBe('yes')

    // 2. Dialog with nested TagInput Portal suggestions (escapes overflow: clip), optical bleed & unsavedChanges swing guard
    await page.getByTestId('open-demo-dialog-btn').click()
    const demoDialog = page.getByTestId('playground-demo-dialog')
    await expect(demoDialog).toBeVisible()

    const dialogBleed = await page.evaluate(() => {
      const vp = document.querySelector('[data-testid="playground-demo-dialog-scroll-viewport"]')?.getBoundingClientRect()
      const field = document.querySelector('[data-testid="dialog-title-input"]')?.closest('.dkf-field')?.getBoundingClientRect()
      return {
        leftGap: vp && field ? Math.round(field.left - vp.left) : -1,
        rightGap: vp && field ? Math.round(vp.right - field.right) : -1,
      }
    })
    expect(dialogBleed.leftGap).toBeGreaterThanOrEqual(8)
    expect(dialogBleed.rightGap).toBeGreaterThanOrEqual(12)

    const nestedTagEntry = page.getByTestId('dialog-nested-tag-input-entry')
    await nestedTagEntry.focus()
    const nestedSuggestions = page.getByTestId('dialog-nested-tag-input-suggestions')
    await expect(nestedSuggestions).toBeVisible()
    const suggestBox = await nestedSuggestions.boundingBox()
    expect(suggestBox).not.toBeNull()
    expect(suggestBox!.height).toBeGreaterThan(36)
    await page.getByTestId('dialog-nested-tag-input-suggest-透明水彩').dispatchEvent('mousedown')
    await expect(page.getByTestId('dialog-nested-tag-input')).toContainText('透明水彩')

    // Pressing Escape dismisses nested TagInput suggestions WITHOUT closing parent Dialog
    await page.keyboard.press('Escape')
    await expect(nestedSuggestions).toBeHidden()
    await expect(demoDialog).toBeVisible()

    // Toggle unsavedChanges on -> blank-space backdrop click and Escape swing instead of dismissing
    await page.getByTestId('dialog-unsaved-switch').click()
    await page.mouse.click(20, 20)
    await expect(demoDialog).toBeVisible()
    await expect(demoDialog).toHaveAttribute('data-swing-count', '1')
    await page.keyboard.press('Escape')
    await expect(demoDialog).toBeVisible()
    await expect(demoDialog).toHaveAttribute('data-swing-count', '2')
    await page.getByTestId('dialog-force-cancel-btn').click()
    await expect(demoDialog).toBeHidden()

    // 2b. RichCommentBox preserves height across Write -> Preview (0px collapse)
    const richWriteStage = page.getByTestId('playground-rich-comment').locator('.dkf-rich-comment__write-stage')
    await richWriteStage.scrollIntoViewIfNeeded()
    const writeH = (await richWriteStage.boundingBox())?.height ?? 0
    await page.getByTestId('playground-rich-comment-mode-preview').click()
    const previewH = (await page.getByTestId('playground-rich-comment-preview').boundingBox())?.height ?? 0
    expect(writeH).toBeGreaterThan(80)
    expect(previewH).toBeGreaterThanOrEqual(Math.floor(writeH) - 1)
    await page.getByTestId('playground-rich-comment-mode-write').click()

    // 2c. Slider overscroll rubber-banding stretches track via pure transform and releases cleanly
    const sliderTrack = page.getByTestId('playground-slider-buffered').locator('.dkf-slider__track')
    await sliderTrack.scrollIntoViewIfNeeded()
    const sBox = await sliderTrack.boundingBox()
    expect(sBox).not.toBeNull()
    await page.mouse.move(sBox!.x + sBox!.width * 0.5, sBox!.y + sBox!.height / 2)
    await page.mouse.down()
    await page.mouse.move(sBox!.x + sBox!.width + 80, sBox!.y + sBox!.height / 2, { steps: 4 })
    const overscrollState = await sliderTrack.evaluate(el => ({
      overscrolling: el.dataset.overscrolling ?? '',
      transform: el.style.transform,
    }))
    expect(overscrollState.overscrolling).toBe('end')
    expect(overscrollState.transform).toContain('translate3d(')
    await page.mouse.up()
    await expect.poll(() => sliderTrack.evaluate(el => el.dataset.overscrolling ?? '')).toBe('')

    // 2d. Lightbox 1x pull-down-to-dismiss gesture dims backdrop and exits smoothly without snapping back to (0,0) or flashing opaque black
    await page.getByTestId('open-lightbox-btn').scrollIntoViewIfNeeded()
    await page.getByTestId('open-lightbox-btn').click()
    const lbPopup = page.getByTestId('playground-lightbox')
    await expect(lbPopup).toBeVisible()
    const lbStage = page.getByTestId('playground-lightbox-stage')
    const lbBox = await lbStage.boundingBox()
    expect(lbBox).not.toBeNull()
    const cx = lbBox!.x + lbBox!.width / 2
    const cy = lbBox!.y + lbBox!.height / 2
    await page.mouse.move(cx, cy)
    await page.mouse.down()
    await page.mouse.move(cx, cy + 165, { steps: 6 })
    await page.evaluate(() => {
      const popup = document.querySelector('[data-testid="playground-lightbox"]') as HTMLElement | null
      const media = document.querySelector('[data-testid="playground-lightbox-media"]') as HTMLElement | null
      const samples: Array<{ transform: string; bg: string }> = []
      ;(window as unknown as { __dkfLbExitLog?: typeof samples }).__dkfLbExitLog = samples
      if (!popup || !media) return
      const record = () => {
        if (!popup.isConnected) return
        if (popup.hasAttribute('data-ending-style')) {
          samples.push({
            transform: media.style.transform,
            bg: popup.style.backgroundColor,
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(popup, { attributes: true })
      const tick = () => {
        record()
        if (popup.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })
    await page.mouse.up()
    await expect(lbPopup).toBeHidden()
    const lbExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfLbExitLog?: Array<{ transform: string; bg: string }> }).__dkfLbExitLog ?? [],
    )
    expect(lbExitSamples.length).toBeGreaterThan(0)
    for (const s of lbExitSamples) {
      expect(s.transform).not.toContain('translate3d(0.0px, 0.0px, 0)')
      expect(s.bg).not.toBe('')
    }

    // 3. 24-item DropdownMenu stays viewport-bounded and scrollable
    await page.getByTestId('open-long-dropdown-btn').click()
    const longMenu = page.getByTestId('playground-long-dropdown-menu')
    await expect(longMenu).toBeVisible()
    const menuMetrics = await longMenu.evaluate(el => ({
      h: Math.round(el.getBoundingClientRect().height),
      scrollH: el.scrollHeight,
      clientH: el.clientHeight,
    }))
    expect(menuMetrics.h).toBeLessThanOrEqual(600)
    expect(menuMetrics.scrollH).toBeGreaterThan(menuMetrics.clientH)
    await page.keyboard.press('Escape')

    // 4. O(1) delegated ripple on removable Tag + DatePicker calendar day cell + MediaImage spoiler reveal
    const removableTagAction = page.getByTestId('playground-removable-tag').locator('.dkf-tag__action')
    await removableTagAction.scrollIntoViewIfNeeded()
    const rBox = await removableTagAction.boundingBox()
    expect(rBox).not.toBeNull()
    await page.mouse.move(rBox!.x + rBox!.width / 2, rBox!.y + rBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(45)
    expect(await removableTagAction.locator('.dkf-ripple-wave').count()).toBeGreaterThanOrEqual(1)
    await page.mouse.up()

    await page.getByTestId('playground-date-picker').scrollIntoViewIfNeeded()
    await page.getByTestId('playground-date-picker').click()
    const dayCell = page.getByTestId('playground-date-picker-day-25')
    await expect(dayCell).toBeVisible()
    await dayCell.scrollIntoViewIfNeeded()
    const dBox = await dayCell.boundingBox()
    expect(dBox).not.toBeNull()
    await page.mouse.move(dBox!.x + dBox!.width / 2, dBox!.y + dBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(45)
    expect(await dayCell.locator('.dkf-ripple-wave').count()).toBeGreaterThanOrEqual(1)
    await page.mouse.up()
    await page.keyboard.press('Escape')

    const spoilerMedia = page.getByTestId('playground-media-spoiler')
    await expect(spoilerMedia).toHaveAttribute('data-spoiler-hidden', 'true')
    await expect(page.getByTestId('playground-media-normal')).toHaveAttribute('data-state', 'loaded')
    await page.getByTestId('playground-media-spoiler-reveal').click()
    await expect(spoilerMedia).not.toHaveAttribute('data-spoiler-hidden', 'true')
    await expect(spoilerMedia).toHaveAttribute('data-state', 'loaded')

    // 5. Landscape phone (844x390): long AlertModal keeps CTA inside viewport + bottom Drawer scrolls to last switch
    await page.setViewportSize({ width: 844, height: 390 })
    await page.getByTestId('open-long-alert-btn').click()
    const longAlert = page.getByTestId('shell-alert-modal')
    await expect(longAlert).toBeVisible()
    const ackBtn = page.getByTestId('shell-alert-modal-ack')
    await expect
      .poll(async () => {
        const b = await ackBtn.boundingBox()
        return b ? b.y + b.height : 9999
      })
      .toBeLessThanOrEqual(390)
    const alertScrollOk = await longAlert.locator('.dkf-alert-modal__scroll .dkf-scroll-area__viewport').evaluate(el => {
      const sh = el.scrollHeight
      const ch = el.clientHeight
      el.scrollTop = sh - ch
      return sh > ch + 10 && el.scrollTop > 10
    })
    expect(alertScrollOk).toBe(true)
    await ackBtn.click()
    await expect(longAlert).toBeHidden()

    await page.getByTestId('open-bottom-drawer-btn').click()
    const drawerViewport = page.getByTestId('playground-bottom-drawer-scroll-viewport')
    await expect(drawerViewport).toBeVisible()
    const drawerBleed = await page.evaluate(() => {
      const vp = document.querySelector('[data-testid="playground-bottom-drawer-scroll-viewport"]')?.getBoundingClientRect()
      const cards = [...document.querySelectorAll('[data-testid="playground-bottom-drawer"] .dkf-radio-card')].map(el =>
        el.getBoundingClientRect(),
      )
      const minLeft = cards.length > 0 ? Math.min(...cards.map(r => r.left)) : -1
      const maxRight = cards.length > 0 ? Math.max(...cards.map(r => r.right)) : 99999
      return {
        leftGap: vp && minLeft >= 0 ? Math.round(minLeft - vp.left) : -1,
        rightGap: vp && maxRight < 99999 ? Math.round(vp.right - maxRight) : -1,
      }
    })
    expect(drawerBleed.leftGap).toBeGreaterThanOrEqual(8)
    expect(drawerBleed.rightGap).toBeGreaterThanOrEqual(12)
    const drawerScrollOk = await drawerViewport.evaluate(el => {
      const sh = el.scrollHeight
      const ch = el.clientHeight
      el.scrollTop = sh - ch
      return sh > ch + 20 && el.scrollTop > 20
    })
    expect(drawerScrollOk).toBe(true)
    await page.getByTestId('bottom-drawer-last-switch').click()

    // Scroll back to top of bottom drawer, enable unsavedChanges -> backdrop press & Escape emit axial nudge
    await drawerViewport.evaluate(el => {
      el.scrollTop = 0
    })
    await page.getByTestId('bottom-drawer-unsaved-switch').click()
    const bottomDrawer = page.getByTestId('playground-bottom-drawer')
    await page.mouse.click(20, 20)
    await expect(bottomDrawer).toBeVisible()
    await expect(bottomDrawer).toHaveAttribute('data-nudge-count', '1')
    await expect(bottomDrawer).toHaveAttribute('data-nudge-parity', 'odd')
    await page.keyboard.press('Escape')
    await expect(bottomDrawer).toBeVisible()
    await expect(bottomDrawer).toHaveAttribute('data-nudge-count', '2')
    await expect(bottomDrawer).toHaveAttribute('data-nudge-parity', 'even')
    await page.getByTestId('bottom-drawer-apply-btn').click()
    await expect(bottomDrawer).toBeHidden()

    // 6. Final SPA hop back to / via BrandLogo preserving in-memory marker
    await page.locator('.dkf-shell-brand').first().click()
    await expect(page).toHaveURL(/\/$/)
    expect(
      await page.evaluate(() => (window as unknown as { __dkfSpaAlive?: string }).__dkfSpaAlive),
    ).toBe('yes')
    expect(errors).toEqual([])
  })

  test('verifies choreography primitives, dual-track reduced-motion, 1:1 skeleton parity, dirty Dialog/Drawer explicit close confirmation, ContextMenu submenu instant inheritance, Drawer fast-exit frames, and 5-locale CJK font routing', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    // 1. Zero nested interactive [role="button"] violations anywhere on /dev/components
    expect(
      await page.evaluate(() => document.querySelectorAll('[role="button"] button, [role="button"] a').length),
    ).toBe(0)

    // 2. SkeletonThumbCard vs ThumbCard 1:1 height parity across grid, list, and tile modes
    for (const mode of ['grid', 'list', 'tile'] as const) {
      await page.getByTestId(`playground-card-layout-switch-${mode}`).scrollIntoViewIfNeeded()
      await page.getByTestId(`playground-card-layout-switch-${mode}`).click()
      await expect(page.getByTestId('playground-skeleton-parity-grid')).toHaveAttribute('data-view', mode)
      const deltaPx = await page.evaluate(() => {
        const skel = document.querySelector('[data-testid="playground-skeleton-card"]')?.getBoundingClientRect()
        const real = document.querySelector('[data-testid="playground-skeleton-compare-card"]')?.getBoundingClientRect()
        return skel && real ? Math.abs(skel.height - real.height) : 999
      })
      expect(deltaPx, `SkeletonThumbCard height parity in ${mode} mode`).toBeLessThanOrEqual(2)
    }
    await page.getByTestId('playground-card-layout-switch-grid').click()

    // 3. Dual-track reduced-motion keeps indeterminate ProgressBar pulsing (never frozen static full-width)
    await page.getByTestId('progress-indeterminate-switch').scrollIntoViewIfNeeded()
    await page.getByTestId('progress-indeterminate-switch').click()
    await page.evaluate(() => {
      document.documentElement.dataset.reducedMotion = 'true'
    })
    const reducedProgress = await page.evaluate(() => {
      const wave1 = document.querySelector('[data-testid="playground-progress-bar-main"] .dkf-progress-bar__wave--1')
      const style = wave1 ? getComputedStyle(wave1) : null
      return {
        animationName: style?.animationName ?? '',
        playState: style?.animationPlayState ?? '',
      }
    })
    expect(reducedProgress.animationName).toBe('dkf-reduced-pulse')
    expect(reducedProgress.playState).toBe('running')
    await page.evaluate(() => {
      document.documentElement.dataset.reducedMotion = 'false'
    })

    // 4. Choreography primitives: FluidCollection, MorphSwap, CollapsibleRegion, HoldButton, CoverAtmosphereScope
    const choreo = page.getByTestId('section-choreography')
    await choreo.scrollIntoViewIfNeeded()
    await page.getByTestId('fluid-shuffle-btn').click()
    await page.getByTestId('fluid-add-btn').click()
    await page.getByTestId('fluid-remove-btn').click()
    await page.getByTestId('fluid-layout-segmented-list').click()
    await expect(page.getByTestId('playground-fluid-grid')).toHaveAttribute('data-view', 'list')

    await page.getByTestId('playground-morph-segmented-syncing').click()
    await expect(page.getByTestId('playground-morph-swap')).toContainText('云端同步中')

    await page.getByTestId('playground-collapsible-toggle').click()
    await expect(page.getByTestId('playground-collapsible-region')).toHaveAttribute('data-open', 'false')

    // HoldButton: early release (180ms) must NOT fire; full hold (900ms) fires once
    const holdBtn = page.getByTestId('playground-hold-btn')
    await holdBtn.scrollIntoViewIfNeeded()
    const holdBox = await holdBtn.boundingBox()
    expect(holdBox).not.toBeNull()
    await page.mouse.move(holdBox!.x + holdBox!.width / 2, holdBox!.y + holdBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(180)
    await page.mouse.up()
    await expect(page.getByTestId('playground-hold-counter')).toContainText('0')

    await page.mouse.down()
    await page.waitForTimeout(900)
    await page.mouse.up()
    await expect(page.getByTestId('playground-hold-counter')).toContainText('1')

    // CoverAtmosphereScope changes local accent without tinting global #ffffff body
    await page.getByTestId('playground-cover-scope-segmented-solar').click()
    const coverAudit = await page.evaluate(() => {
      const scope = document.querySelector('[data-testid="playground-cover-atmosphere-scope"]') as HTMLElement | null
      return {
        localAccent: scope?.style.getPropertyValue('--dkf-local-accent') ?? '',
        fallback: scope?.getAttribute('data-cover-fallback') ?? '',
        bodyBg: getComputedStyle(document.body).backgroundColor,
      }
    })
    expect(coverAudit.localAccent.length).toBeGreaterThan(0)
    expect(coverAudit.fallback).toBe('false')
    expect(coverAudit.bodyBg).toBe('rgb(255, 255, 255)')

    await page.getByTestId('playground-cover-scope-segmented-mono').click()
    await expect(page.getByTestId('playground-cover-atmosphere-scope')).toHaveAttribute('data-cover-fallback', 'true')
    expect(errors).toEqual([])
  })

  test('verifies dirty Dialog/Drawer explicit close confirmation, Drawer fast-exit frames, ContextMenu submenu instant inheritance, and /dev 5-locale CJK font routing', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    // 5. Dirty Dialog & Drawer: explicit top-right × opens discard confirmation instead of deadlocking + Drawer fast-exit frame check
    await page.getByTestId('open-demo-dialog-btn').scrollIntoViewIfNeeded()
    await page.getByTestId('open-demo-dialog-btn').click()
    const demoDialog = page.getByTestId('playground-demo-dialog')
    await expect(demoDialog).toBeVisible()
    await page.getByTestId('dialog-unsaved-switch').click()
    await page.getByTestId('playground-demo-dialog-close').click()
    const discardConfirm = page.getByTestId('shell-confirm-dialog')
    await expect(discardConfirm).toBeVisible()
    await page.getByTestId('shell-confirm-dialog-cancel').click()
    await expect(discardConfirm).toBeHidden()
    await expect(demoDialog).toBeVisible()

    await page.getByTestId('playground-demo-dialog-close').click()
    await expect(discardConfirm).toBeVisible()
    await page.getByTestId('shell-confirm-dialog-confirm').click()
    await expect(demoDialog).toBeHidden()

    await page.getByTestId('open-bottom-drawer-btn').click()
    const bottomDrawer = page.getByTestId('playground-bottom-drawer')
    await expect(bottomDrawer).toBeVisible()
    await page.getByTestId('bottom-drawer-unsaved-switch').click()

    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="playground-bottom-drawer"]') as HTMLElement | null
      const samples: Array<{ pointerEvents: string; timing: string }> = []
      ;(window as unknown as { __dkfDrawerExitLog?: typeof samples }).__dkfDrawerExitLog = samples
      if (!el) return
      const record = () => {
        if (!el.isConnected) return
        if (el.hasAttribute('data-ending-style')) {
          const cs = getComputedStyle(el)
          samples.push({
            pointerEvents: cs.pointerEvents,
            timing: cs.transitionTimingFunction,
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(el, { attributes: true })
      const tick = () => {
        record()
        if (el.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })

    await page.getByTestId('playground-bottom-drawer-close').click()
    await expect(discardConfirm).toBeVisible()
    await page.getByTestId('shell-confirm-dialog-confirm').click()
    await expect(bottomDrawer).toBeHidden()

    const drawerExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfDrawerExitLog?: Array<{ pointerEvents: string; timing: string }> }).__dkfDrawerExitLog ?? [],
    )
    expect(drawerExitSamples.length).toBeGreaterThan(0)
    for (const s of drawerExitSamples) {
      expect(s.pointerEvents).toBe('none')
      expect(s.timing).toContain('cubic-bezier(0.6, 0, 1, 0.8)')
    }

    // 6. ContextMenu submenu inherits data-instant="true"
    await page.getByTestId('playground-context-stage').scrollIntoViewIfNeeded()
    await page.getByTestId('playground-context-stage').click({ button: 'right' })
    const ctxMenu = page.getByTestId('playground-context-menu')
    await expect(ctxMenu).toBeVisible()
    await expect(ctxMenu).toHaveAttribute('data-instant', 'true')
    await page.getByTestId('playground-context-menu-ctx-quality-sub').hover()
    const ctxSub = page.getByTestId('playground-context-menu-ctx-quality-sub-popup')
    await expect(ctxSub).toBeVisible()
    await expect(ctxSub).toHaveAttribute('data-instant', 'true')
    await page.keyboard.press('Escape')

    // 7. /dev five-locale CJK font routing & theme-color / ViewportPort telemetry
    await page.getByTestId('playground-goto-dev-hub').click()
    await expect(page.getByTestId('dev-hub-stage')).toBeVisible()
    const localeFonts = await page.evaluate(() => ({
      sc: getComputedStyle(document.querySelector('[data-testid="dev-hub-lang-specimen-zh-Hans"]')!).fontFamily,
      tc: getComputedStyle(document.querySelector('[data-testid="dev-hub-lang-specimen-zh-Hant"]')!).fontFamily,
      ja: getComputedStyle(document.querySelector('[data-testid="dev-hub-lang-specimen-ja"]')!).fontFamily,
      ko: getComputedStyle(document.querySelector('[data-testid="dev-hub-lang-specimen-ko"]')!).fontFamily,
      themeColor: document.querySelector('[data-testid="dev-hub-theme-color"]')?.textContent?.trim() ?? '',
      chromeMetrics: document.querySelector('[data-testid="dev-hub-chrome-metrics"]')?.textContent?.trim() ?? '',
    }))
    expect(localeFonts.sc).toContain('SC')
    expect(localeFonts.tc).toContain('TC')
    expect(localeFonts.ja).toContain('JP')
    expect(localeFonts.ko).toContain('KR')
    expect(localeFonts.themeColor).toBe('#ffffff')
    expect(localeFonts.chromeMetrics).toContain('top 0px')

    expect(errors).toEqual([])
  })

  test('verifies genuine two-tone AlertModal tray & staged choreography, solid button active shadow collapse, Switch/Segmented/Dialog 1:1 pointer drag, background Dialog deference, RollingNumber demo, and ThumbCard focus deference', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    const extractAlpha = (rgba: string) => {
      const m = rgba.match(/rgba?\([^,]+,[^,]+,[^,]+(?:,\s*([0-9.]+))?\)/)
      return m ? (m[1] !== undefined ? Number(m[1]) : 1) : -1
    }

    // 1. AlertModal genuine two-tone borderless tray (Light & Dark) + staged entrance timing + fast exit frame
    for (const theme of ['light', 'dark'] as const) {
      if (theme === 'dark') {
        await page.getByTestId('theme-toggle-btn').click()
        await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
        await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()
      }
      await page.getByTestId('open-long-alert-btn').scrollIntoViewIfNeeded()
      await page.getByTestId('open-long-alert-btn').click()
      const alertModal = page.getByTestId('shell-alert-modal')
      await expect(alertModal).toBeVisible()

      const trayAudit = await alertModal.evaluate(el => {
        const scroll = el.querySelector('.dkf-alert-modal__scroll') as HTMLElement
        const body = el.querySelector('.dkf-alert-modal__body') as HTMLElement
        const icon = el.querySelector('.dkf-alert-modal__icon') as HTMLElement
        const title = el.querySelector('.dkf-alert-modal__title') as HTMLElement
        const desc = el.querySelector('.dkf-alert-modal__desc') as HTMLElement
        const footer = el.querySelector('.dkf-alert-modal__footer') as HTMLElement
        const footerEnd = el.querySelector('.dkf-alert-modal__footer-end') as HTMLElement
        return {
          modalBg: getComputedStyle(el).backgroundColor,
          scrollBg: getComputedStyle(scroll).backgroundColor,
          scrollShadow: getComputedStyle(scroll).boxShadow,
          scrollBorder: getComputedStyle(scroll).borderBottomWidth,
          bodyAnim: getComputedStyle(body).animationName,
          footerAnim: getComputedStyle(footer).animationName,
          iconDelay: getComputedStyle(icon).animationDelay,
          titleDelay: getComputedStyle(title).animationDelay,
          descDelay: getComputedStyle(desc).animationDelay,
          footerEndDelay: getComputedStyle(footerEnd).animationDelay,
          titleTiming: getComputedStyle(title).animationTimingFunction,
        }
      })

      const modalAlpha = extractAlpha(trayAudit.modalBg)
      const scrollAlpha = extractAlpha(trayAudit.scrollBg)
      expect(scrollAlpha - modalAlpha, `${theme} two-tone tray alpha separation`).toBeGreaterThanOrEqual(0.16)
      expect(trayAudit.scrollShadow).not.toBe('none')
      expect(trayAudit.scrollBorder).toBe('0px')
      expect(trayAudit.bodyAnim).toBe('dkf-alert-body-in')
      expect(trayAudit.footerAnim).toBe('dkf-alert-footer-in')
      expect(trayAudit.iconDelay).toBe('0s')
      expect(trayAudit.titleDelay).toBe('0.07s')
      expect(trayAudit.descDelay).toBe('0.14s')
      expect(trayAudit.footerEndDelay).toBe('0.14s')
      expect(trayAudit.titleTiming).toContain('cubic-bezier(0, 0, 0, 1)')

      // Capture mid-exit frame on close
      await page.evaluate(() => {
        const popup = document.querySelector('[data-testid="shell-alert-modal"]') as HTMLElement | null
        const samples: Array<{ pointerEvents: string; timing: string }> = []
        ;(window as unknown as { __dkfAlertExitLog?: typeof samples }).__dkfAlertExitLog = samples
        if (!popup) return
        const record = () => {
          if (!popup.isConnected) return
          if (popup.hasAttribute('data-ending-style')) {
            const cs = getComputedStyle(popup)
            samples.push({ pointerEvents: cs.pointerEvents, timing: cs.transitionTimingFunction })
          }
        }
        const mo = new MutationObserver(record)
        mo.observe(popup, { attributes: true })
        const tick = () => {
          record()
          if (popup.isConnected) requestAnimationFrame(tick)
          else mo.disconnect()
        }
        requestAnimationFrame(tick)
      })
      await page.getByTestId('shell-alert-modal-ack').click()
      await expect(alertModal).toBeHidden()
      const exitLog = await page.evaluate(
        () => (window as unknown as { __dkfAlertExitLog?: Array<{ pointerEvents: string; timing: string }> }).__dkfAlertExitLog ?? [],
      )
      expect(exitLog.length).toBeGreaterThan(0)
      for (const s of exitLog) {
        expect(s.pointerEvents).toBe('none')
        expect(s.timing).toContain('cubic-bezier(0.6, 0, 1, 0.8)')
      }
    }
    // Restore light mode and wait for circular ViewTransition to finish before pointer-press tests
    await page.getByTestId('theme-toggle-btn').click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('light')
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()

    // 2. Solid primary & danger buttons collapse box-shadow to none on active press (bottom-out shadow collapse)
    for (const btnSelector of [
      '[data-testid="section-actions"] .dkf-btn--filled:not(.dkf-btn--sev-warning):not(.dkf-btn--sev-danger):not(:disabled)',
      '[data-testid="section-actions"] .dkf-btn--filled.dkf-btn--sev-danger:not(:disabled)',
    ]) {
      const btn = page.locator(btnSelector).first()
      await btn.evaluate(el => el.scrollIntoView({ block: 'center' }))
      const restShadow = await btn.evaluate(el => getComputedStyle(el).boxShadow)
      expect(restShadow).not.toBe('none')
      const b = await btn.boundingBox()
      expect(b).not.toBeNull()
      await page.mouse.move(b!.x + b!.width / 2, b!.y + b!.height / 2)
      await page.mouse.down()
      await expect
        .poll(() => btn.evaluate(el => getComputedStyle(el).boxShadow))
        .toBe('none')
      await page.mouse.up()
    }

    // 3. Switch thumb 1:1 horizontal pointer drag-follow + magnetic snap
    const dragSwitch = page.locator('[data-testid="section-selection"] .dkf-switch:not(:disabled)').first()
    await dragSwitch.scrollIntoViewIfNeeded()
    const swBefore = await dragSwitch.getAttribute('aria-checked')
    const swBox = await dragSwitch.boundingBox()
    expect(swBox).not.toBeNull()
    const swStartX = swBefore === 'true' ? swBox!.x + swBox!.width - 6 : swBox!.x + 6
    const swEndX = swBefore === 'true' ? swBox!.x + 4 : swBox!.x + swBox!.width - 4
    await page.mouse.move(swStartX, swBox!.y + swBox!.height / 2)
    await page.mouse.down()
    await page.mouse.move(swEndX, swBox!.y + swBox!.height / 2, { steps: 6 })
    await page.mouse.up()
    await expect(dragSwitch).toHaveAttribute('aria-checked', swBefore === 'true' ? 'false' : 'true')

    // 4. Segmented sliding thumb 1:1 horizontal pointer drag-follow + magnetic snap
    const seg = page.getByTestId('playground-card-layout-switch')
    await seg.scrollIntoViewIfNeeded()
    await page.getByTestId('playground-card-layout-switch-list').click()
    await expect(page.getByTestId('playground-card-layout-switch-list')).toHaveAttribute('aria-checked', 'true')
    const listBox = await page.getByTestId('playground-card-layout-switch-list').boundingBox()
    const tileBox = await page.getByTestId('playground-card-layout-switch-tile').boundingBox()
    expect(listBox).not.toBeNull()
    expect(tileBox).not.toBeNull()
    await page.mouse.move(listBox!.x + listBox!.width / 2, listBox!.y + listBox!.height / 2)
    await page.mouse.down()
    await page.mouse.move(tileBox!.x + tileBox!.width / 2, tileBox!.y + tileBox!.height / 2, { steps: 8 })
    await page.mouse.up()
    await expect(page.getByTestId('playground-card-layout-switch-tile')).toHaveAttribute('aria-checked', 'true')
    await page.getByTestId('playground-card-layout-switch-grid').click()

    // 5. Desktop Dialog title-bar 1:1 drag via standalone CSS translate + background deference + no mid-exit center snap
    await page.getByTestId('open-demo-dialog-btn').scrollIntoViewIfNeeded()
    await page.getByTestId('open-demo-dialog-btn').click()
    const dialog = page.getByTestId('playground-demo-dialog')
    const header = page.getByTestId('playground-demo-dialog-header')
    await expect(dialog).toBeVisible()
    const beforeBox = await dialog.boundingBox()
    const headerBox = await header.boundingBox()
    expect(beforeBox).not.toBeNull()
    expect(headerBox).not.toBeNull()
    await page.mouse.move(headerBox!.x + 80, headerBox!.y + 18)
    await page.mouse.down()
    await page.mouse.move(headerBox!.x + 170, headerBox!.y + 78, { steps: 6 })
    await page.mouse.up()
    const afterBox = await dialog.boundingBox()
    expect(afterBox).not.toBeNull()
    expect(Math.round(afterBox!.x - beforeBox!.x)).toBeGreaterThanOrEqual(75)
    expect(Math.round(afterBox!.y - beforeBox!.y)).toBeGreaterThanOrEqual(45)

    // Enable unsavedChanges & trigger foreground discard AlertDialog -> background Dialog enters optical deference
    await page.getByTestId('dialog-unsaved-switch').click()
    await page.getByTestId('playground-demo-dialog-close').click()
    const confirmModal = page.getByTestId('shell-confirm-dialog')
    await expect(confirmModal).toBeVisible()
    await expect
      .poll(() => dialog.evaluate(el => Number.parseFloat(getComputedStyle(el).opacity)))
      .toBeLessThan(0.9)

    // Record mid-exit drag offset on Dialog while closing via confirm -> must NOT jump back to 0px mid-exit
    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="playground-demo-dialog"]') as HTMLElement | null
      const samples: string[] = []
      ;(window as unknown as { __dkfDlgExitDrag?: string[] }).__dkfDlgExitDrag = samples
      if (!el) return
      const record = () => {
        if (!el.isConnected) return
        if (el.hasAttribute('data-ending-style')) {
          samples.push(el.style.getPropertyValue('--dkf-dialog-drag-x'))
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(el, { attributes: true })
      const tick = () => {
        record()
        if (el.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })
    await page.getByTestId('shell-confirm-dialog-confirm').click()
    await expect(dialog).toBeHidden()
    const dlgExitDrags = await page.evaluate(
      () => (window as unknown as { __dkfDlgExitDrag?: string[] }).__dkfDlgExitDrag ?? [],
    )
    expect(dlgExitDrags.length).toBeGreaterThan(0)
    for (const dx of dlgExitDrags) {
      expect(dx).not.toBe('')
      expect(dx).not.toBe('0px')
    }

    // 6. RollingNumber playground showcase (compact count & timecode) + ThumbCard creator focus deference
    const rollDemo = page.getByTestId('playground-rolling-number-demo')
    await rollDemo.scrollIntoViewIfNeeded()
    await expect(page.getByTestId('playground-rolling-compact')).toHaveText('12.8万')
    await expect(page.getByTestId('playground-rolling-timecode')).toHaveText('04:18')
    await page.getByTestId('playground-rolling-inc').click()
    await expect(page.getByTestId('playground-rolling-compact')).toHaveText('12.9万')
    await expect(page.getByTestId('playground-rolling-timecode')).toHaveText('04:19')
    await expect(page.getByTestId('playground-rolling-timecode')).toHaveAttribute('data-roll-direction', 'up')
    await page.getByTestId('playground-rolling-dec').click()
    await expect(page.getByTestId('playground-rolling-compact')).toHaveText('12.8万')
    await expect(page.getByTestId('playground-rolling-timecode')).toHaveText('04:18')
    await expect(page.getByTestId('playground-rolling-timecode')).toHaveAttribute('data-roll-direction', 'down')

    const pgCard = page.getByTestId('playground-thumb-card-1')
    await pgCard.scrollIntoViewIfNeeded()
    const pgCover = await pgCard.locator('.dkf-thumb-card__cover').boundingBox()
    const pgCreator = await page.getByTestId('playground-thumb-card-1-creator').boundingBox()
    expect(pgCover).not.toBeNull()
    expect(pgCreator).not.toBeNull()
    await page.mouse.move(pgCover!.x + pgCover!.width * 0.4, pgCover!.y + pgCover!.height * 0.5)
    await expect
      .poll(() => pgCard.locator('.dkf-thumb-card__title').evaluate(el => getComputedStyle(el).color))
      .toBe('rgb(240, 110, 142)')
    await page.mouse.move(pgCreator!.x + pgCreator!.width * 0.5, pgCreator!.y + pgCreator!.height * 0.5)
    await expect
      .poll(() => pgCard.locator('.dkf-thumb-card__title').evaluate(el => getComputedStyle(el).color))
      .toBe('rgb(31, 35, 40)')

    // 6b. Switch playground ThumbCard to horizontal list mode and verify clicking right-side body ripples full card
    await page.getByTestId('playground-card-layout-switch-list').click()
    const listBodyBox = await pgCard.locator('.dkf-thumb-card__body').boundingBox()
    expect(listBodyBox).not.toBeNull()
    await page.mouse.move(listBodyBox!.x + listBodyBox!.width * 0.65, listBodyBox!.y + listBodyBox!.height * 0.4)
    await page.mouse.down()
    await page.waitForTimeout(45)
    const listCardRipple = await pgCard.evaluate(el => {
      const cardRect = el.getBoundingClientRect()
      const coverRect = el.querySelector<HTMLElement>('.dkf-thumb-card__cover')!.getBoundingClientRect()
      const layer = el.querySelector<HTMLElement>(':scope > .dkf-ripple-layer.dkf-ripple-layer--overlay')
      const layerRect = layer?.getBoundingClientRect()
      const wave = layer?.querySelector<HTMLElement>('.dkf-ripple-wave')
      const waveCenterViewportX =
        layerRect && wave
          ? layerRect.left + Number.parseFloat(wave.style.left) + Number.parseFloat(wave.style.width) / 2
          : -1
      return {
        fullWidth: Boolean(layerRect && Math.abs(layerRect.width - cardRect.width) <= 1.5),
        waveInRightBody: waveCenterViewportX > coverRect.right + 12,
      }
    })
    await page.mouse.move(4, 4)
    await page.mouse.up()
    expect(listCardRipple.fullWidth).toBe(true)
    expect(listCardRipple.waveInRightBody).toBe(true)
    await page.getByTestId('playground-card-layout-switch-grid').click()

    // 6c. Clickable Avatar mounts circular overlay ripple strictly inside .dkf-avatar without clipping outer verified badge
    const interactiveAvatar = page.getByTestId('playground-avatar-interactive-lg')
    await interactiveAvatar.scrollIntoViewIfNeeded()
    const avBox = await interactiveAvatar.boundingBox()
    expect(avBox).not.toBeNull()
    await page.mouse.move(avBox!.x + avBox!.width / 2, avBox!.y + avBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(40)
    const avatarRipple = await interactiveAvatar.evaluate(el => ({
      outerLayer: el.querySelector(':scope > .dkf-ripple-layer') !== null,
      discOverlayLayer: el.querySelector('.dkf-avatar > .dkf-ripple-layer.dkf-ripple-layer--overlay') !== null,
    }))
    await page.mouse.up()
    expect(avatarRipple.outerLayer).toBe(false)
    expect(avatarRipple.discOverlayLayer).toBe(true)

    // 7. DropdownMenu does NOT carry data-instant="true" (scroll-unroll active)
    await page.getByTestId('open-dropdown-menu-btn').scrollIntoViewIfNeeded()
    await page.getByTestId('open-dropdown-menu-btn').click()
    const ddMenu = page.getByTestId('playground-dropdown-menu')
    await expect(ddMenu).toBeVisible()
    await expect(ddMenu).not.toHaveAttribute('data-instant', 'true')
    await page.keyboard.press('Escape')

    expect(errors).toEqual([])
  })

  test('verifies temporal handoff (0px skeleton parity, fast-load suppression, SWR keep-alive), dual-track shimmer reduced-motion, cached MediaImage instant reveal, Intent Preload, StageBootVeil, InfiniteFeed retry, fault isolation, offline strip, and cross-route background tasks', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    const temporalSection = page.getByTestId('section-temporal')
    await temporalSection.scrollIntoViewIfNeeded()
    await expect(temporalSection).toBeVisible()
    await page.waitForTimeout(160)

    // 1. Measure live card grid geometry, then hold skeleton and verify <= 1px height/width shift
    const liveRectBefore = await page
      .getByTestId('temporal-live-grid')
      .evaluate(el => {
        const r = el.getBoundingClientRect()
        return { w: r.width, h: r.height }
      })

    // 60ms fast load must NEVER flash skeleton phase
    await page.evaluate(() => {
      const el = document.querySelector('[data-testid="temporal-async-stage"]')
      const phases: string[] = []
      ;(window as unknown as { __dkfFastPhases?: string[] }).__dkfFastPhases = phases
      if (!el) return
      const mo = new MutationObserver(() => {
        const p = el.getAttribute('data-async-phase')
        if (p) phases.push(p)
      })
      mo.observe(el, { attributes: true, attributeFilter: ['data-async-phase'] })
      setTimeout(() => mo.disconnect(), 260)
    })
    await page.getByTestId('temporal-fast-load-btn').click()
    await expect(page.getByTestId('temporal-async-stage')).toHaveAttribute('data-async-phase', 'ready')
    await page.waitForTimeout(140)
    const fastPhases = await page.evaluate(
      () => (window as unknown as { __dkfFastPhases?: string[] }).__dkfFastPhases ?? [],
    )
    expect(fastPhases).not.toContain('skeleton')

    // Hold skeleton -> verify <= 1px geometry parity with live grid
    await page.getByTestId('temporal-hold-skeleton-btn').click()
    await expect(page.getByTestId('temporal-async-stage')).toHaveAttribute('data-async-phase', 'skeleton')
    const skelRect = await page.getByTestId('temporal-skeleton-grid').evaluate(el => {
      const r = el.getBoundingClientRect()
      return { w: r.width, h: r.height }
    })
    expect(Math.abs(skelRect.w - liveRectBefore.w)).toBeLessThanOrEqual(1.5)
    expect(Math.abs(skelRect.h - liveRectBefore.h)).toBeLessThanOrEqual(1.5)

    // Cold load handoff -> settles back to ready cleanly
    await page.getByTestId('temporal-cold-load-btn').click()
    await expect(page.getByTestId('temporal-async-stage')).toHaveAttribute('data-async-phase', 'ready', {
      timeout: 5000,
    })

    // SWR keep-alive refresh keeps live cards mounted and NEVER reverts to skeleton
    await page.getByTestId('temporal-swr-refresh-btn').click()
    await expect(page.getByTestId('temporal-live-grid')).toBeVisible()
    await expect(page.getByTestId('temporal-async-stage')).not.toHaveAttribute('data-async-phase', 'skeleton')
    await expect(page.getByTestId('temporal-async-stage')).toHaveAttribute('data-refreshing', 'true')
    await expect(page.getByTestId('temporal-async-stage')).not.toHaveAttribute('data-refreshing', 'true', {
      timeout: 4000,
    })

    // 2. Multi-genre skeleton switcher + reduced-motion dual-track shimmer degradation
    const thumbSkel = page.getByTestId('temporal-family-thumb-0').locator('.dkf-skeleton').first()
    const normalAnim = await thumbSkel.evaluate(el => getComputedStyle(el, '::after').animationName)
    expect(normalAnim).toContain('dkf-shimmer-sweep')

    await page.getByTestId('open-appearance-btn').click()
    await page.getByTestId('toggle-reduced-motion-switch').scrollIntoViewIfNeeded()
    await page.getByTestId('toggle-reduced-motion-switch').click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.reducedMotion)).toBe('true')
    await page.keyboard.press('Escape')

    const reducedAnim = await thumbSkel.evaluate(el => getComputedStyle(el, '::after').animationName)
    expect(reducedAnim).toContain('dkf-reduced-pulse')
    expect(reducedAnim).not.toContain('dkf-shimmer-sweep')

    // Restore reduced-motion off
    await page.getByTestId('open-appearance-btn').click()
    await page.getByTestId('toggle-reduced-motion-switch').scrollIntoViewIfNeeded()
    await page.getByTestId('toggle-reduced-motion-switch').click()
    await expect
      .poll(() => page.evaluate(() => document.documentElement.dataset.reducedMotion ?? ''))
      .not.toBe('true')
    await page.keyboard.press('Escape')

    for (const [segId, targetId] of [
      ['spotlight', 'temporal-family-spotlight'],
      ['theater', 'temporal-family-theater'],
      ['creator', 'temporal-family-creator'],
      ['comments', 'temporal-family-comments'],
      ['form', 'temporal-family-form'],
    ] as const) {
      await page.getByTestId(`temporal-skeleton-genre-seg-${segId}`).click()
      await expect(page.getByTestId(targetId)).toBeVisible()
    }

    // 3. Opt-in StageBootVeil mounts, unveils cleanly, and underlying button works immediately
    await page.getByTestId('temporal-trigger-veil-btn').click()
    await expect(page.getByTestId('temporal-demo-boot-veil')).toBeVisible()
    await expect(page.getByTestId('temporal-demo-boot-veil')).toBeHidden({ timeout: 4000 })
    await page.getByTestId('temporal-veil-inner-btn').click()
    await expect(page.getByTestId('toast-stack-region')).toContainText('立即响应')

    // 4. Cached MediaImage remount hits instant reveal without white flash + container-scoped tint keeps white canvas
    const progMedia = page.getByTestId('temporal-progressive-media')
    await progMedia.scrollIntoViewIfNeeded()
    await expect(progMedia).toHaveAttribute('data-state', 'loaded')
    const mediaTintAudit = await progMedia.evaluate(el => ({
      tint: el.style.getPropertyValue('--dkf-media-placeholder-bg').trim(),
      bodyBg: getComputedStyle(document.body).backgroundColor,
    }))
    expect(mediaTintAudit.tint.length).toBeGreaterThan(0)
    expect(mediaTintAudit.bodyBg).toBe('rgb(255, 255, 255)')

    await page.getByTestId('temporal-media-remount-cached-btn').click()
    await expect(progMedia).toHaveAttribute('data-state', 'loaded')
    await expect(progMedia).toHaveAttribute('data-reveal', 'instant')
    const remountOpacity = await progMedia.locator('img').evaluate(el => getComputedStyle(el).opacity)
    expect(remountOpacity).toBe('1')

    // Intent Preload warms cleanly on hover
    await page.getByTestId('temporal-intent-preload-trigger').hover()
    await expect(page.getByTestId('temporal-intent-preload-status')).toContainText('已预热 (1)')

    // 5. InfiniteFeedFooter preserves previous 3 items on next-page failure and retries cleanly to end coda
    await page.getByTestId('temporal-feed-fail-switch').click()
    await page.getByTestId('temporal-infinite-footer-load-more').click()
    await expect(page.getByTestId('temporal-infinite-footer-retry')).toBeVisible({ timeout: 3000 })
    expect(await page.getByTestId('temporal-infinite-feed-items').locator('.dkf-pg-diag-chip').count()).toBe(3)
    await page.getByTestId('temporal-infinite-footer-retry').click()
    await expect(page.getByTestId('temporal-infinite-footer')).toHaveAttribute('data-feed-status', 'end', {
      timeout: 3000,
    })
    expect(await page.getByTestId('temporal-infinite-feed-items').locator('.dkf-pg-diag-chip').count()).toBe(6)

    // 6. 5-variant EmptyState & SectionErrorBoundary fault isolation (TopBar + Dock remain alive)
    await expect(page.getByTestId('temporal-empty-preview-clear-filters')).toBeVisible()
    await page.getByTestId('temporal-empty-variant-seg-restricted').click()
    await expect(page.getByTestId('temporal-empty-preview')).toHaveAttribute('data-variant', 'restricted')
    await page.getByTestId('temporal-empty-variant-seg-unavailable').click()
    await expect(page.getByTestId('temporal-empty-preview')).toHaveAttribute('data-variant', 'unavailable')

    await page.getByTestId('temporal-trigger-crash-btn').click()
    await expect(page.getByTestId('temporal-section-error-boundary')).toBeVisible()
    await expect(page.getByTestId('shell-topbar')).toBeVisible()
    await expect(page.getByTestId('shell-desktop-dock')).toBeVisible()
    await page.getByTestId('temporal-section-error-boundary-retry').click()
    await expect(page.getByTestId('temporal-healthy-widget')).toBeVisible()

    await page.getByTestId('temporal-trigger-chunk-btn').click()
    await expect(page.getByTestId('temporal-section-error-boundary')).toBeVisible()
    await page.getByTestId('temporal-section-error-boundary-retry').click()
    await expect(page.getByTestId('temporal-healthy-widget')).toBeVisible()

    // 7. Non-blocking offline/reconnected strip + cross-route persistent TopBar background task pill
    await page.getByTestId('temporal-toggle-offline-btn').click()
    await expect(page.getByTestId('shell-connectivity-region')).toHaveAttribute('data-open', 'true')
    await expect(page.getByTestId('shell-connectivity-banner')).toHaveAttribute('data-banner-kind', 'offline')
    await page.getByTestId('temporal-toggle-offline-btn').click()
    await expect(page.getByTestId('shell-connectivity-banner')).toHaveAttribute('data-banner-kind', 'reconnected')

    await page.getByTestId('temporal-spawn-bg-task-btn').click()
    const taskPill = page.getByTestId('shell-bg-tasks-trigger')
    await expect(taskPill).toBeVisible()
    await taskPill.click()
    await expect(page.getByTestId('shell-bg-tasks-popover')).toBeVisible()
    await page.keyboard.press('Escape')

    // Navigate via SPA to /dev and confirm background task pill persists intact across routes
    await page.getByTestId('playground-goto-dev-hub').scrollIntoViewIfNeeded()
    await page.getByTestId('playground-goto-dev-hub').click()
    await expect(page.getByTestId('dev-hub-stage')).toBeVisible()
    await expect(page.getByTestId('shell-bg-tasks-trigger')).toBeVisible()
  })

  test('verifies borderless Select tone & zero-wobble hover, Combobox zero top gap, 4-style sliding Segmented & PillSwitcher, TabBar indicator width, AnimatedIcon lab, and KIRAKIRA loading buttons', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/dev/components', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-components-stage')).toHaveAttribute('data-hydrated', 'true')

    // 0. TabBar resting indicator is NOT accidentally shrunk to scaleX(0.64)
    const tabIndicatorTransform = await page
      .locator('.dkf-tabbar__indicator')
      .first()
      .evaluate(el => getComputedStyle(el).transform)
    expect(tabIndicatorTransform === 'none' || tabIndicatorTransform === 'matrix(1, 0, 0, 1, 0, 0)').toBe(true)

    // 1. Select trigger restored to borderless recessed inset tone; hovering items causes 0px popup width/x wobble
    //    and hovering the already-selected item visibly shifts its background tint
    const selectTrigger = page.getByTestId('playground-select-quality')
    await selectTrigger.scrollIntoViewIfNeeded()
    const triggerShadow = await selectTrigger.evaluate(el => getComputedStyle(el).boxShadow)
    expect(triggerShadow).toBe('none')

    await selectTrigger.click()
    const selectPopup = page.locator('.dkf-select-popup').first()
    await expect(selectPopup).toBeVisible()
    const selectStyles = await selectPopup.evaluate(el => ({
      bg: getComputedStyle(el).backgroundColor,
      shadow: getComputedStyle(el).boxShadow,
    }))
    expect(selectStyles.shadow).not.toBe('none')
    expect(selectStyles.bg).toContain('0.85')

    const opt4k = page.getByTestId('playground-select-quality-option-4k')
    const opt1080 = page.getByTestId('playground-select-quality-option-1080p60')
    await opt4k.hover()
    await page.waitForTimeout(260)
    const rectHover4k = (await selectPopup.boundingBox())!
    const selectedBgNotHovered = await opt1080.evaluate(el => getComputedStyle(el).backgroundColor)

    await opt1080.hover()
    await page.waitForTimeout(260)
    const rectHover1080 = (await selectPopup.boundingBox())!
    const selectedBgHovered = await opt1080.evaluate(el => getComputedStyle(el).backgroundColor)

    expect(Math.abs(rectHover1080.width - rectHover4k.width)).toBeLessThanOrEqual(0.2)
    expect(Math.abs(rectHover1080.x - rectHover4k.x)).toBeLessThanOrEqual(0.2)
    expect(selectedBgHovered).not.toBe(selectedBgNotHovered)
    await page.keyboard.press('Escape')

    // 2. Multi-select Combobox & single Combobox have zero phantom 28px top gap
    const multiComboInput = page.getByTestId('playground-multi-combobox-input')
    await multiComboInput.scrollIntoViewIfNeeded()
    await multiComboInput.click()
    const multiPopup = page.getByTestId('playground-multi-combobox-popup')
    await expect(multiPopup).toBeVisible()
    const multiTopGap = await multiPopup.evaluate(el => {
      const pRect = el.getBoundingClientRect()
      const firstOpt = el.querySelector('.dkf-option-item')?.getBoundingClientRect()
      return firstOpt ? firstOpt.top - pRect.top : -1
    })
    expect(multiTopGap).toBeGreaterThanOrEqual(4)
    expect(multiTopGap).toBeLessThanOrEqual(9)
    await page.keyboard.press('Escape')

    // 3. Sliding PillSwitcher + 4-style spacious sliding Segmented (recessed flush height, surface, soft, glass)
    const accPill = page.getByTestId('playground-accordion-variant-pill')
    await accPill.scrollIntoViewIfNeeded()
    await expect(accPill).toHaveAttribute('data-sliding', 'true')
    await page.getByTestId('playground-accordion-variant-pill-separated').click()
    await expect(page.getByTestId('playground-accordion-variant-pill-separated')).toHaveAttribute('aria-checked', 'true')

    // Verify surface / soft / glass sliding variants glide cleanly
    for (const [segId, targetOpt] of [
      ['playground-segmented-surface', 'timeline'],
      ['playground-segmented-soft', 'original'],
      ['playground-segmented-glass', 'ambient'],
    ] as const) {
      const seg = page.getByTestId(segId)
      await seg.scrollIntoViewIfNeeded()
      const btn = page.getByTestId(`${segId}-${targetOpt}`)
      await btn.click()
      await expect(btn).toHaveAttribute('aria-checked', 'true')
      const segThumb = seg.locator('.dkf-segmented__thumb')
      const btnRect = (await btn.boundingBox())!
      await expect
        .poll(async () => {
          const tb = await segThumb.boundingBox()
          return tb ? Math.abs(tb.x - btnRect.x) : 999
        })
        .toBeLessThanOrEqual(1.5)
    }

    const navSeg = page.getByTestId('playground-view-segmented')
    await navSeg.scrollIntoViewIfNeeded()
    await page.getByTestId('playground-view-segmented-list').click()
    await expect(page.getByTestId('playground-view-segmented-list')).toHaveAttribute('aria-checked', 'true')

    const listBtn = page.getByTestId('playground-view-segmented-list')
    const tileBtn = page.getByTestId('playground-view-segmented-tile')
    const thumbEl = navSeg.locator('.dkf-segmented__thumb')
    const railRect = (await navSeg.boundingBox())!
    const listRect = (await listBtn.boundingBox())!
    const tileRect = (await tileBtn.boundingBox())!

    // Recessed KIRAKIRA variant: flush full-height thumb (zero cramped vertical moat)
    await expect
      .poll(async () => {
        const tb = await thumbEl.boundingBox()
        return tb ? Math.abs(tb.x - listRect.x) : 999
      })
      .toBeLessThanOrEqual(1)
    const settledThumbBox = (await thumbEl.boundingBox())!
    expect(Math.abs(settledThumbBox.height - railRect.height)).toBeLessThanOrEqual(1)

    // Pressing inactive right tab with slight mouse jitter must NOT shift active thumb horizontally
    const thumbBeforeRightPress = (await thumbEl.boundingBox())!.x
    await page.mouse.move(tileRect.x + tileRect.width / 2, tileRect.y + tileRect.height / 2)
    await page.mouse.down()
    await page.mouse.move(tileRect.x + tileRect.width / 2 - 6, tileRect.y + tileRect.height / 2)
    const thumbDuringRightPress = (await thumbEl.boundingBox())!.x
    expect(Math.abs(thumbDuringRightPress - thumbBeforeRightPress)).toBeLessThanOrEqual(0.5)
    await page.mouse.up()

    // Reset to list, press active thumb, drag outside container vertically, release outside, re-enter unpressed -> ZERO zombie drag
    await listBtn.click()
    await expect(listBtn).toHaveAttribute('aria-checked', 'true')
    await expect
      .poll(async () => {
        const tb = await thumbEl.boundingBox()
        return tb ? Math.abs(tb.x - listRect.x) : 999
      })
      .toBeLessThanOrEqual(1)
    const thumbRestingX = (await thumbEl.boundingBox())!.x
    await page.mouse.move(listRect.x + listRect.width / 2, listRect.y + listRect.height / 2)
    await page.mouse.down()
    await page.mouse.move(listRect.x + listRect.width / 2, listRect.y - 60, { steps: 4 })
    await page.mouse.up()
    await page.mouse.move(tileRect.x + tileRect.width / 2, tileRect.y + tileRect.height / 2, { steps: 4 })
    await expect(listBtn).toHaveAttribute('aria-checked', 'true')
    const thumbAfterReenterX = (await thumbEl.boundingBox())!.x
    expect(Math.abs(thumbAfterReenterX - thumbRestingX)).toBeLessThanOrEqual(1)

    // 4. 【图6】AnimatedIcon intrinsic & custom motion lab works cleanly
    const customIcoBtn = page.getByTestId('playground-ico-custom')
    await customIcoBtn.scrollIntoViewIfNeeded()
    await page.getByTestId('playground-custom-icon-preset-orbit').click()
    await expect(customIcoBtn.locator('.dkf-ico')).toHaveAttribute('data-custom-motion', 'orbit')

    // 5. 【图7】KIRAKIRA loading buttons keep crisp readable captions (opacity === 1) + contrasting bottom ribbons
    const activeLoadBtn = page.getByTestId('feedback-loading-active-btn')
    const disabledLoadBtn = page.getByTestId('feedback-loading-disabled-btn')
    await activeLoadBtn.scrollIntoViewIfNeeded()
    await expect(disabledLoadBtn).toBeVisible()
    const loadAudit = await page.evaluate(() => {
      const a = document.querySelector('[data-testid="feedback-loading-active-btn"]') as HTMLButtonElement
      const d = document.querySelector('[data-testid="feedback-loading-disabled-btn"]') as HTMLButtonElement
      const aLabel = a.querySelector('.dkf-btn__label')!
      const dLabel = d.querySelector('.dkf-btn__label')!
      const aWave = a.querySelector('.dkf-progress-bar__wave')!
      const dWave = d.querySelector('.dkf-progress-bar__wave')!
      return {
        aDisabled: a.disabled,
        dDisabled: d.disabled,
        aLabelOpacity: getComputedStyle(aLabel).opacity,
        dLabelOpacity: getComputedStyle(dLabel).opacity,
        aBtnOpacity: getComputedStyle(a).opacity,
        dBtnOpacity: getComputedStyle(d).opacity,
        aWaveBg: getComputedStyle(aWave).backgroundColor,
        dWaveBg: getComputedStyle(dWave).backgroundColor,
        dBtnBg: getComputedStyle(d).backgroundColor,
        aBtnBg: getComputedStyle(a).backgroundColor,
      }
    })
    expect(loadAudit.aDisabled).toBe(false)
    expect(loadAudit.dDisabled).toBe(true)
    expect(loadAudit.aLabelOpacity).toBe('1')
    expect(loadAudit.dLabelOpacity).toBe('1')
    expect(loadAudit.aBtnOpacity).toBe('1')
    expect(loadAudit.dBtnOpacity).toBe('1')
    expect(loadAudit.aWaveBg).not.toBe(loadAudit.dWaveBg)
    expect(loadAudit.aBtnBg).not.toBe(loadAudit.dBtnBg)
  })
})
