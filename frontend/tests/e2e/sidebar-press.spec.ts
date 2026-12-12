import { expect, test, type Locator, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('the navigation rail follows the viewport and keeps the desktop choice', async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 900 })
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const sidebar = page.locator('.dk-sidebar')
  const current = sidebar.locator('nav a[aria-current="page"]')
  const currentGroup = sidebar.locator('nav [data-nav-group="workspace"] button')
  const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
  const community = sidebar.getByRole('link', { name: 'Open Community Site' })
  const signOut = sidebar.getByRole('button', { name: 'Sign Out' })
  const width = () => sidebar.evaluate(el => el.getBoundingClientRect().width)
  await expect.poll(width).toBeLessThan(100)
  await expect(current).toBeHidden()
  await expect(currentGroup).toHaveAccessibleName('Overview & Insights')
  await toggle.click()
  await expect.poll(width).toBeGreaterThan(160)
  await expect(current.locator('.dk-nav-item__label')).toBeVisible()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await toggle.click()
  await expect.poll(width).toBeLessThan(100)
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(currentGroup).toHaveAttribute('data-current-group', 'true')
  await expect(community).toBeVisible()
  await expect(signOut).toBeEnabled()
  await signOut.focus()
  await expect(signOut).toBeFocused()

  await page.setViewportSize({ width: 1280, height: 900 })
  await expect.poll(width).toBeGreaterThan(160)
  await toggle.click()
  await expect.poll(width).toBeLessThan(100)
  await page.setViewportSize({ width: 800, height: 900 })
  await toggle.click()
  await expect.poll(width).toBeGreaterThan(160)
  await page.setViewportSize({ width: 1280, height: 900 })
  await expect.poll(width).toBeLessThan(100)
  await expect(currentGroup).toHaveAttribute('data-current-group', 'true')
})

async function checkSurfacePress(page: Page, surface: Locator, cancel = false) {
  await surface.hover()
  await page.mouse.down()
  try {
    await expect(surface.locator(':scope > .ripple-circle')).toHaveCount(1)
    await expect(surface).toHaveCSS('overflow', 'clip')
    await expect(surface).not.toHaveCSS('border-top-left-radius', '0px')
    if (cancel) {
      await surface.dispatchEvent('pointercancel', { pointerType: 'mouse', pointerId: 1, isPrimary: true })
      await expect(surface.locator(':scope > .ripple-circle')).toHaveCount(0)
      await page.mouse.move(1, 1)
    }
  } finally {
    await page.mouse.up()
  }
  await expect(surface.locator(':scope > .ripple-circle')).toHaveCount(0)
}

test('brand, active menu item and linked KPI crop water ripples to their shape', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const menuItem = page.locator('.dk-sidebar nav a[aria-current="page"]')
  const selectedColor = await menuItem.evaluate(el => getComputedStyle(el).backgroundColor)
  await expect(menuItem).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await checkSurfacePress(page, menuItem)
  await expect(menuItem).toHaveAttribute('aria-current', 'page')
  await expect(menuItem).toHaveCSS('background-color', selectedColor)
  await checkSurfacePress(page, page.getByRole('link', { name: /Daily Active Users/ }), true)
  await checkSurfacePress(page, page.getByRole('link', { name: 'DokiDoki Console' }), true)
  await expect(page).toHaveURL(/\/$/)
})

