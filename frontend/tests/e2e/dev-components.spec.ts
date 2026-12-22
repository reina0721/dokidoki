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
})
