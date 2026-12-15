import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('KIRAKIRA Settings Center supports cross-category live search, dynamic Design System tokens, and smooth workspace return', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' },
  })
  const consoleErrors: string[] = []
  page.on('pageerror', err => consoleErrors.push(err.message))

  await page.goto('/overview/analytics?tab=retention')
  await expect(page.getByRole('tab', { name: '留存矩阵' })).toHaveAttribute('aria-selected', 'true')

  // Open Settings Center from topbar
  await page.getByRole('button', { name: '外观', exact: true }).click()
  const center = page.locator('[data-dk-settings-center]')
  await expect(center).toBeVisible()
  await expect(page).toHaveURL(/\/settings\/appearance/)
  await expect(center.locator('.dk-vtabs__indicator')).toBeVisible()

  // 1. Dynamic corner radius preset updates root data-radius and computed --dk-radius-scale
  await center.getByRole('radio', { name: '温润圆融 (1.35x)', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-radius', 'soft')
  const radiusScale = await page.locator('html').evaluate(el =>
    getComputedStyle(el).getPropertyValue('--dk-radius-scale').trim(),
  )
  expect(radiusScale).toBe('1.35')

  // 2. Layout & Typography: font scale & density update live CSS custom properties
  await center.getByRole('link', { name: '排版与布局', exact: true }).click()
  await expect(page).toHaveURL(/\/settings\/layout/)
  await center.getByRole('radio', { name: '108% 清晰', exact: true }).click()
  const fontScale = await page.locator('html').evaluate(el =>
    getComputedStyle(el).getPropertyValue('--dk-font-scale').trim(),
  )
  expect(fontScale).toBe('1.08')
  await center.getByRole('radio', { name: '宽适阅读', exact: false }).click()
  await expect(page.locator('html')).toHaveAttribute('data-density', 'spacious')

  // 3. Motion & Loading: motion speed, page transition preset, and independent water-wave ripple switch
  await center.getByRole('link', { name: '动效与加载', exact: true }).click()
  await center.getByRole('radio', { name: '0.75x 敏捷利落', exact: true }).click()
  const motionScale = await page.locator('html').evaluate(el =>
    getComputedStyle(el).getPropertyValue('--dk-motion-scale').trim(),
  )
  expect(motionScale).toBe('0.75')
  await center.getByRole('radio', { name: '景深微缩放', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-page-transition', 'scale')
  await center.getByRole('switch', { name: '点击水波纹触觉反馈', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-ripple', 'false')

  // 4. Cross-category live search ('快捷键') surfaces Shortcuts section immediately
  const searchBox = center.getByPlaceholder('搜索设置...')
  await searchBox.fill('快捷键')
  await expect(center.getByText('全局与审阅队列快捷键')).toBeVisible()
  await searchBox.fill('')

  // 5. Closing via X button returns directly to /overview/analytics?tab=retention with query state intact!
  await center.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(page).toHaveURL(/\/overview\/analytics\?tab=retention/)
  await expect(page.getByRole('tab', { name: '留存矩阵' })).toHaveAttribute('aria-selected', 'true')
  expect(consoleErrors).toEqual([])
})

test('Runtime Config localizes namespaces & fields in 5-locale catalog, keeps left rail sticky during scroll, sizes controls naturally, and persists ?ns= across reload', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 820 })

  const manyFields = Array.from({ length: 18 }, (_, i) => ({
    key: i === 0 ? 'enabled' : i === 1 ? 'rollupIntervalMinutes' : `moderationSlaTargetSeconds_${i}`,
    type: i === 0 ? 'bool' : 'int',
    default: i === 0 ? true : 30 + i * 5,
    min: i === 0 ? undefined : 1,
    max: i === 0 ? undefined : 3600,
    hotReload: true,
    lockedLocal: i === 2,
  }))

  const schemas = [
    { namespace: 'analytics', owner: 'domains.analytics', fields: manyFields },
    { namespace: 'assets.gc', owner: 'domains.assets', fields: [{ key: 'graceHours', type: 'int', default: 24, lockedLocal: true }] },
    { namespace: 'promotions', owner: 'domains.promotions', fields: [{ key: 'brandDealCommissionBps', type: 'int', default: 1000, group: 'brand_deals', hotReload: true }] },
  ]

  await mockConsole(page, 'authenticated', {
    '/api/v1/me/settings': { locale: 'zh-Hans', themeType: 'light' },
    '/api/v1/admin/runtime-config/schemas': schemas,
    '/api/v1/admin/runtime-config/analytics': {
      namespace: 'analytics',
      version: 2,
      updatedAt: '2026-12-13T08:14:00Z',
      updatedBy: '01a26b5b-66c9-722b-a4c3-bde0efb6b2d9',
      schema: schemas[0],
      values: Object.fromEntries(manyFields.map(f => [f.key, f.default])),
      defaults: Object.fromEntries(manyFields.map(f => [f.key, f.default])),
    },
    '/api/v1/admin/runtime-config/promotions': {
      namespace: 'promotions',
      version: 4,
      updatedAt: '2026-12-13T09:00:00Z',
      updatedBy: 'system',
      schema: schemas[2],
      values: { brandDealCommissionBps: 1000 },
      defaults: { brandDealCommissionBps: 1000 },
    },
  })

  const runtimeWarningsAndErrors: string[] = []
  page.on('pageerror', err => runtimeWarningsAndErrors.push(err.message))
  page.on('console', msg => {
    if (msg.type() === 'error' || (msg.type() === 'warning' && msg.text().includes('[Vue warn]'))) {
      runtimeWarningsAndErrors.push(`${msg.type()}: ${msg.text()}`)
    }
  })

  await page.goto('/site/runtime-config')

  // 1. Localized namespace titles & badges (zero raw 'lockedLocal', zero raw 'domains.analytics' badge, zero raw 36-char UUID)
  await expect(page.getByRole('heading', { name: '站点数据分析' })).toBeVisible()
  await expect(page.getByText('数据分析域')).toBeVisible()
  await expect(page.getByText('孤儿媒体资源回收')).toBeVisible()
  await expect(page.getByText('统计指标聚合周期')).toBeVisible()
  await expect(page.getByText('本地只读').first()).toBeVisible()
  await expect(page.getByText('lockedLocal')).toHaveCount(0)
  await expect(page.getByText('01a26b5b-66c9-722b-a4c3-bde0efb6b2d9')).toHaveCount(0)
  await expect(page.getByText('01a26b5b…')).toBeVisible()

  // 2. Numeric input uses compact natural width (<= 220px), not a giant stretched half-screen bar
  const numInput = page.getByRole('spinbutton', { name: '统计指标聚合周期' })
  await expect(numInput).toBeVisible()
  const inputBox = (await numInput.boundingBox())!
  expect(inputBox.width).toBeLessThanOrEqual(220)

  // 3. Split-pane sticky scroll physics: scrolling page down 520px moves right editor up while left rail stays viewport-anchored!
  const rail = page.locator('.dk-master-detail__rail')
  const detailHeader = page.getByRole('heading', { name: '站点数据分析' })
  const railBefore = (await rail.boundingBox())!
  const detailBefore = (await detailHeader.boundingBox())!

  await page.evaluate(() => window.scrollTo(0, 520))
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))

  const railAfter = (await rail.boundingBox())!
  const detailAfter = (await detailHeader.boundingBox())!
  expect(detailBefore.y - detailAfter.y).toBeGreaterThan(400)
  expect(railAfter.y).toBeGreaterThanOrEqual(50)
  expect(railAfter.y).toBeLessThanOrEqual(railBefore.y + 4)

  // 4. Editing a field reveals the sticky dirty save bar; switching namespace syncs ?ns=promotions and survives reload!
  await numInput.fill('45')
  await expect(page.getByText(/已修改 1 项配置/)).toBeVisible()

  await page.evaluate(() => window.scrollTo(0, 0))
  await page.getByRole('tab', { name: /花火商单与信息流推广/ }).click()
  await expect(page).toHaveURL(/ns=promotions/)
  await expect(page.getByRole('heading', { name: '花火商单与信息流推广' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '花火商单撮合与托管' })).toBeVisible()

  await page.reload()
  await expect(page).toHaveURL(/ns=promotions/)
  await expect(page.getByRole('heading', { name: '花火商单与信息流推广' })).toBeVisible()
  expect(runtimeWarningsAndErrors).toEqual([])
})
