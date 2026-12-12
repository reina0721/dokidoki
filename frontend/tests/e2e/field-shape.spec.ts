import { expect, test, type Locator } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function indicatorGeometry(surface: Locator, indicatorSelector: string) {
  return surface.evaluate((boxEl, sel) => {
    const line = boxEl.querySelector<HTMLElement>(sel)!
    const bounds = boxEl.getBoundingClientRect()
    const indicator = line.getBoundingClientRect()
    const shape = getComputedStyle(line)
    const focus = getComputedStyle(line, '::after')
    const rest = getComputedStyle(line, '::before')
    const left = indicator.left + Number.parseFloat(focus.left || '0')
    const right = left + Number.parseFloat(focus.width || '0')
    return {
      left: left - bounds.left,
      right: bounds.right - right,
      bottom: bounds.bottom - indicator.bottom + Number.parseFloat(focus.bottom || '0'),
      top: indicator.top - bounds.top,
      clip: shape.overflow,
      expectedLeft: Number.parseFloat(shape.borderBottomLeftRadius),
      expectedRight: Number.parseFloat(shape.borderBottomRightRadius),
      focusWidth: focus.borderBottomWidth,
      expanded: focus.transform === 'none' ? 1 : new DOMMatrixReadOnly(focus.transform).a,
      restWidth: rest.borderBottomWidth,
    }
  }, indicatorSelector)
}

async function expectClippedIndicator(
  surface: Locator,
  indicatorSelector: string,
  leftRadius: number,
  rightRadius: number,
) {
  await expect.poll(() => indicatorGeometry(surface, indicatorSelector)).toMatchObject({
    expectedLeft: leftRadius,
    expectedRight: rightRadius,
    left: expect.closeTo(0, 1),
    right: expect.closeTo(0, 1),
    top: 0,
    bottom: expect.closeTo(0, 1),
    clip: 'clip',
    focusWidth: '2px',
    expanded: 1,
  })
}

test('filled input indicator follows the painted lower corners and stays above helper text', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.goto('/login')
  const field = page.locator('.dk-field').first()
  const surface = field.locator('.dk-field__surface')
  await field.getByRole('textbox').focus()
  await expectClippedIndicator(surface, '.dk-field__indicator', 10, 10)

  // Verify helper/error hint sits strictly below the clipped surface indicator
  await page.goto('/identity/badges')
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/badges')
  await page.locator('.dk-badges-page header .dk-btn--filled').first().click()
  const dialog = page.locator('.dk-dialog[data-state="open"]')
  const uidInput = dialog.getByRole('spinbutton', { name: 'UID', exact: true })
  await uidInput.focus()
  const dialogField = dialog.locator('.dk-field').first()
  await expectClippedIndicator(dialogField.locator('.dk-field__surface'), '.dk-field__indicator', 10, 10)

  await page.evaluate(() => { document.documentElement.dataset.sharp = 'true' })
  await expectClippedIndicator(dialogField.locator('.dk-field__surface'), '.dk-field__indicator', 0, 0)
})

test('filled select indicator respects corner radii and updates value from the expanded menu', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/pending')
  const select = page.locator('.dk-filter-bar .dk-select').first()
  const trigger = select.locator('.dk-select__trigger')
  await trigger.focus()
  await expectClippedIndicator(trigger, '.dk-select__indicator', 10, 10)

  await trigger.click()
  const option = page.locator('[role="option"][data-value="standard"]')
  await expect(option).toBeVisible()
  await option.click()
  await expect(select).toHaveAttribute('data-value', 'standard')
})

test('number fields hide the browser spinner and keep keyboard stepping', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/patrol')
  const danmaku = page.getByRole('tab', { name: 'Danmaku Patrol' })
  await danmaku.click()
  await expect(danmaku).toHaveAttribute('aria-selected', 'true')
  const input = page.getByRole('spinbutton', { name: 'Part ID', exact: true })
  await expect(input).toHaveCSS('appearance', 'textfield')
  await input.fill('4')
  await input.press('ArrowUp')
  await expect(input).toHaveValue('5')
  await input.press('ArrowDown')
  await expect(input).toHaveValue('4')
})

test('command search floats its label above the aligned input inside a 44px inset field', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/users')
  await page.locator('.dk-topbar').waitFor()
  await page.keyboard.press('Control+k')
  const field = page.locator('.dk-palette__content .dk-field--search-bar')
  const surface = field.locator('.dk-field__surface')
  const input = field.locator('input')
  const label = field.locator('.dk-field__search-label')
  await expect(input).toBeFocused()
  await expect(surface).toHaveCSS('height', '44px')
  await expect(surface).toHaveCSS('border-bottom-left-radius', '0px')
  await expect(surface).toHaveCSS('box-shadow', /inset/)
  await expect(label).toHaveCSS('font-size', '10px')
  await expect(input).toHaveCSS('font-size', '14px')

  const box = (await surface.boundingBox())!
  await expect.poll(async () => (await label.boundingBox())!.y - box.y).toBeCloseTo(5, 0)
  expect((await label.boundingBox())!.x - box.x).toBeCloseTo(12, 0)
  const textBox = (await input.boundingBox())!
  expect(textBox.x - box.x).toBeCloseTo(12, 0)
  await expect.poll(() => indicatorGeometry(surface, '.dk-field__indicator')).toMatchObject({ expanded: 1 })

  const indicatorColor = await field
    .locator('.dk-field__indicator')
    .evaluate(el => getComputedStyle(el, '::after').borderBottomColor)

  await input.fill('test')
  await input.evaluate(el => el.blur())
  await expect(label).toHaveCSS('font-size', '10px')
  await expect(label).toHaveCSS('color', indicatorColor)

  await input.fill('')
  await input.evaluate(el => el.blur())
  await expect(label).toHaveCSS('font-size', '14px')
  await expect.poll(() => indicatorGeometry(surface, '.dk-field__indicator')).toMatchObject({
    expanded: 0,
    restWidth: '2px',
  })

  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect.poll(() =>
    field.locator('.dk-field__indicator').evaluate(el => getComputedStyle(el, '::after').transitionDuration),
  ).toBe('0s')
})
