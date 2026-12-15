import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

async function pressGeometricCenter(
  page: Page,
  target: Locator,
  onHeld: () => Promise<void>,
) {
  await target.scrollIntoViewIfNeeded()
  const box = await target.boundingBox()
  expect(box).not.toBeNull()
  await page.mouse.move(box!.x + box!.width / 2, box!.y + box!.height / 2)
  await page.mouse.down()
  try {
    await onHeld()
  } finally {
    await page.mouse.up()
  }
}

function parseRgbLuminance(rgbString: string): number {
  const nums = rgbString.match(/[\d.]+/g)?.map(Number) ?? [0, 0, 0]
  const [r = 0, g = 0, b = 0] = nums
  return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255
}

test('exact geometric center clicks trigger unoccluded water ripples across media cards, row option cards, segmented controls, tabs, and vertical tabs without overflowing pill bounds', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 920 })
  const schemas = [
    { namespace: 'accounts', owner: 'domains.identity', fields: [{ key: 'allowSelfSignup', type: 'bool', default: true }] },
    { namespace: 'analytics', owner: 'domains.analytics', fields: [{ key: 'rollupMinutes', type: 'int', default: 15 }] },
  ]
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' },
    '/api/v1/admin/runtime-config/schemas': schemas,
    '/api/v1/admin/runtime-config/accounts': {
      namespace: 'accounts',
      version: 1,
      schema: schemas[0],
      values: { allowSelfSignup: true },
      defaults: { allowSelfSignup: true },
    },
    '/api/v1/admin/runtime-config/analytics': {
      namespace: 'analytics',
      version: 1,
      schema: schemas[1],
      values: { rollupMinutes: 15 },
      defaults: { rollupMinutes: 15 },
    },
    '/api/v1/auth/registration-policy': { mode: 'open', updatedAt: '2026-12-14T00:00:00Z' },
    '/api/v1/auth/entrance-quiz': {
      questions: [
        { questionId: 'q1', prompt: '社区礼仪第一题', options: ['A', 'B'], correctIndex: 0, active: true },
        { questionId: 'q2', prompt: '社区礼仪第二题', options: ['C', 'D'], correctIndex: 1, active: true },
      ],
    },
  })

  // 1. Global Left Sidebar (图4 Regression Lock): active route displays opaque purple capsule background (--dk-sidebar-selected)
  await page.goto('/')
  const activeSidebarLink = page.locator('.dk-sidebar nav a[aria-current="page"]')
  await expect(activeSidebarLink).toBeVisible()
  await expect(activeSidebarLink).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')

  // 2. Settings Center (/settings/appearance): theme mode cards suppress local ripple for full-viewport circular View Transition,
  //    while palette cards, radius cards, and left vertical tabs spawn crisp water ripples
  await page.goto('/settings/appearance')
  const darkThemeCard = page.getByRole('radio', { name: '深色', exact: true })
  await pressGeometricCenter(page, darkThemeCard, async () => {
    await expect(darkThemeCard.locator('.ripple-circle')).toHaveCount(0)
    await expect(darkThemeCard).toHaveCSS('scale', /^(1|none)$/)
  })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('html')).not.toHaveAttribute('data-dk-theme-vt')

  const skyPaletteCard = page.getByRole('radio', { name: /天空蓝/ })
  await pressGeometricCenter(page, skyPaletteCard, async () => {
    const wrapper = skyPaletteCard.locator(':scope > .ripple-wrapper')
    await expect(wrapper.locator(':scope > .ripple-circle')).toHaveCount(1)
    await expect(wrapper).toHaveCSS('z-index', '4')
  })

  const softRadiusCard = page.getByRole('radio', { name: '温润圆融 (1.35x)', exact: true })
  await pressGeometricCenter(page, softRadiusCard, async () => {
    await expect(softRadiusCard.locator(':scope > .ripple-wrapper > .ripple-circle')).toHaveCount(1)
  })

  const settingsNavItem = page.locator('[data-dk-settings-center]').getByRole('link', { name: '动效与加载', exact: true })
  await pressGeometricCenter(page, settingsNavItem, async () => {
    await expect(settingsNavItem.locator(':scope > .ripple-circle')).toHaveCount(1)
  })

  // 3. Row-variant DkOptionCard (/identity/admission): preserves active mode badge and spawns direct underlay center ripple
  await page.goto('/identity/admission')
  await expect(page.getByText('当前选中')).toBeVisible()
  const invitePolicyCard = page.getByRole('radio', { name: /邀请码准入/ })
  await pressGeometricCenter(page, invitePolicyCard, async () => {
    await expect(invitePolicyCard.locator(':scope > .ripple-circle')).toHaveCount(1)
  })

  // 4. Runtime Config (/site/runtime-config) (图1 Regression Lock):
  //    - All 4 category labels render in full with zero ellipsis truncation (scrollWidth <= clientWidth)
  //    - Clicking any segment keeps white sliding indicator height === button height (~30px) strictly inside the track
  await page.goto('/site/runtime-config')
  const segTrack = page.locator('.dk-segmented__track').first()
  const segRadios = segTrack.locator('[role="radio"]')
  await expect(segRadios).toHaveCount(4)
  const labelOverflow = await segRadios.evaluateAll(buttons =>
    buttons.map(btn => {
      const span = btn.querySelector('.dk-segmented__text > span') as HTMLElement | null
      return span ? span.scrollWidth - span.clientWidth : 0
    }),
  )
  expect(Math.max(...labelOverflow)).toBeLessThanOrEqual(1)

  const domainsSeg = page.getByRole('radio', { name: '业务域', exact: true })
  await pressGeometricCenter(page, domainsSeg, async () => {
    await expect(domainsSeg.locator(':scope > .ripple-circle')).toHaveCount(1)
  })
  const segIndicator = page.locator('.dk-segmented__indicator').first()
  await expect(segIndicator).toBeVisible()
  await expect.poll(async () => {
    const [pill, btn, track] = await Promise.all([
      segIndicator.boundingBox(),
      domainsSeg.boundingBox(),
      segTrack.boundingBox(),
    ])
    if (!pill || !btn || !track) return Infinity
    const xDelta = Math.abs(pill.x - btn.x)
    const hDelta = Math.abs(pill.height - btn.height)
    const bottomOverflow = Math.max(0, (pill.y + pill.height) - (track.y + track.height))
    return Math.max(xDelta, hDelta, bottomOverflow)
  }).toBeLessThanOrEqual(1.5)

  const analyticsVTab = page.getByRole('tab', { name: /站点数据分析/ })
  await pressGeometricCenter(page, analyticsVTab, async () => {
    await expect(analyticsVTab.locator(':scope > .ripple-circle')).toHaveCount(1)
  })

  // 5. Horizontal DkTabs (/identity/users) center click spawns water ripple
  await page.goto('/identity/users')
  const horizontalTab = page.getByRole('tab').nth(1)
  await pressGeometricCenter(page, horizontalTab, async () => {
    await expect(horizontalTab.locator(':scope > .ripple-circle')).toHaveCount(1)
  })
})

