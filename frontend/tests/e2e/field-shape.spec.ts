import { expect, test, type Locator } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function indicatorGeometry(host: Locator) {
  return host.locator('md-filled-field .active-indicator').evaluate(line => {
    const surface = line.parentElement!.querySelector('.background')!
    const bounds = surface.getBoundingClientRect()
    const indicator = line.getBoundingClientRect()
    const shape = getComputedStyle(line)
    const focus = getComputedStyle(line, '::after')
    const left = indicator.left + Number.parseFloat(focus.left)
    const right = left + Number.parseFloat(focus.width)
    return {
      left: left - bounds.left,
      right: bounds.right - right,
      bottom: bounds.bottom - indicator.bottom + Number.parseFloat(focus.bottom),
      top: indicator.top - bounds.top,
      clip: shape.overflow,
      expectedLeft: Number.parseFloat(shape.borderBottomLeftRadius),
      expectedRight: Number.parseFloat(shape.borderBottomRightRadius),
      focusWidth: focus.borderBottomWidth,
      expanded: focus.transform === 'none' ? 1 : new DOMMatrixReadOnly(focus.transform).a,
      restWidth: getComputedStyle(line, '::before').borderBottomWidth,
    }
  })
}

async function expectClippedIndicator(host: Locator, leftRadius: number, rightRadius: number) {
  await expect.poll(() => indicatorGeometry(host)).toMatchObject({
    expectedLeft: leftRadius, expectedRight: rightRadius,
    left: expect.closeTo(0, 1), right: expect.closeTo(0, 1), top: 0, bottom: expect.closeTo(0, 1),
    clip: 'clip', restWidth: '0px', focusWidth: '2px', expanded: 1,
  })
}

test('filled input indicator follows the painted lower corners and stays above helper text', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.goto('/login')
  const field = page.locator('md-filled-text-field:defined').first()
  await field.getByRole('textbox').focus()
  await expectClippedIndicator(field, 12, 12)

  await field.evaluate(el => {
    el.setAttribute('type', 'textarea')
    el.setAttribute('rows', '4')
    el.setAttribute('supporting-text', 'Field hint')
  })
  await field.locator('textarea').focus()
  const supportingText = field.locator('md-filled-field .supporting-text')
  await expect(supportingText).toBeVisible()
  await expect(supportingText).toHaveText('Field hint')
  await expectClippedIndicator(field, 12, 12)
  const bottom = await field.locator('md-filled-field .background').evaluate(el => el.getBoundingClientRect().bottom)
  expect(await field.evaluate(el => el.getBoundingClientRect().bottom)).toBeGreaterThan(bottom)
  await field.evaluate(el => {
    el.setAttribute('error', '')
    el.setAttribute('error-text', 'Field error')
  })
  await expect(supportingText).toBeVisible()
  await expect(supportingText).toHaveText('Field error')
  await expectClippedIndicator(field, 12, 12)

  await page.evaluate(() => { document.documentElement.dataset.sharp = 'true' })
  await expectClippedIndicator(field, 0, 0)
})

test('filled select indicator respects logical corner radii and the expanded menu', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/video/pending')
  const select = page.locator('md-filled-select:defined').first()
  await select.getByRole('combobox').focus()
  await expectClippedIndicator(select, 12, 12)
  await select.evaluate(el => {
    el.setAttribute('dir', 'rtl')
    el.style.setProperty('--md-filled-select-text-field-container-shape-end-start', '8px')
    el.style.setProperty('--md-filled-select-text-field-container-shape-end-end', '16px')
  })
  await expectClippedIndicator(select, 16, 8)
  await select.click()
  const option = select.locator('md-select-option[value="standard"]')
  await expect(option).toBeVisible()
  await option.click()
  await expect(select).toHaveJSProperty('value', 'standard')
})

