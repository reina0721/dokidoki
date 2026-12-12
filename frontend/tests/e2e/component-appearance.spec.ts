import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function openConsole(page: Page, authenticated = false) {
  await mockConsole(page, authenticated ? 'authenticated' : 'login')
  await page.goto(authenticated ? '/' : '/login')
}

test('sharp and flat preferences reach painted buttons and elevated surfaces', async ({ page }) => {
  await openConsole(page)
  const iconBtn = page.locator('.dk-login-topbar .dk-icon-btn').first()
  const submitBtn = page.locator('.dk-login-submit')
  const card = page.locator('.dk-login-card md-elevation:defined').first()
  await expect(iconBtn).not.toHaveCSS('border-top-left-radius', '0px')
  await expect(submitBtn).not.toHaveCSS('border-top-left-radius', '0px')
  await expect(card).toBeAttached()
  await page.evaluate(() => {
    document.documentElement.dataset.sharp = 'true'
    document.documentElement.dataset.flat = 'true'
  })
  await expect(iconBtn).toHaveCSS('border-top-left-radius', '0px')
  await expect(submitBtn).toHaveCSS('border-top-left-radius', '0px')
  await expect.poll(() => card.evaluate(el => {
    const shadow = el.shadowRoot!.querySelector('.shadow')!
    return getComputedStyle(shadow, '::before').getPropertyValue('--md-elevation-level').trim()
  })).toBe('0')
})

for (const source of ['preference', 'system'] as const) {
  test(`${source} reduced motion keeps instant static press feedback without animated ripple waves`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: source === 'system' ? 'reduce' : 'no-preference' })
    await mockConsole(page, 'authenticated')
    await page.goto('/video/pending')
    const host = page.locator('.dk-icon-btn').first()
    await expect(host).toBeVisible()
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
      await expect(host).toHaveAttribute('data-dk-pressed', '')
      await expect(host.locator('.ripple-circle')).toHaveCount(0)
      await expect.poll(() => host.evaluate(el =>
        getComputedStyle(el, '::after').backgroundColor !== 'rgba(0, 0, 0, 0)',
      )).toBe(true)
    } finally {
      await page.mouse.up()
    }
    await expect(host).not.toHaveAttribute('data-dk-pressed')
  })
}

test('custom navigation gives static press feedback in reduced motion and releases on cancel', async ({ page }) => {
  await openConsole(page, true)
  const link = page.locator('.dk-sidebar a[data-dk-ripple-host]').first()
  await expect(link).toBeVisible()
  await page.evaluate(() => { document.documentElement.dataset.reducedMotion = 'true' })
  await link.dispatchEvent('pointerdown', { pointerType: 'mouse', pointerId: 1, button: 0 })
  await expect(link).toHaveAttribute('data-dk-pressed', '')
  await expect(link.locator('.ripple-circle')).toHaveCount(0)
  await expect.poll(() => link.evaluate(el =>
    getComputedStyle(el, '::after').backgroundColor !== 'rgba(0, 0, 0, 0)',
  )).toBe(true)
  await link.dispatchEvent('pointercancel', { pointerType: 'mouse', pointerId: 1 })
  await expect(link).not.toHaveAttribute('data-dk-pressed')
})
