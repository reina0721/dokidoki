import { expect, test, type Locator } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

// Observe the paint sources inside Material's shadow trees as well as the shared pill.
async function traceSelection(shell: Locator, ids: string[]) {
  return shell.evaluate(async (host, selections) => {
    const tabs = [...host.querySelectorAll<HTMLElement>('[role=tab]')]
    const indicators = [...host.querySelectorAll<HTMLElement>('.dk-tabs__indicator'), ...tabs.flatMap(tab => {
      const part = tab.shadowRoot?.querySelector<HTMLElement>('.indicator')
      return part ? [part] : []
    })]
    const sample = () => indicators.filter(el => {
      const css = getComputedStyle(el), r = el.getBoundingClientRect()
      return r.width > 0 && r.height > 1 && Number(css.opacity) > .01 && css.visibility === 'visible'
        && css.backgroundColor !== 'rgba(0, 0, 0, 0)' && css.backgroundColor !== 'transparent'
    }).map(el => {
      const r = el.getBoundingClientRect()
      return { x: r.x, width: r.width, height: r.height }
    })
    const frames = [sample()]
    for (const id of selections) {
      const target = tabs.find(t => t.dataset.id === id)!
      target.click()
      for (let i = 0; i < 3; i++) {
        await new Promise(requestAnimationFrame)
        frames.push(sample())
      }
    }
    await new Promise(resolve => setTimeout(resolve, 380))
    frames.push(sample())
    const selected = tabs.find(t => t.getAttribute('aria-selected') === 'true')!.getBoundingClientRect()
    return { counts: frames.map(f => f.length), x: frames.map(f => f[0]?.x), last: frames.at(-1)![0], target: { x: selected.x, width: selected.width, height: selected.height } }
  }, ids)
}

for (const mode of ['light', 'dark']) {
  test('rapid BI switches paint one continuous pill in ' + mode, async ({ page }) => {
    await mockConsole(page, 'authenticated', { '/api/v1/me/settings': { locale: 'en', themeType: mode } })
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/overview/analytics')
    const tabs = page.locator('.dk-tabs-shell')
    await expect(tabs.getByRole('tab', { name: 'Overview', exact: true })).toBeVisible()
    const run = await traceSelection(tabs, ['content-flow', 'retention', 'revenue', 'content-flow'])
    expect(run.counts, JSON.stringify(run)).toEqual(run.counts.map(() => 1))
    expect(new Set(run.x).size).toBeGreaterThan(5)
    expect(Math.abs(run.last!.x - run.target.x)).toBeLessThanOrEqual(1)
    expect(Math.abs(run.last!.width - run.target.width)).toBeLessThanOrEqual(1)
    expect(Math.abs(run.last!.height - run.target.height)).toBeLessThanOrEqual(1)
  })
}


test('a pointer selection never paints a second tab-shaped surface ahead of the moving indicator', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/overview/analytics')
  const shell = page.locator('.dk-tabs-shell')
  const target = shell.getByRole('tab', { name: 'Content Flow', exact: true })
  await expect(target).toBeVisible()
  const box = (await target.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  const frames = page.evaluate(async () => {
    const track = document.querySelector('.dk-tabs-shell')!
    const to = track.querySelector('md-secondary-tab[data-id="content-flow"]')!
    const ripple = to.shadowRoot!.querySelector('md-ripple')!.shadowRoot!.querySelector('.surface')!
    await new Promise(resolve => to.addEventListener('click', resolve, { once: true }))
    const samples: Array<{ gap: number; hover: number; pressed: number }> = []
    for (let i = 0; i < 15; i++) {
      await new Promise(requestAnimationFrame)
      const indicator = track.querySelector('.dk-tabs__indicator') ?? to.shadowRoot!.querySelector('.indicator')!
      samples.push({
        gap: Math.abs(indicator.getBoundingClientRect().left - to.getBoundingClientRect().left),
        hover: Number(getComputedStyle(ripple, '::before').opacity), pressed: Number(getComputedStyle(ripple, '::after').opacity),
      })
    }
    return samples
  })
  await page.mouse.down()
  await page.mouse.up()
  const observed = await frames
  expect(observed.filter(frame => frame.gap > 12 && Math.max(frame.hover, frame.pressed) > .015), JSON.stringify(observed)).toHaveLength(0)
})


async function alignment(shell: Locator) {
  return shell.evaluate(host => {
    const pill = host.querySelector('.dk-tabs__indicator')!.getBoundingClientRect()
    const tab = host.querySelector('[role=tab][aria-selected=true]')!.getBoundingClientRect()
    return Math.max(Math.abs(pill.left - tab.left), Math.abs(pill.right - tab.right), Math.abs(pill.bottom - tab.bottom))
  })
}