test('a button inside a static card owns unified multi-wave KIRAKIRA ripples beneath its foreground', async ({ page }) => {
  await mockConsole(page, 'login')
  await page.goto('/login')
  const card = page.locator('.dk-login-card')
  const button = card.locator('.dk-login-submit')
  await card.getByRole('heading').hover()
  await page.mouse.down()
  try {
    await expect(card.locator(':scope > .ripple-circle')).toHaveCount(0)
  } finally {
    await page.mouse.up()
  }
  await button.hover()
  await page.mouse.down()
  try {
    const circle = button.locator(':scope > .ripple-circle')
    await expect(circle).toHaveCount(1)
    await expect(button).toHaveCSS('isolation', 'isolate')
    await expect(circle).toHaveCSS('z-index', '-1')
    await expect(button).toHaveCSS('scale', '0.98')
    await expect(card).toHaveCSS('scale', /^(1|none)$/)
    await expect(card).toHaveCSS('translate', /^(0px|none)$/)
  } finally {
    await page.mouse.up()
  }
  // Second rapid press while first wave is still fading -> multi-wave superposition
  await page.mouse.down()
  try {
    await expect.poll(() => button.locator(':scope > .ripple-circle').count()).toBeGreaterThanOrEqual(2)
  } finally {
    await page.mouse.up()
  }
  await expect(button).toHaveCSS('scale', /^(1|none)$/)
  await expect(button.locator(':scope > .ripple-circle')).toHaveCount(0)
})

test('an icon button inside an actionable table row keeps its own press', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/users')
  const row = page.getByRole('row').filter({ has: page.getByRole('button', { name: 'Inspect 42' }) })
  const button = row.locator('.dk-table__primary-action')
  await button.hover()
  await expect(row).toHaveCSS('translate', /^(0px|none)$/)
  await page.mouse.down()
  try {
    await expect(button.locator(':scope > .ripple-circle')).toHaveCount(1)
    await expect(button).toHaveCSS('scale', '0.98')
    await expect(row).toHaveCSS('scale', /^(1|none)$/)
    await expect(row.locator(':scope > .ripple-circle')).toHaveCount(0)
  } finally {
    await page.mouse.up()
  }
  await expect(page.locator('.dk-user-drawer')).toBeVisible()
})

test('a native navigation link responds to Enter and leaves Space to the browser', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const link = page.locator('.dk-sidebar nav a[aria-current="page"]')
  await link.focus()
  await page.keyboard.down('Space')
  try {
    await expect(link).not.toHaveAttribute('data-dk-pressed')
  } finally {
    await page.keyboard.up('Space')
  }
  await page.keyboard.down('Enter')
  try {
    await expect(link).toHaveAttribute('data-dk-pressed', '')
    await page.keyboard.press('Shift')
    await expect(link).toHaveAttribute('data-dk-pressed', '')
  } finally {
    await page.keyboard.up('Enter')
  }
  await expect(link).not.toHaveAttribute('data-dk-pressed')
})

test('a native tag button shows press feedback through Space activation', async ({ page }) => {
  const tag = { tagId: 21, displayName: 'Animation' }
  await mockConsole(page, 'authenticated', {
    '/api/v1/tags': [tag],
    '/api/v1/tags/21': tag,
    '/api/v1/tags/21/wiki': { ...tag, names: [], parents: [], children: [], synonyms: [] },
  })
  await page.goto('/video/tags')
  const button = page.locator('.dk-tag-list').getByRole('button', { name: 'Animation' })
  await button.focus()
  await page.keyboard.down('Space')
  try {
    await expect(button).toHaveAttribute('data-dk-pressed', '')
  } finally {
    await page.keyboard.up('Space')
  }
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await expect(button).not.toHaveAttribute('data-dk-pressed')
})

test('a linked card settles on press and lifts again on release under the pointer', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const card = page.getByRole('link', { name: /Daily Active Users/ })
  const surface = page.locator('.dk-stat-card').filter({ hasText: 'Daily Active Users' })
  const elevation = () => surface.evaluate(el => getComputedStyle(el).getPropertyValue('--md-elevation-level').trim())
  const [rest, hover] = await surface.evaluate(el => ['--dk-card-elevation', '--dk-card-hover-elevation'].map(name =>
    getComputedStyle(el).getPropertyValue(name).trim(),
  ))
  expect(Number(hover)).toBeGreaterThan(Number(rest))
  await card.hover()
  await expect(surface).toHaveCSS('translate', '0px -1px')
  await expect.poll(elevation).toBe(hover)
  // Retain this document while exercising the native mouseup + click sequence.
  await card.evaluate(el => el.addEventListener('click', event => event.preventDefault(), { capture: true, once: true }))
  await page.mouse.down()
  try {
    await expect(surface).toHaveCSS('translate', '0px')
    await expect.poll(elevation).toBe(rest)
    await expect(card.locator(':scope > .ripple-circle')).toHaveCount(1)
  } finally {
    await page.mouse.up()
  }
  await expect(surface).toHaveCSS('translate', '0px -1px')
  await expect.poll(elevation).toBe(hover)
  await expect(card.locator(':scope > .ripple-circle')).toHaveCount(0)
})

