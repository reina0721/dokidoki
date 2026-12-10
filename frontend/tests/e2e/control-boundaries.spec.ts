import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('a pressed link owns its clip even when the surrounding layout resets positioning', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const link = page.locator('.dk-sidebar nav a').first()
  await link.evaluate(el => { (el as HTMLElement).style.position = 'static' })
  await link.dispatchEvent('pointerdown', { pointerId: 1, button: 0, clientX: 100, clientY: 100 })
  const clip = link.locator(':scope > .dk-ripple-clip')
  await expect(clip).toHaveCount(1)
  const geometry = await clip.evaluate(el => {
    const owner = el.parentElement!, rect = el.getBoundingClientRect(), expected = owner.getBoundingClientRect()
    return { contained: rect.left >= expected.left - 1 && rect.top >= expected.top - 1 &&
      rect.right <= expected.right + 1 && rect.bottom <= expected.bottom + 1,
      isolated: getComputedStyle(el).isolation, clipped: getComputedStyle(el).overflow }
  })
  expect(geometry).toEqual({ contained: true, isolated: 'isolate', clipped: 'hidden' })
  await page.evaluate(() => window.dispatchEvent(new Event('blur')))
  await expect(clip).toHaveCount(0)
  await expect(link).not.toHaveAttribute('data-dk-pressed', '')
  const peak = await link.evaluate(el => {
    let max = 0
    for (let pointerId = 2; pointerId < 26; pointerId++) {
      el.dispatchEvent(new PointerEvent('pointerdown', { pointerId, button: 0 }))
      max = Math.max(max, el.querySelectorAll('.dk-ripple-wave').length)
      const release = ['pointerleave', 'pointercancel', 'pointerup'][pointerId % 3]!
      const receiver = release === 'pointerup' ? document : el
      receiver.dispatchEvent(new PointerEvent(release, { pointerId, bubbles: true }))
    }
    return max
  })
  expect(peak).toBe(1)
  await expect(clip).toHaveCount(0)
  await expect(link).not.toHaveAttribute('data-dk-pressed', '')
  await expect(link).toHaveCSS('position', 'static')
})

test('an overflowing tab list provides a complete picker and retains the current section', async ({ page }) => {
  await page.setViewportSize({ width: 820, height: 900 })
  await mockConsole(page, 'authenticated')
  await page.goto('/overview/analytics')
  await page.getByRole('button', { name: 'Toggle navigation sidebar' }).click()
  const tabs = page.locator('.dk-tabs-shell')
  const picker = tabs.getByRole('button', { name: /Sections/ })
  await expect(picker).toBeVisible()
  await picker.click()
  const menu = page.getByRole('menu')
  const last = menu.getByRole('menuitemradio').last()
  const label = await last.innerText()
  await last.click()
  await expect(picker).toContainText(label.trim())
  await expect(menu).toBeHidden()
  await expect(picker).toBeFocused()
  await picker.press('Enter')
  await expect.poll(() => menu.evaluate(el => el.matches(':focus-within'))).toBe(true)
  await page.setViewportSize({ width: 1440, height: 900 })
  const selected = tabs.getByRole('tab', { selected: true })
  await expect(selected).toBeFocused()
  await expect(selected).toHaveText(label.trim())
})

test('icon tools show keyboard descriptions and Escape dismisses the tooltip', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
  await toggle.focus()
  await expect(page.getByRole('tooltip')).toHaveText('Toggle navigation sidebar')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('tooltip')).toBeHidden()
  await expect(toggle).toBeFocused()
})

test('an error in a dialog keeps its notification reachable and pauses the timer on focus', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/badges')
  await page.locator('.dk-badges-page header md-filled-button').first().click()
  const dialog = page.locator('md-dialog[open]')
  await dialog.getByRole('spinbutton', { name: 'UID', exact: true }).fill('-1')
  await dialog.locator('md-filled-text-field').nth(1).locator('input').fill('Example')
  await page.clock.install()
  await dialog.locator('[slot="actions"] md-filled-button').click()
  const notice = dialog.locator('.dk-toast')
  await expect(notice).toBeVisible()
  await page.keyboard.press('F8')
  await expect.poll(() => notice.evaluate(el => el.parentElement?.matches(':focus-within'))).toBe(true)
  await page.clock.fastForward(6000)
  await expect(notice).toBeVisible()
  await notice.getByRole('button', { name: 'Close', exact: true }).press('Enter')
  await page.clock.runFor(300)
  await expect(notice).toHaveCount(0)
  await expect(dialog).toBeVisible()
})
