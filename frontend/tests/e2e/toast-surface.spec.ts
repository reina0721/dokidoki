import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

for (const width of [713, 390]) {
  test('a notification inside a modal keeps its surface and fits at ' + width + 'px', async ({ page }) => {
    await page.setViewportSize({ width, height: 740 })
    await mockConsole(page, 'authenticated')
    await page.goto('/identity/badges')
    await page.locator('.dk-badges-page header md-filled-button').first().click()
    const dialog = page.locator('md-dialog[open]')
    await dialog.getByRole('spinbutton', { name: 'UID', exact: true }).fill('-1')
    await dialog.locator('md-filled-text-field').nth(1).locator('input').fill('Example')
    await dialog.locator('[slot="actions"] md-filled-button').click()
    const viewport = dialog.locator('.dk-toast-host')
    const notification = viewport.locator('.dk-toast')
    await expect(notification).toBeVisible()
    await expect(viewport).toHaveCSS('position', 'fixed')
    await expect(viewport).toHaveCSS('z-index', '980')
    await expect(notification).toHaveCSS('display', 'flex')
    await expect(notification).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    await expect(notification).not.toHaveCSS('border-radius', '0px')
    const close = notification.getByRole('button', { name: 'Close', exact: true })
    await expect.poll(() => close.evaluate(el => {
      const box = el.getBoundingClientRect(), bounds = el.closest('.dk-toast')!.getBoundingClientRect()
      const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2)
      return bounds.left >= 0 && bounds.right <= window.innerWidth && bounds.top >= 0 &&
        bounds.bottom <= window.innerHeight && el.contains(hit)
    })).toBe(true)
    await close.click()
    await expect(notification).toBeHidden()
    await expect(dialog).toBeVisible()
  })
}
