import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function openConsole(page: Page, authenticated = false) {
  await mockConsole(page, authenticated ? 'authenticated' : 'login')
  await page.goto(authenticated ? '/' : '/login')
}

test('sharp and flat preferences reach the painted Material controls', async ({ page }) => {
  await openConsole(page)
  const iconRipple = page.locator('md-icon-button:defined md-ripple').first()
  const card = page.locator('.dk-login-card md-elevation:defined').first()
  await expect(iconRipple).not.toHaveCSS('border-top-left-radius', '0px')
  await expect(card).toBeAttached()
  await page.evaluate(() => {
    document.documentElement.dataset.sharp = 'true'
    document.documentElement.dataset.flat = 'true'
  })
  await expect(iconRipple).toHaveCSS('border-top-left-radius', '0px')
  await expect(page.locator('.dk-login-submit button')).toHaveCSS('border-top-left-radius', '0px')
  await expect.poll(() => card.evaluate(el => {
    const shadow = el.shadowRoot!.querySelector('.shadow')!
    return getComputedStyle(shadow, '::before').getPropertyValue('--md-elevation-level').trim()
  })).toBe('0')
})

for (const source of ['preference', 'system'] as const) {
  test(`${source} reduced motion keeps one static Material press layer`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: source === 'system' ? 'reduce' : 'no-preference' })
    await mockConsole(page, 'authenticated')
    await page.goto('/video/pending')
    const host = page.locator('md-icon-button:defined').first()
    const surface = host.locator('md-ripple .surface')
    await expect(surface).toBeAttached()
    if (source === 'preference') {
      await page.evaluate(() => { document.documentElement.dataset.reducedMotion = 'true' })
    }
    const select = page.locator('.dk-filter-bar md-filled-select:defined').first()
    await expect(select).toHaveJSProperty('quick', true)
    await select.click()
    await expect(select.locator('md-menu')).toHaveJSProperty('quick', true)
    const optionRipple = select.locator('md-select-option md-ripple .surface').first()
    await expect.poll(() => optionRipple.evaluate(el =>
      getComputedStyle(el, '::after').transitionDuration,
    )).toBe('0s')
    await page.keyboard.press('Escape')
    await host.hover()
    await page.mouse.down()
    try {
      await expect.poll(() => surface.evaluate(el => {
        const state = getComputedStyle(el, '::after')
        return Number(state.opacity) > 0 && state.transform === 'none' && state.backgroundImage === 'none'
      })).toBe(true)
      await expect(host.locator('.dk-ripple-wave')).toHaveCount(0)
    } finally {
      await page.mouse.up()
    }
  })
}

test('custom navigation gives static press feedback in reduced motion and releases on cancel', async ({ page }) => {
  await openConsole(page, true)
  const link = page.locator('.dk-sidebar a[data-dk-ripple-host]').first()
  await expect(link).toBeVisible()
  await page.evaluate(() => { document.documentElement.dataset.reducedMotion = 'true' })
  await link.dispatchEvent('pointerdown', { pointerType: 'mouse', button: 0 })
  const stateLayer = link.locator('.dk-ripple-wave')
  await expect(stateLayer).toHaveCount(1)
  expect(await stateLayer.evaluate(el => el.getAnimations().length)).toBe(0)
  await link.dispatchEvent('pointercancel')
  await expect(stateLayer).toHaveCount(0)
})
