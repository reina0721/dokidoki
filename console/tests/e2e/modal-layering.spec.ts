import { expect, test, type Page } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const slug = 'animation-fixture'
const partition = { slug, level: 1, titles: { en: 'Animation fixture' }, sortOrder: 1, visible: true, ageRating: 'all', children: [] }

async function setup(page: Page, size = { width: 1440, height: 900 }, theme = 'light') {
  const writes: string[] = []
  await mockConsole(page, 'authenticated', {
    '/api/v1/partitions': [partition], '/api/v1/me/settings': { themeType: theme, locale: 'en' },
  })
  page.on('request', request => {
    if (request.url().includes('/api/v1/') && request.method() !== 'GET') writes.push(request.url())
  })
  await page.setViewportSize(size)
  await page.goto('/community/structure?tab=discovery')
  const row = page.getByRole('row').filter({ hasText: slug })
  const edit = row.getByRole('button', { name: 'Edit', exact: true })
  await expect(edit).toBeVisible()
  return { edit, row, writes }
}

async function paintOrder(page: Page) {
  const client = await page.context().newCDPSession(page)
  try {
    const snapshot = await client.send('DOMSnapshot.captureSnapshot', {
      computedStyles: ['background-color', 'opacity', 'display', 'visibility'], includePaintOrder: true,
    })
    const { nodes, layout } = snapshot.documents[0]!
    return layout.nodeIndex.flatMap((node, i) => {
      const attr = (nodes.attributes?.[node] ?? []).map(n => snapshot.strings[n])
      const clazz = attr.indexOf('class')
      const classes = clazz === -1 ? '' : attr[clazz + 1] || ''
      const pseudo = nodes.pseudoType?.index.indexOf(node) ?? -1
      const type = pseudo < 0 ? '' : snapshot.strings[nodes.pseudoType!.value[pseudo]!]
      const kind = type === 'backdrop' || /(?:^|\s)(?:scrim|dk-dialog__overlay)(?:\s|$)/.test(classes) ? 'overlay'
        : classes.split(/\s+/).some(c => ['dk-topbar', 'dk-work-page__heading', 'dk-sidebar', 'dk-table__header'].includes(c)) ? 'shell' : null
      if (!kind) return []
      const [color, opacity, display, visibility] = (layout.styles[i] ?? []).map(n => snapshot.strings[n])
      return [{ kind, name: type || classes, color, opacity, display, visibility,
        order: layout.paintOrders![i]!, bounds: layout.bounds[i]! }]
    })
  } finally { await client.detach() }
}

async function surfacePixels(page: Page) {
  const png = (await page.screenshot({ scale: 'css' })).toString('base64')
  return page.evaluate(async data => {
    const decoded = Uint8Array.from(atob(data), c => c.charCodeAt(0))
    const image = await createImageBitmap(new Blob([decoded], { type: 'image/png' }))
    const canvas = document.createElement('canvas')
    canvas.width = image.width
    canvas.height = image.height
    const context = canvas.getContext('2d', { willReadFrequently: true })!
    context.drawImage(image, 0, 0)
    image.close()
    return ['.dk-sidebar', '.dk-topbar', '.dk-work-page__heading', '.dk-table__header'].map(selector => {
      const box = document.querySelector(selector)!.getBoundingClientRect()
      const x = Math.round(box.x + 6), y = Math.round(box.y + 4)
      return { selector, x, y, rgb: [...context.getImageData(x, y, 1, 1).data].slice(0, 3) }
    })
  }, png)
}