test('copyright keyboard selection updates the URL and follows an asynchronously resized badge', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 780 })
  let release!: () => void
  const gate = new Promise<void>(r => { release = r })
  await page.route('**/studio/source-replacements**', async route => {
    await gate
    await route.fulfill({ json: { data: [], meta: { page: { page: 1, pageSize: 20, total: 12034, hasMore: true } } } })
  })
  await page.goto('/moderation/copyright?tab=dmca&context=test')
  const shell = page.locator('.dk-tabs-shell')
  const first = shell.getByRole('tab', { name: /DMCA Claims/ })
  const next = shell.getByRole('tab', { name: /Source Replacements/ })
  await expect(first).toHaveAttribute('aria-selected', 'true')
  await first.focus()
  await page.keyboard.press('ArrowRight')
  await expect(next).toBeFocused()
  await expect(first).toHaveAttribute('aria-selected', 'true')
  const scroll = await page.evaluate(() => window.scrollY)
  await page.keyboard.press('Enter')
  try {
    await expect(next).toHaveAttribute('aria-selected', 'true')
    await expect(page).toHaveURL(/tab=replacements/)
    await expect(page).toHaveURL(/context=test/)
    await expect.poll(() => alignment(shell)).toBeLessThanOrEqual(1)
  } finally { release() }
  await expect(next).toContainText('12034')
  await expect.poll(() => alignment(shell)).toBeLessThanOrEqual(1)
  expect(await page.evaluate(() => window.scrollY)).toBe(scroll)
  await page.keyboard.press('Home')
  await page.keyboard.press('Space')
  await expect(first).toHaveAttribute('aria-selected', 'true')
  await expect.poll(() => alignment(shell)).toBeLessThanOrEqual(1)
})

test('reduced motion snaps the single indicator to selection in the first painted frame', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/overview/analytics')
  const shell = page.locator('.dk-tabs-shell')
  await expect(shell.getByRole('tab', { name: 'Overview', exact: true })).toBeVisible()
  const values = await shell.evaluate(async host => {
    const tab = host.querySelector<HTMLElement>('[data-id="revenue"]')!
    tab.click()
    await new Promise(requestAnimationFrame)
    const pill = host.querySelector<HTMLElement>('.dk-tabs__indicator')!
    return { error: Math.abs(tab.getBoundingClientRect().left - pill.getBoundingClientRect().left), moving: pill.getAnimations().length }
  })
  expect(values.error).toBeLessThanOrEqual(1)
  expect(values.moving).toBe(0)
})

test('a folded tab track stays hidden and restores aligned selection and focus', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/overview/analytics')
  const shell = page.locator('.dk-tabs-shell')
  await shell.getByRole('tab', { name: 'Content Flow' }).click()
  await page.setViewportSize({ width: 430, height: 800 })
  const picker = shell.getByRole('button', { name: /Sections/ })
  await expect(picker).toBeVisible()
  await expect(shell.locator('.dk-tabs__indicator')).toBeHidden()
  await picker.click()
  await page.getByRole('menuitemradio', { name: 'Revenue & Coins' }).click()
  await page.setViewportSize({ width: 1440, height: 900 })
  const selected = shell.getByRole('tab', { selected: true })
  await expect(selected).toContainText('Revenue & Coins')
  await expect(selected).toBeFocused()
  await expect.poll(() => alignment(shell)).toBeLessThanOrEqual(1)
})


test('physical rapid clicks leave neither a pressed pill nor a stale indicator on the previous tab', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 820 })
  await page.goto('/overview/analytics')
  const shell = page.locator('.dk-tabs-shell')
  await expect(shell.getByRole('tab', { name: 'Overview', exact: true })).toBeVisible()
  const trace = shell.evaluate(async host => {
    const tabs = [...host.querySelectorAll<HTMLElement>('[role=tab]')]
    const indicator = host.querySelector<HTMLElement>('.dk-tabs__indicator')!
    const overlaps: Array<{ id?: string; distance: number; opacity: number }> = []
    let sampled = 0
    await new Promise(resolve => host.addEventListener('pointerdown', resolve, { once: true }))
    const end = performance.now() + 650
    do {
      await new Promise(requestAnimationFrame)
      sampled++
      for (const tab of tabs) {
        const surface = tab.shadowRoot!.querySelector('md-ripple')!.shadowRoot!.querySelector('.surface')!
        const opacity = Math.max(Number(getComputedStyle(surface, '::before').opacity), Number(getComputedStyle(surface, '::after').opacity))
        const distance = Math.abs(tab.getBoundingClientRect().x - indicator.getBoundingClientRect().x)
        if (distance > 12 && opacity > .015) overlaps.push({ id: tab.dataset.id, distance, opacity })
      }
    } while (performance.now() < end)
    return { sampled, overlaps }
  })
  for (const id of ['content-flow', 'overview', 'revenue', 'retention']) {
    const tab = shell.locator('[role=tab][data-id="' + id + '"]')
    const rect = (await tab.boundingBox())!
    await page.mouse.click(rect.x + rect.width / 2, rect.y + rect.height / 2)
    await page.evaluate(() => new Promise(requestAnimationFrame))
  }
  const report = await trace
  await test.info().attach('tab-pointer-frames.json', { body: JSON.stringify(report), contentType: 'application/json' })
  expect(report.sampled).toBeGreaterThan(4)
  expect(report.overlaps).toEqual([])
  await expect(shell.getByRole('tab', { selected: true })).toContainText('Cohort Retention')
  await expect.poll(() => alignment(shell)).toBeLessThanOrEqual(1)
})

test('an unfolded tab shell fits its track instead of stretching across the parent row', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/overview/analytics')
  const shell = page.locator('.dk-tabs-shell')
  await expect(shell.locator('.dk-tabs__indicator')).toBeVisible()
  const widths = await shell.evaluate(el => ({
    shell: el.getBoundingClientRect().width,
    track: el.querySelector('.dk-tabs-track')!.getBoundingClientRect().width,
    parent: el.parentElement!.getBoundingClientRect().width,
  }))
  expect(Math.abs(widths.shell - widths.track)).toBeLessThanOrEqual(1)
  expect(widths.shell).toBeLessThan(widths.parent - 10)
})
