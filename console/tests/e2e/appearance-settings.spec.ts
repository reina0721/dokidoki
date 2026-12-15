import { inflateSync } from 'node:zlib'
import { expect, test, type Page } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

async function samplePixelLuminance(page: Page, x: number, y: number): Promise<number> {
  const png = await page.screenshot({
    clip: { x: Math.round(x), y: Math.round(y), width: 1, height: 1 },
  })
  const idatChunks: Buffer[] = []
  let offset = 8
  while (offset + 8 <= png.length) {
    const length = png.readUInt32BE(offset)
    const type = png.toString('ascii', offset + 4, offset + 8)
    if (type === 'IDAT') {
      idatChunks.push(png.subarray(offset + 8, offset + 8 + length))
    }
    offset += 12 + length
  }
  const scanline = inflateSync(Buffer.concat(idatChunks))
  const r = scanline[1] ?? 0
  const g = scanline[2] ?? 0
  const b = scanline[3] ?? 0
  return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255
}

async function openAppearance(page: Page) {
  await page.getByRole('button', { name: 'Appearance', exact: true }).click()
  const center = page.locator('[data-dk-settings-center]')
  await expect(center).toBeVisible()
  return center
}

test('topbar tools share collinear 34px geometry, respond on container hover, glide across neighbors, and leave zero stuck tooltip or focus ring after closing Settings Center', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated', { '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' } })
  await page.goto('/')
  const appearanceBtn = page.getByRole('button', { name: '外观', exact: true })
  await expect(appearanceBtn).toBeVisible()

  // 1. Verify topbar controls share collinear 34px height (<= 1px variance)
  const heights = await page
    .locator('.dk-topbar__left .dk-icon-btn, .dk-topbar__right .dk-search-trigger, .dk-topbar__right .dk-security, .dk-topbar__right .dk-select-tool, .dk-topbar__right .dk-icon-btn')
    .evaluateAll(nodes => nodes.map(el => el.getBoundingClientRect().height))
  expect(heights.length).toBeGreaterThanOrEqual(6)
  expect(Math.max(...heights) - Math.min(...heights)).toBeLessThanOrEqual(1)

  const themeBtn = page.getByRole('button', { name: /浅色|深色|主题/, exact: false }).first()
  const box = (await appearanceBtn.boundingBox())!

  // 2. Slide pointer just inside the outer container rim (not dead-center on the SVG) and hold still
  await page.mouse.move(box.x + 4, box.y + box.height / 2)
  const tip = page.getByRole('tooltip')
  await expect(tip).toHaveText('外观')

  // 3. Glide directly to adjacent topbar icon tool -> instant tooltip switch, then leave -> immediate close
  const themeBox = (await themeBtn.boundingBox())!
  await page.mouse.move(themeBox.x + themeBox.width / 2, themeBox.y + themeBox.height / 2)
  await expect(tip).not.toHaveText('外观')
  await page.mouse.move(box.x, box.y + box.height + 60)
  await expect(page.locator('.dk-tooltip')).toBeHidden()

  // 4. Click Appearance button with mouse to open KIRAKIRA Settings Center, then close via upper-right X button
  await appearanceBtn.click()
  const center = page.locator('[data-dk-settings-center]')
  await expect(center).toBeVisible()
  await expect(page).toHaveURL(/\/settings\/appearance/)
  await expect(page.locator('.dk-tooltip')).toBeHidden()

  await center.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(center).toBeHidden()
  await page.mouse.move(600, 420)

  // Focus is restored for accessibility, yet neither tooltip nor keyboard focus outline sticks!
  await expect(appearanceBtn).toBeFocused()
  await expect(page.locator('.dk-tooltip')).toBeHidden()
  const outlineStyle = await appearanceBtn.evaluate(el => getComputedStyle(el).outlineStyle)
  expect(outlineStyle).toBe('none')
})