for (const theme of ['light', 'dark']) {
  test('the partition editor dims every surface with one full-screen scrim in ' + theme, async ({ page }, info) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    const { edit, writes } = await setup(page, undefined, theme)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    const before = await surfacePixels(page)
    await edit.click()
    const modal = page.locator('.dk-dialog[data-state="open"]')
    await expect(modal.getByRole('button', { name: 'Save', exact: true })).toBeVisible()
    const layers = await paintOrder(page)
    const after = await surfacePixels(page)
    const overlay = await page.locator('.dk-dialog__overlay[data-state="open"]').evaluate(el => {
      const style = getComputedStyle(el)
      const ctx = document.createElement('canvas').getContext('2d')!
      ctx.fillStyle = style.backgroundColor
      ctx.fillRect(0, 0, 1, 1)
      return {
        position: style.position,
        inset: [style.top, style.right, style.bottom, style.left],
        rgba: [...ctx.getImageData(0, 0, 1, 1).data],
        opacity: Number(style.opacity),
      }
    })
    await info.attach('dialog-paint-order', { body: JSON.stringify({ layers, overlay, before, after }, null, 2), contentType: 'application/json' })
    const shell = layers.filter(layer => layer.kind === 'shell')
    const scrims = layers.filter(layer => layer.kind === 'overlay' && layer.display !== 'none' && layer.visibility === 'visible'
      && Number(layer.opacity) > 0.05 && layer.color !== 'rgba(0, 0, 0, 0)' && layer.color !== 'transparent')
    expect(shell.some(layer => layer.name === 'dk-topbar')).toBe(true)
    expect(shell.some(layer => layer.name === 'dk-work-page__heading')).toBe(true)
    expect(shell.some(layer => layer.name.split(/\s+/).includes('dk-table__header'))).toBe(true)
    expect(scrims).toHaveLength(1)
    for (const layer of scrims) expect(layer.order, JSON.stringify(layers)).toBeGreaterThan(Math.max(...shell.map(s => s.order)))
    const alpha = overlay.rgba[3]! / 255 * overlay.opacity
    expect(alpha).toBeGreaterThan(0.05)
    expect(overlay.position).toBe('fixed')
    expect(overlay.inset).toEqual(['0px', '0px', '0px', '0px'])
    for (const [i, sample] of after.entries()) {
      const previous = before[i]!
      expect(sample.selector).toBe(previous.selector)
      for (const [channel, value] of sample.rgb.entries()) {
        const expected = previous.rgb[channel]! * (1 - alpha) + overlay.rgba[channel]! * alpha
        expect(Math.abs(value - expected), sample.selector + ' rendered color ' + sample.rgb).toBeLessThanOrEqual(3)
      }
      expect(Math.max(...sample.rgb.map((v, c) => Math.abs(v - previous.rgb[c]!))), sample.selector).toBeGreaterThan(3)
    }
    expect(writes).toEqual([])
  })
}

test('the partition editor places its close control at the upper right and restores row focus', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const { edit, writes } = await setup(page)
  await edit.focus()
  await page.keyboard.press('Enter')
  const modal = page.locator('.dk-dialog[data-state="open"]')
  const close = modal.getByRole('button', { name: 'Close', exact: true })
  await expect(close).toBeVisible()
  const title = modal.getByText('Edit Partition', { exact: true })
  await expect(title).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(close).toBeFocused()
  const head = await title.boundingBox()
  const cross = await close.boundingBox()
  const panel = await modal.boundingBox()
  expect(Math.abs(cross!.y + cross!.height / 2 - head!.y - head!.height / 2)).toBeLessThanOrEqual(8)
  expect(panel!.x + panel!.width - (cross!.x + cross!.width)).toBeLessThanOrEqual(36)
  await close.click()
  await expect(modal).toHaveCount(0)
  await expect(edit).toBeFocused()
  expect(writes).toEqual([])
})

test('an outside click targets the modal backdrop without activating the toolbar underneath', async ({ page }) => {
  const { edit, writes } = await setup(page)
  const search = page.locator('.dk-topbar .dk-search-trigger')
  const rect = (await search.boundingBox())!
  const point = { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 }
  await search.evaluate(node => node.addEventListener('click', () => node.setAttribute('data-unexpected-click', 'true'), { once: true }))
  await edit.click()
  const modal = page.locator('.dk-dialog[data-state="open"]')
  await expect(modal.getByRole('button', { name: 'Cancel' })).toBeVisible()
  const hits = await page.evaluate(({ x, y }) => {
    const element = document.elementFromPoint(x, y)
    const title = document.querySelector('main h1')!.getBoundingClientRect()
    const table = document.querySelector('.dk-table__header')!.getBoundingClientRect()
    const heading = document.elementFromPoint(title.x + 8, title.y + 8)
    const column = document.elementFromPoint(table.x + 8, table.y + 8)
    return [element, heading, column].map(hit => hit?.closest('.dk-topbar,.dk-work-page__heading,.dk-table__header')?.className ?? null)
  }, point)
  expect(hits).toEqual([null, null, null])
  await search.focus()
  await expect(search).not.toBeFocused()
  await page.mouse.click(point.x, point.y)
  await expect(modal).toHaveCount(0)
  await expect(search).not.toHaveAttribute('data-unexpected-click', 'true')
  await expect(edit).toBeFocused()
  expect(writes).toEqual([])
})