test('a secondary control in a linked card preserves its own native action', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const card = page.locator('.dk-stat-card').filter({ hasText: 'Daily Active Users' })
  // This KPI normally has a text-only slot. Add a native control to exercise the compound card.
  await card.locator('.dk-stat-card__top').evaluate(content => {
    const checkbox = document.createElement('input')
    checkbox.type = 'checkbox'
    checkbox.setAttribute('aria-label', 'Pin metric')
    content.append(checkbox)
  })
  const checkbox = card.getByRole('checkbox', { name: 'Pin metric' })
  await checkbox.hover()
  await expect(card).toHaveCSS('translate', /^(0px|none)$/)
  await page.mouse.down()
  try {
    await expect(card).toHaveCSS('scale', /^(1|none)$/)
    await expect(card.locator('.ripple-circle')).toHaveCount(0)
  } finally {
    await page.mouse.up()
  }
  await expect(checkbox).toBeChecked()
  await expect(page).toHaveURL(/\/$/)
})

test('text and icon buttons contract through a keyboard press and restore on release', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const search = page.locator('.dk-search-trigger')
  const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
  for (const host of [search, toggle] as const) {
    await host.focus()
    await page.keyboard.down('Space')
    try {
      await expect(host).toHaveCSS('scale', '0.98')
      await expect(host).toHaveAttribute('data-dk-pressed', '')
      await expect(host.locator('.ripple-circle')).toHaveCount(0)
    } finally {
      await page.keyboard.up('Space')
    }
    await expect(host).toHaveCSS('scale', /^(1|none)$/)
    await expect(host).not.toHaveAttribute('data-dk-pressed')
    await page.keyboard.press('Escape')
  }
})