test('KIRAKIRA elastic vertical indicator bar unifies Settings Center and Runtime Config without ever vanishing or collapsing to 0px on click', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const schemas = [
    { namespace: 'accounts', owner: 'domains.identity', fields: [{ key: 'allowSelfSignup', type: 'bool', default: true }] },
    { namespace: 'analytics', owner: 'domains.analytics', fields: [{ key: 'rollupMinutes', type: 'int', default: 15 }] },
    { namespace: 'promotions', owner: 'domains.promotions', fields: [{ key: 'commissionBps', type: 'int', default: 500 }] },
  ]
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' },
    '/api/v1/admin/runtime-config/schemas': schemas,
    '/api/v1/admin/runtime-config/accounts': {
      namespace: 'accounts',
      version: 1,
      schema: schemas[0],
      values: { allowSelfSignup: true },
      defaults: { allowSelfSignup: true },
    },
    '/api/v1/admin/runtime-config/analytics': {
      namespace: 'analytics',
      version: 1,
      schema: schemas[1],
      values: { rollupMinutes: 15 },
      defaults: { rollupMinutes: 15 },
    },
    '/api/v1/admin/runtime-config/promotions': {
      namespace: 'promotions',
      version: 1,
      schema: schemas[2],
      values: { commissionBps: 500 },
      defaults: { commissionBps: 500 },
    },
  })

  // Shell A: Settings Center (/settings/appearance -> /settings/shortcuts -> /settings/appearance)
  await page.goto('/settings/appearance')
  const settingsRail = page.locator('[data-dk-settings-center] .dk-vtabs')
  const settingsBar = settingsRail.locator('.dk-vtabs__indicator')
  await expect(settingsBar).toHaveCount(1)
  await expect(settingsBar).toBeVisible()

  const appearanceLink = settingsRail.getByRole('link', { name: '外观', exact: true })
  const shortcutsLink = settingsRail.getByRole('link', { name: '快捷键', exact: true })

  // Hovering nudges tab content +3px horizontally
  await shortcutsLink.hover()
  await expect.poll(() =>
    shortcutsLink.locator('.dk-vtabs__content').evaluate(el => getComputedStyle(el).translate),
  ).toBe('3px')

  // Clicking lower tab slides indicator downward (`data-dir="down"`) to align with target center (height stays 16px, never 0px!)
  await shortcutsLink.click()
  await expect(page).toHaveURL(/\/settings\/shortcuts/)
  await expect(settingsBar).toHaveAttribute('data-dir', 'down')
  await expect.poll(async () => {
    const [barBox, itemBox] = await Promise.all([settingsBar.boundingBox(), shortcutsLink.boundingBox()])
    if (!barBox || !itemBox) return Infinity
    const centerDelta = Math.abs((barBox.y + barBox.height / 2) - (itemBox.y + itemBox.height / 2))
    const heightDelta = Math.abs(barBox.height - 16)
    return Math.max(centerDelta, heightDelta)
  }).toBeLessThanOrEqual(1.6)

  // Clicking upper tab slides indicator upward (`data-dir="up"`)
  await appearanceLink.click()
  await expect(page).toHaveURL(/\/settings\/appearance/)
  await expect(settingsBar).toHaveAttribute('data-dir', 'up')
  await expect.poll(async () => {
    const [barBox, itemBox] = await Promise.all([settingsBar.boundingBox(), appearanceLink.boundingBox()])
    if (!barBox || !itemBox) return Infinity
    const centerDelta = Math.abs((barBox.y + barBox.height / 2) - (itemBox.y + itemBox.height / 2))
    const heightDelta = Math.abs(barBox.height - 16)
    return Math.max(centerDelta, heightDelta)
  }).toBeLessThanOrEqual(1.6)

  // Typing in search box or pressing screenshot hotkeys + mouse-clicking tab must NEVER draw a 2px purple focus outline box
  const settingsSearch = page.locator('[data-dk-settings-center]').getByPlaceholder('搜索设置...')
  await settingsSearch.fill('动效')
  await settingsSearch.fill('')
  await appearanceLink.click()
  await page.keyboard.press('Shift')
  await expect(appearanceLink).toHaveCSS('outline-style', 'none')

  // Real keyboard Tab navigation DOES reveal the accessible focus ring
  await page.keyboard.press('Tab')
  const focusedInSettings = settingsRail.locator(':focus')
  await expect(focusedInSettings).toHaveCSS('outline-style', 'solid')

  // Holding active tab contracts the vertical bar (scale: 1 0.625 -> height ~10px)
  await pressGeometricCenter(page, appearanceLink, async () => {
    await expect.poll(async () => (await settingsBar.boundingBox())?.height ?? 16).toBeLessThan(12.5)
  })
  await expect.poll(async () => (await settingsBar.boundingBox())?.height ?? 0).toBeGreaterThan(14.5)

  // Shell B: Runtime Config (/site/runtime-config) (图2 vs 图3 Regression Lock):
  // Clicking analytics then promotions slides the single purple bar without ever disappearing (height >= 16px)
  await page.goto('/site/runtime-config')
  const rcRail = page.locator('.dk-master-detail__rail .dk-vtabs')
  const rcBar = rcRail.locator('.dk-vtabs__indicator')
  await expect(rcBar).toHaveCount(1)
  await expect(rcBar).toBeVisible()
  await expect.poll(async () => (await rcBar.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(16)

  const rcSearch = page.getByPlaceholder('搜索命名空间或配置键...')
  await rcSearch.fill('a')
  await rcSearch.fill('')

  const analyticsTab = rcRail.getByRole('tab', { name: /站点数据分析/ })
  await analyticsTab.click()
  await expect(rcBar).toHaveAttribute('data-dir', 'down')
  await expect.poll(async () => {
    const [barBox, itemBox] = await Promise.all([rcBar.boundingBox(), analyticsTab.boundingBox()])
    if (!barBox || !itemBox || barBox.height < 15) return Infinity
    return Math.abs((barBox.y + barBox.height / 2) - (itemBox.y + itemBox.height / 2))
  }).toBeLessThanOrEqual(1.6)

  const promotionsTab = rcRail.getByRole('tab', { name: /花火商单与信息流推广/ })
  await promotionsTab.click()
  await page.keyboard.press('Shift')
  await expect(promotionsTab).toHaveCSS('outline-style', 'none')
  await expect(rcBar).toHaveAttribute('data-dir', 'down')
  await expect.poll(async () => {
    const [barBox, itemBox] = await Promise.all([rcBar.boundingBox(), promotionsTab.boundingBox()])
    if (!barBox || !itemBox || barBox.height < 15) return Infinity
    return Math.abs((barBox.y + barBox.height / 2) - (itemBox.y + itemBox.height / 2))
  }).toBeLessThanOrEqual(1.6)
})