test('a select inside the editor closes first on Escape and Cancel discards the change', async ({ page }) => {
  const { edit, writes } = await setup(page)
  await edit.click()
  const modal = page.locator('.dk-dialog[data-state="open"]')
  const rating = modal.getByRole('combobox', { name: 'Age Rating' })
  await rating.click()
  const teen = page.getByRole('option', { name: 'Teen (13+)', exact: true })
  await expect(teen).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(teen).toBeHidden()
  await expect(modal).toBeVisible()
  await rating.click()
  await page.getByRole('option', { name: 'Teen (13+)', exact: true }).click()
  await expect(modal.locator('.dk-select')).toHaveAttribute('data-value', 'teen')
  await modal.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(modal).toHaveCount(0)
  await expect(edit).toBeFocused()
  await edit.click()
  await expect(modal.locator('.dk-select')).toHaveAttribute('data-value', 'all')
  await page.keyboard.press('Escape')
  await expect(modal).toHaveCount(0)
  await expect(edit).toBeFocused()
  expect(writes).toEqual([])
})

test('scrolling the scrim leaves the page in place until the editor closes', async ({ page }) => {
  const { edit, writes } = await setup(page, { width: 825, height: 840 })
  await expect.poll(() => page.evaluate(() => document.scrollingElement!.scrollHeight - innerHeight)).toBeGreaterThan(100)
  await edit.click()
  const modal = page.locator('.dk-dialog[data-state="open"]')
  await expect(modal.getByRole('button', { name: 'Save', exact: true })).toBeVisible()
  await page.mouse.move(10, 20)
  const original = await page.evaluate(() => document.scrollingElement!.scrollTop)
  const wheel = page.evaluate(() => new Promise<number>(resolve => {
    window.addEventListener('wheel', () => requestAnimationFrame(() => requestAnimationFrame(() => resolve(document.scrollingElement!.scrollTop))), { once: true, capture: true, passive: true })
  }))
  await page.mouse.wheel(0, 500)
  expect(await wheel).toBe(original)
  await page.keyboard.press('Escape')
  await expect(modal).toHaveCount(0)
  await page.mouse.wheel(0, 500)
  await expect.poll(() => page.evaluate(() => document.scrollingElement!.scrollTop)).toBeGreaterThan(original)
  expect(writes).toEqual([])
})

test('Escape dismisses a rollup confirmation before its maintenance drawer', async ({ page }) => {
  const writes: string[] = []
  await mockConsole(page, 'authenticated')
  page.on('request', request => {
    if (request.url().includes('/api/v1/') && request.method() !== 'GET') writes.push(request.url())
  })
  await page.goto('/overview/analytics')
  const maintenance = page.getByRole('button', { name: 'Maintenance', exact: true })
  await maintenance.click()
  const drawer = page.locator('.dk-drawer__panel')
  const run = drawer.getByRole('button', { name: 'Run BI Rollup', exact: true })
  await run.click()
  const confirmation = page.locator('.dk-dialog[data-state="open"]')
  await expect(confirmation.getByRole('button', { name: 'Recompute Now' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(confirmation).toHaveCount(0)
  await expect(drawer).toBeVisible()
  await expect(run).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(drawer).toHaveCount(0)
  expect(writes).toEqual([])
})

for (const reducedMotion of ['no-preference', 'reduce'] as const) {
  test(`nested drawer + dialog + route jump leaves zero scroll or pointer lock (${reducedMotion})`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion })
    await mockConsole(page, 'authenticated')
    await page.setViewportSize({ width: 900, height: 700 })
    await page.goto('/overview/analytics')

    const maintenance = page.getByRole('button', { name: 'Maintenance', exact: true })
    await maintenance.click()
    await expect(page.locator('.dk-drawer__panel')).toBeVisible()
    await page.locator('.dk-drawer__panel').getByRole('button', { name: 'Run BI Rollup', exact: true }).click()
    await expect(page.locator('.dk-dialog[data-state="open"]')).toBeVisible()

    // Dismiss nested stack via Escape then immediately navigate to another route
    await page.keyboard.press('Escape')
    await expect(page.locator('.dk-dialog[data-state="open"]')).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(page.locator('.dk-drawer__panel')).toHaveCount(0)

    await page.goto('/site/operations?tab=placements')
    await expect.poll(async () => page.evaluate(() => ({
      bodyOverflow: document.body.style.overflow,
      bodyPointer: document.body.style.pointerEvents,
      htmlOverflow: document.documentElement.style.overflow,
      scrollLocked: document.body.hasAttribute('data-scroll-locked'),
    }))).toEqual({
      bodyOverflow: '',
      bodyPointer: '',
      htmlOverflow: '',
      scrollLocked: false,
    })
  })
}
