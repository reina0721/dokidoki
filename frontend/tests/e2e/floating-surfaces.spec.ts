import { expect, test, type Locator } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function solidMenu(menu: Locator, trigger: Locator) {
  await expect(menu).toBeVisible()
  const surface = await menu.evaluate(async el => {
    await Promise.allSettled(el.getAnimations().map(a => a.finished))
    const css = getComputedStyle(el)
    const r = el.getBoundingClientRect()
    const last = el.querySelector('[role^="menuitem"]:last-child')!
    const item = last.getBoundingClientRect()
    return { color: css.backgroundColor, radius: parseFloat(css.borderTopLeftRadius),
      padding: parseFloat(css.paddingTop), shadow: css.boxShadow,
      coversPage: el.contains(document.elementFromPoint(item.left + 10, item.top + item.height / 2)),
      x: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, viewport: document.documentElement.clientWidth }
  })
  expect(surface.color).not.toBe('rgba(0, 0, 0, 0)')
  expect(surface.radius).toBeGreaterThanOrEqual(8)
  expect(surface.padding).toBeGreaterThan(0)
  expect(surface.shadow).not.toBe('none')
  expect(surface.coversPage).toBe(true)
  expect(surface.width).toBeGreaterThanOrEqual(Math.min(150, surface.viewport - 16))
  await expect.poll(async () => {
    const [box, anchor] = await Promise.all([menu.boundingBox(), trigger.boundingBox()])
    return box && anchor ? Math.abs(box.y - anchor.y - anchor.height - 6) : Infinity
  }).toBeLessThanOrEqual(1)
  expect(surface.right).toBeLessThanOrEqual(surface.viewport - 7)
}

for (const mode of ['light', 'dark']) {
  test('Chinese copyright page keeps floating surfaces opaque, anchored and clickable in ' + mode, async ({ page }) => {
    await page.setViewportSize({ width: 1902, height: 930 })
    await mockConsole(page, 'authenticated', { '/api/v1/me/settings': { locale: 'zh-Hans', themeType: mode } })
    await page.goto('/moderation/copyright')
    const language = page.locator('.dk-topbar .dk-select-tool')
    await expect(language).toContainText('简体中文')
    await language.click()
    const menu = page.getByRole('menu')
    await solidMenu(menu, language)
    await menu.getByRole('menuitemradio', { name: '日本語', exact: true }).click()
    await expect(language).toContainText('日本語')
    await page.setViewportSize({ width: 820, height: 820 })
    const actions = page.locator('.dk-action-menu-trigger')
    await actions.click()
    await solidMenu(menu, actions)
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
    const toggle = page.locator('.dk-topbar__left .dk-icon-btn').getByRole('button')
    await toggle.focus()
    const tip = page.locator('.dk-tooltip')
    await expect(tip).toBeVisible()
    await expect(tip).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    await expect(tip).not.toHaveCSS('padding-top', '0px')
  })
}