test('pressing a wide DkDataTable row produces zero horizontal/vertical shift, keeps sticky header columns aligned, and never paints a black viewport outline', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' },
  })
  await page.goto('/identity/users')

  const viewport = page.locator('.dk-table__viewport')
  const row = viewport.locator('.dk-table__row.dk-press-row').first()
  await expect(row).toBeVisible()

  const beforeRow = (await row.boundingBox())!
  const beforeCells = await row.locator('[role="cell"]').evaluateAll(els =>
    els.map(el => {
      const r = el.getBoundingClientRect()
      return { left: r.left, width: r.width }
    }),
  )
  const headers = await viewport.locator('[role="columnheader"]').evaluateAll(els =>
    els.map(el => {
      const r = el.getBoundingClientRect()
      return { left: r.left, width: r.width }
    }),
  )

  await page.mouse.move(beforeRow.x + beforeRow.width * 0.42, beforeRow.y + beforeRow.height / 2)
  await page.mouse.down()
  try {
    await expect(row.locator(':scope > .ripple-circle')).toHaveCount(1)
    await expect(row).toHaveCSS('scale', /^(1|none)$/)
    const heldRow = (await row.boundingBox())!
    expect(Math.abs(heldRow.x - beforeRow.x)).toBe(0)
    expect(Math.abs(heldRow.y - beforeRow.y)).toBe(0)
    expect(Math.abs(heldRow.width - beforeRow.width)).toBe(0)

    const heldCells = await row.locator('[role="cell"]').evaluateAll(els =>
      els.map(el => {
        const r = el.getBoundingClientRect()
        return { left: r.left, width: r.width }
      }),
    )
    for (let i = 0; i < headers.length; i++) {
      expect(Math.abs(heldCells[i]!.left - beforeCells[i]!.left)).toBeLessThanOrEqual(0.5)
      expect(Math.abs(heldCells[i]!.left - headers[i]!.left)).toBeLessThanOrEqual(1)
    }

    // Viewport container must never render the browser default 2px black focus ring
    await expect(viewport).toHaveCSS('outline-style', 'none')
  } finally {
    await page.mouse.up()
  }
})