for (const width of [1280, 800]) {
  test(`navigation icons have independent hover, held and current states at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 860 })
    await mockConsole(page, 'authenticated')
    await page.goto('/')
    const compact = width === 800
    const link = compact ? page.locator('nav [data-nav-group="workspace"] button') : page.locator('nav a[aria-current="page"]')
    const icon = link.locator('svg').first()
    const selectedColor = await link.evaluate(el => getComputedStyle(el).backgroundColor)
    const other = compact ? page.locator('nav [data-nav-group="content"] button') : page.locator('nav a[href="/overview/analytics"]')
    await other.hover()
    await expect(other).not.toHaveAttribute('aria-current', 'page')
    await expect(other).not.toHaveCSS('background-color', selectedColor)
    await link.hover()
    await expect.poll(() => icon.evaluate(el => Number(getComputedStyle(el).scale))).toBeGreaterThan(1)
    await page.mouse.down()
    try {
      await expect.poll(() => icon.evaluate(el => Number(getComputedStyle(el).scale))).toBeLessThan(1)
      await expect(link.locator(':scope > .ripple-circle')).toHaveCount(1)
      await expect(link).toHaveAttribute(compact ? 'data-current-group' : 'aria-current', compact ? 'true' : 'page')
      await expect(link).toHaveCSS('background-color', selectedColor)
    } finally {
      await page.mouse.up()
    }
    if (compact) await page.keyboard.press('Escape')
    await expect.poll(() => icon.evaluate(el => Number(getComputedStyle(el).scale))).toBeGreaterThan(1)
    await page.mouse.move(1, 1)
    await expect(icon).toHaveCSS('scale', /^(1|none)$/)
    await expect(link).toHaveAttribute(compact ? 'data-current-group' : 'aria-current', compact ? 'true' : 'page')
    await expect(link).toHaveCSS('background-color', selectedColor)
  })
}

for (const source of ['account', 'system']) {
  test(`${source} reduced motion keeps static feedback without nav or card movement`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: source === 'system' ? 'reduce' : 'no-preference' })
    await mockConsole(page, 'authenticated')
    await page.goto('/')
    const link = page.locator('.dk-sidebar nav a[aria-current="page"]')
    await expect(link).toBeVisible()
    if (source === 'account') {
      await page.evaluate(() => { document.documentElement.dataset.reducedMotion = 'true' })
    }
    await link.hover()
    await page.mouse.down()
    try {
      await expect(link.locator('.dk-nav-item__icon')).toHaveCSS('scale', '1')
      await expect(link).toHaveAttribute('data-dk-pressed', '')
      await expect(link.locator('.ripple-circle')).toHaveCount(0)
    } finally {
      await page.mouse.up()
    }
    const card = page.locator('.dk-stat-card').filter({ hasText: 'Daily Active Users' })
    const cardLink = card.getByRole('link')
    await cardLink.hover()
    await expect(card).toHaveCSS('translate', '0px')
    await page.mouse.down()
    try {
      await expect(card).toHaveCSS('scale', '1')
      await expect(cardLink).toHaveAttribute('data-dk-pressed', '')
      await expect(card.locator('.ripple-circle')).toHaveCount(0)
    } finally {
      await page.mouse.move(1, 1)
      await page.mouse.up()
    }
    await expect(cardLink).not.toHaveAttribute('data-dk-pressed')
  })
}

test('first navigation and subsequent active-link changes keep fading ripples clipped inside the clicked link', async ({ page }) => {
  await page.setViewportSize({ width: 1500, height: 920 })
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const nav = page.locator('aside nav')
  await expect(nav.getByRole('link', { name: 'Overview Dashboard' })).toBeVisible()
  const collect = await nav.evaluateHandle(host => {
    const evidence = { count: 0, groups: [] as string[], violations: [] as string[] }
    function measure() {
      for (const circle of host.querySelectorAll('.ripple-circle')) {
        const link = circle.closest('.ripple') as HTMLElement | null
        if (!link) continue
        evidence.count++
        const group = link.matches('button') ? link.closest('[data-nav-group]')?.getAttribute('data-nav-group') : null
        if (group && !evidence.groups.includes(group)) evidence.groups.push(group)
        if (getComputedStyle(link).overflow !== 'clip') {
          evidence.violations.push(`${link.getAttribute('href') ?? link.tagName}: overflow=${getComputedStyle(link).overflow}`)
        }
      }
    }
    const changes = new MutationObserver(measure)
    changes.observe(host, { attributes: true, childList: true, subtree: true })
    host.addEventListener('pointerdown', measure)
    return { evidence, finish: () => { changes.disconnect(); host.removeEventListener('pointerdown', measure); return evidence } }
  })
  for (const [link, url] of [['Moderation Workbench', '/moderation/workbench'], ['Overview Dashboard', '/'], ['BI Analytics', '/overview/analytics']] as const) {
    const group = nav.locator(`[data-nav-group="${url.startsWith('/moderation') ? 'content' : 'workspace'}"]`).getByRole('button')
    if (await group.getAttribute('aria-expanded') !== 'true') await group.click()
    await nav.getByRole('link', { name: link, exact: true }).click()
    await page.waitForURL(u => u.pathname === url)
    await expect(nav.locator('a[aria-current="page"]')).toHaveAttribute('href', url)
  }
  await expect(nav.locator('.ripple-circle')).toHaveCount(0)
  const measured = await collect.evaluate(result => result.finish())
  expect(measured.count).toBeGreaterThan(0)
  expect(measured.groups).toEqual(expect.arrayContaining(['content', 'workspace']))
  expect(measured.violations).toEqual([])
})