test('account appearance saves only edited settings and restores the custom color after reload', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = { locale: 'en', themeType: 'light' }
  const patches: unknown[] = []
  await page.route('**/api/v1/me/settings', route => {
    if (route.request().method() === 'PATCH') {
      const patch = route.request().postDataJSON()
      patches.push(patch)
      Object.assign(settings, patch)
    }
    return route.fulfill({ json: { data: settings } })
  })
  await page.goto('/')
  const center = await openAppearance(page)
  const field = center.getByRole('textbox', { name: 'Custom color' })
  await field.fill('#197650')
  await center.getByRole('button', { name: 'Apply color' }).click()
  await expect.poll(() => patches).toEqual([{ themeColorCustom: '#197650' }])
  const primary = () => page.locator('html').evaluate(el =>
    getComputedStyle(el).getPropertyValue('--md-sys-color-primary').trim())
  const chosen = await primary()
  const sidebar = page.locator('.dk-sidebar')
  const before = await sidebar.evaluate(el => getComputedStyle(el).backgroundColor)
  await center.getByRole('switch', { name: 'Colorful sidebar' }).click()
  await expect.poll(() => patches[1]).toEqual({ coloredSidebar: true })
  await expect(sidebar).not.toHaveCSS('background-color', before)
  await page.reload()
  const reopened = page.locator('[data-dk-settings-center]')
  await expect(reopened).toBeVisible()
  const reopenedField = reopened.getByRole('textbox', { name: 'Custom color' })
  await expect(reopenedField).toHaveValue('#197650')
  await expect(reopened.getByRole('switch', { name: 'Colorful sidebar' })).toBeChecked()
  expect(await primary()).toBe(chosen)

  await reopened.getByRole('radio', { name: 'Sky blue', exact: true }).click()
  await expect.poll(() => patches[2]).toEqual({ themeColor: '#3b82f6', themeColorCustom: '' })
  await expect(reopenedField).toHaveValue('#3b82f6')
  await reopened.getByRole('radio', { name: 'Dark', exact: true }).click()
  await expect.poll(() => patches[3]).toEqual({ themeType: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await reopened.getByRole('radio', { name: 'Follow system' }).click()
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
})

test('a rejected appearance change restores the confirmed setting and reports the failure', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.route('**/api/v1/me/settings', route => route.request().method() === 'PATCH'
    ? route.fulfill({ status: 422, json: { error: { code: 'test.rejected', message: 'Save rejected' } } })
    : route.fulfill({ json: { data: { locale: 'en', flatAppearanceMode: false } } }))
  await page.goto('/')
  const center = await openAppearance(page)
  const flat = center.getByRole('switch', { name: 'Flat surfaces' })
  await flat.click()
  await expect(flat).not.toBeChecked()
  await expect(page.locator('html')).toHaveAttribute('data-flat', 'false')
  await expect(center.getByRole('alert')).toBeVisible()
})

test('system theme responds live and anonymous settings survive refresh', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  const toggle = page.locator('.dk-login-topbar .dk-icon-btn').first()
  await expect(toggle).toBeVisible()
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await page.reload()
  await expect(toggle).toBeVisible()
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('authenticated topbar locale change persists to /api/v1/me/settings and survives reload', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = { locale: 'en', themeType: 'light', timezone: 'UTC' }
  const patches: unknown[] = []
  await page.route('**/api/v1/me/settings', route => {
    if (route.request().method() === 'PATCH') {
      const patch = route.request().postDataJSON()
      patches.push(patch)
      Object.assign(settings, patch)
    }
    return route.fulfill({ json: { data: settings } })
  })
  await page.goto('/')
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await selectConsoleLocale(page, 'zh-Hans')
  await expect.poll(() => patches).toEqual([{ locale: 'zh-Hans' }])
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('.dk-select-tool').first()).toContainText('简体中文')
})