test('number fields hide the browser spinner and keep keyboard stepping', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  // The tab strip and its items load independently on the first visit.
  await page.addInitScript(() => {
    const define = customElements.define.bind(customElements)
    const ready = new Promise<void>(resolve => window.addEventListener('load-patrol-tabs', () => resolve(), { once: true }))
    customElements.define = (name, ctor, options) => {
      if (name === 'md-secondary-tab') {
        customElements.define = define
        void ready.then(() => define(name, ctor, options))
      } else {
        define(name, ctor, options)
      }
    }
  })
  await page.goto('/video/patrol')
  const tabs = page.locator('md-tabs:defined')
  await expect(tabs).toBeAttached()
  await expect(tabs).toBeHidden()
  await page.evaluate(() => window.dispatchEvent(new Event('load-patrol-tabs')))
  const danmaku = page.getByRole('tab', { name: 'Danmaku Patrol' })
  await danmaku.click()
  await expect(danmaku).toHaveAttribute('aria-selected', 'true')
  const input = page.getByRole('spinbutton', { name: 'Part ID', exact: true })
  const field = page.locator('md-filled-text-field:defined').filter({ has: input })
  await expect(field).toHaveJSProperty('noSpinner', true)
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
  const field = page.locator('.dk-palette__content md-filled-text-field:defined')
  const input = field.locator('input')
  await expect(input).toBeFocused()
  const floating = field.locator('.label.floating')
  const resting = field.locator('.label.resting')
  const surface = field.locator('md-filled-field .background')
  await expect(surface).toHaveCSS('height', '44px')
  await expect(surface).toHaveCSS('border-bottom-left-radius', '6px')
  await expect(surface).toHaveCSS('box-shadow', /inset/)
  await input.hover()
  await expect(field.locator('md-filled-field .state-layer')).toHaveCSS('opacity', '0')
  await expect(floating).toHaveCSS('opacity', '1')
  await expect(floating).toHaveCSS('font-size', '10px')
  await expect(input).toHaveCSS('font-size', '14px')
  const box = (await surface.boundingBox())!
  await expect.poll(async () => (await floating.boundingBox())!.y - box.y).toBeCloseTo(5, 0)
  expect((await floating.boundingBox())!.x - box.x).toBeCloseTo(12, 0)
  const textBox = (await input.boundingBox())!
  expect(textBox.x - box.x).toBeCloseTo(12, 0)
  expect(textBox.y - box.y).toBeCloseTo(19, 0)
  await expect.poll(() => indicatorGeometry(field)).toMatchObject({ expanded: 1 })
  const screenshot = await surface.screenshot({ scale: 'css' })
  const indicatorColor = await field.locator('.active-indicator').evaluate(el => getComputedStyle(el, '::after').borderBottomColor)
  const rowInsets = await page.evaluate(async ({ image, color }) => {
    const bitmap = await createImageBitmap(await (await fetch('data:image/png;base64,' + image)).blob())
    const canvas = document.createElement('canvas')
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    const ctx = canvas.getContext('2d')!
    ctx.fillStyle = color
    ctx.fillRect(0, 0, 1, 1)
    const ink = ctx.getImageData(0, 0, 1, 1).data
    ctx.drawImage(bitmap, 0, 0)
    bitmap.close()
    const painted: number[] = []
    for (let y = canvas.height - 5; y < canvas.height; y++) {
      const row = ctx.getImageData(0, y, canvas.width, 1).data
      const isInk = (x: number) => [0, 1, 2].every(channel => Math.abs(row[x * 4 + channel]! - ink[channel]!) <= 5)
      if (!isInk(Math.floor(canvas.width / 2))) continue
      let inset = 0
      while (!isInk(inset)) inset++
      painted.push(inset)
    }
    return painted
  }, { image: screenshot.toString('base64'), color: indicatorColor })
  expect(rowInsets).toHaveLength(2)
  expect(rowInsets[0]!).toBeGreaterThan(0)
  expect(rowInsets[1]!).toBeGreaterThan(rowInsets[0]!)
  expect(rowInsets[1]!).toBeLessThanOrEqual(6)

  await input.fill('test')
  await input.evaluate(el => el.blur())
  await expect(floating).toHaveCSS('opacity', '1')
  await expect(floating).toHaveCSS('color', indicatorColor)
  await input.fill('')
  await input.evaluate(el => el.blur())
  await expect(resting).toHaveCSS('opacity', '1')
  await expect(floating).toHaveCSS('opacity', '0')
  await expect.poll(() => indicatorGeometry(field)).toMatchObject({ expanded: 0, restWidth: '2px' })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect.poll(() => field.locator('.active-indicator').evaluate(el => getComputedStyle(el, '::after').transitionDuration)).toBe('0s')
  const movingLabel = await field.evaluate(async el => {
    el.shadowRoot!.querySelector('input')!.focus()
    await new Promise(requestAnimationFrame)
    const nested = el.shadowRoot!.querySelector('md-filled-field')!
    return nested.shadowRoot!.querySelector('.label.floating')!.getAnimations().length
  })
  expect(movingLabel).toBe(0)
})