test('dark + flat mode preserves strict surface luminance hierarchy, unified DkPagination stays co-linear, and fontScale 1.15 scales sidebar and workspace typography uniformly', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': {
      locale: 'zh-Hans',
      themeType: 'dark',
      flatAppearanceMode: true,
    },
  })
  await page.goto('/identity/users')

  // 1. Unified DkPagination inside DkDataTable footer: select trigger and prev/next buttons share co-linear height (within 1.5px)
  const pager = page.locator('.dk-pagination').first()
  await expect(pager).toBeVisible()
  const selectHeight = (await pager.locator('.dk-select__trigger').boundingBox())!.height
  const btnHeight = (await pager.locator('.dk-icon-btn').first().boundingBox())!.height
  expect(Math.abs(selectHeight - btnHeight)).toBeLessThanOrEqual(1.5)

  // 2. Dark + Flat surface luminance: table card and command palette overlay never invert darker than workspace canvas
  const canvasLum = parseRgbLuminance(
    await page.locator('.dk-shell').evaluate(el => getComputedStyle(el).backgroundColor),
  )
  const tableLum = parseRgbLuminance(
    await page.locator('.dk-table').first().evaluate(el => getComputedStyle(el).backgroundColor),
  )
  expect(tableLum).toBeGreaterThan(canvasLum)

  await page.keyboard.press('Control+k')
  const paletteDialog = page.locator('.dk-palette__content')
  await expect(paletteDialog).toBeVisible()
  const paletteLum = parseRgbLuminance(
    await paletteDialog.evaluate(el => getComputedStyle(el).backgroundColor),
  )
  expect(paletteLum).toBeGreaterThan(canvasLum)
  await page.keyboard.press('Escape')

  // 3. Dynamic --dk-font-scale (1 -> 1.15) scales sidebar nav links and brand title proportionally
  const navLabel = page.locator('.dk-sidebar .dk-nav-item__label').first()
  const brandTitle = page.locator('.dk-sidebar__brand-title')
  const baseNavPx = await navLabel.evaluate(el => Number.parseFloat(getComputedStyle(el).fontSize))
  const baseBrandPx = await brandTitle.evaluate(el => Number.parseFloat(getComputedStyle(el).fontSize))

  await page.evaluate(() => {
    document.documentElement.style.setProperty('--dk-font-scale', '1.15')
  })

  const scaledNavPx = await navLabel.evaluate(el => Number.parseFloat(getComputedStyle(el).fontSize))
  const scaledBrandPx = await brandTitle.evaluate(el => Number.parseFloat(getComputedStyle(el).fontSize))
  expect(scaledNavPx / baseNavPx).toBeCloseTo(1.15, 2)
  expect(scaledBrandPx / baseBrandPx).toBeCloseTo(1.15, 2)
})