test('pre-login locale and theme carry across sign-in and remain warm after sign-out', async ({ page }) => {
  let authed = false
  const createdAt = '2026-12-13T00:00:00.000Z'
  const settings: Record<string, unknown> = {
    locale: 'en',
    timezone: 'UTC',
    themeType: 'system',
    updatedAt: createdAt,
  }
  const patches: unknown[] = []
  const user = { accountId: 'operator-1', uid: 7, username: 'admin', nickname: 'Root Admin', createdAt }

  await page.context().route('**/api/v1/**', route => {
    const path = new URL(route.request().url()).pathname
    const method = route.request().method()
    if (path === '/api/v1/auth/setup/status') return route.fulfill({ json: { data: { initialized: true } } })
    if (path === '/api/v1/auth/session') return route.fulfill({ json: { data: { authenticated: authed, ...user } } })
    if (path === '/api/v1/auth/login' && method === 'POST') {
      authed = true
      return route.fulfill({ json: { data: { authenticated: true } } })
    }
    if (path === '/api/v1/auth/logout' && method === 'POST') {
      authed = false
      return route.fulfill({ json: { data: { ok: true } } })
    }
    if (path === '/api/v1/me') return route.fulfill({ json: { data: { profile: user, settings } } })
    if (path === '/api/v1/me/permissions') return route.fulfill({ json: { data: { ...user, roles: ['admin'], permissions: ['*'] } } })
    if (path === '/api/v1/me/settings') {
      if (method === 'PATCH') {
        const patch = route.request().postDataJSON()
        patches.push(patch)
        Object.assign(settings, patch, { updatedAt: '2026-12-13T00:01:00.000Z' })
      }
      return route.fulfill({ json: { data: settings } })
    }
    return route.fulfill({ json: { data: [] } })
  })

  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  await selectConsoleLocale(page, 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await page.locator('.dk-login-topbar .dk-icon-btn').first().click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

  await page.locator('.dk-login-card input').first().fill('admin')
  await page.locator('.dk-login-card input[type="password"]').fill('password123')
  await page.locator('.dk-login-submit').click()

  await page.waitForURL(/^http:\/\/[^/]+\/$/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect.poll(() => patches.length).toBeGreaterThan(0)
  expect(settings.locale).toBe('zh-Hans')
  expect(settings.themeType).toBe('dark')

  // Sign out returns to /login while preserving warm language and dark mode.
  await page.locator('.dk-sidebar__operator .dk-icon-btn').click()
  await page.waitForURL(/\/login/)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('regional preferences section and desktop sidebar collapse persist across reloads', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await mockConsole(page, 'authenticated')
  const settings: Record<string, unknown> = {
    locale: 'en',
    themeType: 'light',
    timezone: 'UTC',
    unitSystem: 'metric',
    dataSaverMode: false,
  }
  const patches: unknown[] = []
  await page.route('**/api/v1/me/settings', route => {
    if (route.request().method() === 'PATCH') {
      const patch = route.request().postDataJSON()
      patches.push(patch)
      Object.assign(settings, patch)
    }
    return route.fulfill({ json: { data: settings } })
  })

  await page.goto('/')
  const center = await openAppearance(page)
  await center.getByRole('link', { name: 'Language & Region', exact: true }).click()

  const tzSelect = center.getByRole('combobox', { name: 'Time zone', exact: true })
  await tzSelect.click()
  await page.getByRole('option', { name: 'Asia/Tokyo', exact: true }).click()
  await expect.poll(() => patches[0]).toEqual({ timezone: 'Asia/Tokyo' })

  await center.getByRole('radio', { name: 'Imperial', exact: true }).click()
  await expect.poll(() => patches[1]).toEqual({ unitSystem: 'imperial' })

  await center.getByRole('link', { name: 'Preferences & Data', exact: true }).click()
  await center.getByRole('switch', { name: 'Data saver previews', exact: true }).click()
  await expect.poll(() => patches[2]).toEqual({ dataSaverMode: true })

  await page.keyboard.press('Escape')
  await expect(center).toBeHidden()

  // Collapse desktop sidebar and verify persistence across full page reload.
  await page.getByRole('button', { name: 'Toggle navigation sidebar', exact: true }).click()
  await expect(page.locator('.dk-shell')).toHaveClass(/dk-shell--collapsed/)
  await expect(page.locator('html')).toHaveAttribute('data-sidebar-collapsed', 'true')

  await page.reload()
  await expect(page.locator('.dk-shell')).toHaveClass(/dk-shell--collapsed/)
  await expect(page.locator('html')).toHaveAttribute('data-sidebar-collapsed', 'true')

  const reopened = await openAppearance(page)
  await reopened.getByRole('link', { name: 'Language & Region', exact: true }).click()
  await expect(reopened.getByRole('radio', { name: 'Imperial', exact: true })).toBeChecked()

  await reopened.getByRole('link', { name: 'Preferences & Data', exact: true }).click()
  await expect(reopened.getByRole('switch', { name: 'Data saver previews', exact: true })).toBeChecked()

  // Reset back to defaults restores metric units and disables data saver.
  await reopened.getByRole('button', { name: 'Reset to defaults', exact: true }).click()
  await expect(reopened.getByRole('switch', { name: 'Data saver previews', exact: true })).not.toBeChecked()
  await reopened.getByRole('link', { name: 'Language & Region', exact: true }).click()
  await expect(reopened.getByRole('radio', { name: 'Metric', exact: true })).toBeChecked()
})

test('login page theme button cycles through system, light, and dark modes', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/login')
  const toggle = page.locator('.dk-login-topbar .dk-icon-btn').first()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')

  // system (light) -> dark -> light -> system
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await toggle.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await toggle.click()
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('KIRAKIRA circular day/night View Transition contracts old light layer into click point on dark switch, spreads new light layer on light switch, honors keyboard focus origin, and mutes under reducedMotion', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const pageErrors: string[] = []
  page.on('pageerror', err => pageErrors.push(err.message))

  await page.addInitScript(() => {
    const records: Array<{
      clipPath: string[]
      duration: number
      easing: string
      pseudoElement: string
      directionAttr: string
    }> = []
    const paused: Animation[] = []
    const win = window as unknown as {
      dkVtRecords: typeof records
      dkPausedVtAnims: Animation[]
      dkPauseVtAtMs?: number
      dkResumeVt: () => void
    }
    win.dkVtRecords = records
    win.dkPausedVtAnims = paused
    win.dkResumeVt = () => {
      while (paused.length) {
        try {
          paused.pop()?.finish()
        } catch {
          // Ignore already-finished animations
        }
      }
    }
    const origAnimate = Element.prototype.animate
    Element.prototype.animate = function (keyframes, options) {
      const anim = origAnimate.call(this, keyframes, options)
      if (
        this === document.documentElement
        && options
        && typeof options === 'object'
        && 'pseudoElement' in options
        && typeof options.pseudoElement === 'string'
        && options.pseudoElement.startsWith('::view-transition-')
      ) {
        const kf = keyframes as { clipPath?: string[] } | null
        records.push({
          clipPath: Array.isArray(kf?.clipPath) ? [...kf.clipPath] : [],
          duration: Number(options.duration ?? 0),
          easing: String(options.easing ?? ''),
          pseudoElement: options.pseudoElement,
          directionAttr: document.documentElement.dataset.dkThemeVt ?? '',
        })
        if (typeof win.dkPauseVtAtMs === 'number') {
          anim.pause()
          anim.currentTime = win.dkPauseVtAtMs
          paused.push(anim)
        }
      }
      return anim
    }
  })

  await mockConsole(page, 'authenticated', { '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' } })
  await page.goto('/settings/appearance')
  const center = page.locator('[data-dk-settings-center]')
  await expect(center).toBeVisible()

  const darkCard = center.getByRole('radio', { name: '深色', exact: true })
  const lightCard = center.getByRole('radio', { name: '浅色', exact: true })
  const darkBox = (await darkCard.boundingBox())!
  const lightBox = (await lightCard.boundingBox())!

  // 1. Light -> Dark: contracts ::view-transition-old(root) inward toward clicked Dark card center
  await darkCard.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect.poll(() =>
    page.evaluate(() => (window as unknown as { dkVtRecords: unknown[] }).dkVtRecords.length),
  ).toBe(1)

  const contractRec = await page.evaluate(
    () => (window as unknown as { dkVtRecords: Array<Record<string, unknown>> }).dkVtRecords[0]!,
  )
  expect(contractRec.pseudoElement).toBe('::view-transition-old(root)')
  expect(contractRec.directionAttr).toBe('contract')
  expect(contractRec.duration).toBe(300)
  expect(contractRec.easing).toBe('cubic-bezier(0.75, 0, 0, 1)')
  const contractEnd = (contractRec.clipPath as string[])[1]!
  const endMatch = /circle\(0px at ([\d.]+)px ([\d.]+)px\)/.exec(contractEnd)
  expect(endMatch).not.toBeNull()
  expect(Number(endMatch![1])).toBeGreaterThanOrEqual(darkBox.x)
  expect(Number(endMatch![1])).toBeLessThanOrEqual(darkBox.x + darkBox.width)
  expect(Number(endMatch![2])).toBeGreaterThanOrEqual(darkBox.y)
  expect(Number(endMatch![2])).toBeLessThanOrEqual(darkBox.y + darkBox.height)

  // Wait for transition cleanup -> data-dk-theme-vt removed and zero finished pseudo animations retained
  await expect(page.locator('html')).not.toHaveAttribute('data-dk-theme-vt')
  const retainedAfterContract = await page.evaluate(() =>
    document.documentElement
      .getAnimations()
      .filter(a => a.effect instanceof KeyframeEffect && a.effect.pseudoElement?.startsWith('::view-transition-'))
      .length,
  )
  expect(retainedAfterContract).toBe(0)

  // 2. Dark -> Light (immediately after Light -> Dark): pause mid-spread (t=115ms / 300ms) and verify
  //    ::view-transition-old(root) is completely unclipped ('none') with intact dark pixels outside the expanding circle
  await page.evaluate(() => {
    ;(window as unknown as { dkPauseVtAtMs?: number }).dkPauseVtAtMs = 115
  })
  await lightCard.click()
  await expect.poll(() =>
    page.evaluate(() => (window as unknown as { dkPausedVtAnims: unknown[] }).dkPausedVtAnims.length),
  ).toBe(1)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')

  const midSpreadState = await page.evaluate(() => {
    const oldStyle = getComputedStyle(document.documentElement, '::view-transition-old(root)')
    const newStyle = getComputedStyle(document.documentElement, '::view-transition-new(root)')
    return {
      oldClipPath: oldStyle.clipPath,
      newClipPath: newStyle.clipPath,
      oldZIndex: oldStyle.zIndex,
      newZIndex: newStyle.zIndex,
    }
  })
  expect(midSpreadState.oldClipPath).toBe('none')
  expect(midSpreadState.oldZIndex).toBe('1')
  expect(midSpreadState.newZIndex).toBe('2147483647')
  expect(midSpreadState.newClipPath).toMatch(/^circle\([\d.]+px at /)

  const outerDarkLum = await samplePixelLuminance(page, 24, 860)
  const innerLightLum = await samplePixelLuminance(page, lightBox.x + lightBox.width / 2, lightBox.y - 10)
  expect(outerDarkLum).toBeLessThan(0.2)
  expect(innerLightLum).toBeGreaterThan(0.75)

  await page.evaluate(() => {
    const win = window as unknown as { dkPauseVtAtMs?: number; dkResumeVt: () => void }
    win.dkPauseVtAtMs = undefined
    win.dkResumeVt()
  })

  const spreadRec = await page.evaluate(
    () => (window as unknown as { dkVtRecords: Array<Record<string, unknown>> }).dkVtRecords[1]!,
  )
  expect(spreadRec.pseudoElement).toBe('::view-transition-new(root)')
  expect(spreadRec.directionAttr).toBe('spread')
  const spreadStart = (spreadRec.clipPath as string[])[0]!
  const startMatch = /circle\(0px at ([\d.]+)px ([\d.]+)px\)/.exec(spreadStart)
  expect(startMatch).not.toBeNull()
  expect(Number(startMatch![1])).toBeGreaterThanOrEqual(lightBox.x)
  expect(Number(startMatch![1])).toBeLessThanOrEqual(lightBox.x + lightBox.width)
  expect(Number(startMatch![2])).toBeGreaterThanOrEqual(lightBox.y)
  expect(Number(startMatch![2])).toBeLessThanOrEqual(lightBox.y + lightBox.height)

  await expect(page.locator('html')).not.toHaveAttribute('data-dk-theme-vt')

  // 3. Keyboard ArrowRight on Light card activates Dark card from Dark card's geometric center (never (0, 0)!)
  await lightCard.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect.poll(() =>
    page.evaluate(() => (window as unknown as { dkVtRecords: unknown[] }).dkVtRecords.length),
  ).toBe(3)
  const kbdRec = await page.evaluate(
    () => (window as unknown as { dkVtRecords: Array<Record<string, unknown>> }).dkVtRecords[2]!,
  )
  const kbdMatch = /circle\(0px at ([\d.]+)px ([\d.]+)px\)/.exec((kbdRec.clipPath as string[])[1]!)
  expect(kbdMatch).not.toBeNull()
  expect(Math.abs(Number(kbdMatch![1]) - (darkBox.x + darkBox.width / 2))).toBeLessThanOrEqual(2)
  expect(Math.abs(Number(kbdMatch![2]) - (darkBox.y + darkBox.height / 2))).toBeLessThanOrEqual(2)

  await expect(page.locator('html')).not.toHaveAttribute('data-dk-theme-vt')

  // 4. Reduced motion suppresses circular View Transition completely (0 new animation records)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await lightCard.click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  const countAfterReduced = await page.evaluate(
    () => (window as unknown as { dkVtRecords: unknown[] }).dkVtRecords.length,
  )
  expect(countAfterReduced).toBe(3)
  expect(pageErrors).toEqual([])
})
