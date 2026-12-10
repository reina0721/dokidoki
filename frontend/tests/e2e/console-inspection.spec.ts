import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

const domainDir = fileURLToPath(new URL('../../layers/domains/', import.meta.url))
const domainRoutes = readdirSync(domainDir, { withFileTypes: true }).filter(entry => entry.isDirectory()).flatMap(entry =>
  readdirSync(join(domainDir, entry.name, 'app/pages'), { recursive: true, encoding: 'utf8' })
    .filter(name => name.endsWith('.vue')).map(name =>
      ('/' + name.replaceAll('\\', '/')).replace(/\.vue$/, '').replace(/\/index$/, '') || '/'),
).toSorted()

test('split workspace keeps every visible topbar control and shortcut within the viewport', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await mockConsole(page, 'authenticated')
  for (const width of [708, 820, 1024, 1280, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/overview/analytics')
    const toggle = page.getByRole('button', { name: 'Toggle navigation sidebar' })
    await expect(toggle).toBeVisible()
    for (let i = 0; i < 2; i++) {
      if (i) {
        const expanded = await toggle.getAttribute('aria-expanded')
        await toggle.click()
        await expect(toggle).toHaveAttribute('aria-expanded', String(expanded !== 'true'))
      }
      const offsets = await page.locator('.dk-topbar').evaluate(el => {
        const right = document.documentElement.clientWidth
        return Array.from(el.querySelectorAll('button,.dk-btn,.dk-icon-btn')).filter(x => x.getClientRects().length).map(x => x.getBoundingClientRect().right - right)
      })
      expect(Math.max(...offsets), `width ${width}, navigation state ${i}`).toBeLessThanOrEqual(1)
    }
  }
})

test.describe.configure({ mode: 'parallel' })

for (const mode of ['light', 'dark'] as const) for (const width of [820, 1024, 1440]) {
  test(`all domain workspaces at ${width}px in ${mode} mode`, async ({ page }, info) => {
    test.setTimeout(180_000)
    await page.setViewportSize({ width, height: 900 })
    await page.emulateMedia({ reducedMotion: 'reduce', colorScheme: mode })
    await mockConsole(page, 'authenticated', {
      '/api/v1/me/settings': { locale: 'en', themeType: mode },
      '/api/v1/admin/auth/registration-policy': { mode: 'open' },
      '/api/v1/auth/entrance-quiz': { questions: [] },
      '/api/v1/admin/search/synonyms': { groups: [] },
    })
    const exceptions: string[] = []
    page.on('pageerror', err => exceptions.push(err.message))
    await page.goto('/')
    const nav = page.locator('aside nav')
    const sections = nav.locator('[data-nav-group]')
    await expect(sections.first()).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('data-theme', mode)
    async function showGroup(id: string) {
      const section = sections.and(nav.locator(`[data-nav-group="${id}"]`))
      const toggle = section.getByRole('button')
      if (!await toggle.count()) return section
      if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click()
      return width <= 1024 ? page.getByRole('dialog') : section
    }
    const ids = await sections.evaluateAll(nodes => nodes.map(n => n.getAttribute('data-nav-group')!))
    const destinations: Array<{ id: string; path: string }> = []
    for (const id of ids) {
      const section = await showGroup(id)
      const links = section.getByRole('link')
      await expect(links.first()).toBeVisible()
      const items = await links.evaluateAll(nodes => nodes.map(n => n.getAttribute('href')!))
      destinations.push(...items.map(path => ({ id, path })))
      if (width <= 1024 && await page.getByRole('dialog').count()) await page.keyboard.press('Escape')
    }
    const paths: string[] = []
    const findings: Record<string, string[]> = {}
    for (const { id, path } of destinations) {
      const open = await showGroup(id)
      const link = open.locator(`a[href="${path}"]`)
      await link.click()
      await expect(page).toHaveURL(url => url.pathname === path)
      paths.push(path)
      await expect(page.locator('main h1')).toBeVisible()
      await page.locator('main').evaluate(async () => {
        const tags = [...document.querySelectorAll('main *')].map(el => el.localName).filter(tag => tag.startsWith('md-'))
        await Promise.all([...new Set(tags)].map(tag => customElements.whenDefined(tag)))
        await new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done())))
      })
      const pageIssues = await page.evaluate(() => {
        const issues: string[] = []
        const root = document.documentElement
        if (root.scrollWidth > root.clientWidth + 1) issues.push('document ' + root.scrollWidth)
        for (const el of document.querySelectorAll('input[type=date],input[type=datetime-local],select,main pre')) {
          const content = el.textContent?.trimStart()
          if (el.getBoundingClientRect().width > 1 && el.getBoundingClientRect().height > 1 && (el.tagName !== 'PRE' || content?.startsWith('[') || content?.startsWith('{'))) issues.push('raw ' + el.tagName)
        }
        for (const el of document.querySelectorAll('.dk-topbar__right > *, .dk-work-page__actions, .dk-filter-bar, .dk-review-panel, .dk-table, .dk-table__footer, .dk-work-page > *, main section')) {
          const r = el.getBoundingClientRect()
          if (!r.width) continue
          if (r.right > root.clientWidth + 1 || r.left < -1 || el.scrollWidth > el.clientWidth + 2) {
            const overflowing = [...el.querySelectorAll('*')].filter(child => {
              const box = child.getBoundingClientRect()
              return box.width && box.right > r.right + 1
            }).slice(-3).map(child => [child.className, child.textContent?.trim().slice(0, 70)])
            issues.push(el.tagName + '.' + el.className + ' ' + Math.round(r.right) + ' ' + el.scrollWidth + '/' + el.clientWidth + ' ' + JSON.stringify(overflowing))
          }
        }
        for (const el of document.querySelectorAll('.dk-filter-bar')) {
          const controls = [...el.querySelectorAll('.dk-btn,md-filled-text-field,md-filled-select')].filter(e => e.getBoundingClientRect().height > 0)
          for (const [i,a] of controls.entries()) for (const b of controls.slice(i+1)) {
            const x=a.getBoundingClientRect(),y=b.getBoundingClientRect()
            if (Math.abs((x.top+x.bottom-y.top-y.bottom)/2) < 3 && Math.abs(x.height-y.height)>1) issues.push('control heights '+x.height+'/'+y.height)
          }
        }
        return issues
      })
      if (pageIssues.length || exceptions.length) findings[path] = [...pageIssues, ...exceptions.splice(0)]
    }
    await page.goto('/overview/analytics')
    await expect(page.locator('main h1')).toBeVisible()
    const pixels = (await page.screenshot({ animations: 'disabled' })).toString('base64')
    const neutralShare = await page.evaluate(async data => {
      const img = new Image()
      img.src = 'data:image/png;base64,' + data
      await img.decode()
      const canvas = document.createElement('canvas')
      canvas.width = img.width
      canvas.height = img.height
      const ctx = canvas.getContext('2d')!
      ctx.drawImage(img, 0, 0)
      const bytes = ctx.getImageData(0, 0, img.width, img.height).data
      let neutral = 0
      for (let p=0; p<bytes.length; p+=4) {
        const r=bytes[p]!, g=bytes[p+1]!, b=bytes[p+2]!
        if (Math.max(r,g,b)-Math.min(r,g,b)<=10) neutral++
      }
      return neutral/(img.width*img.height)
    }, pixels)
    await info.attach('domain-layout', { body: JSON.stringify({ paths, width, mode, findings, neutralShare }, null, 2), contentType: 'application/json' })
    expect(paths.toSorted()).toEqual(domainRoutes)
    expect(neutralShare).toBeGreaterThanOrEqual(.85)
    expect(findings).toEqual({})
  })
}

test('split workspace tools open using the keyboard and restore focus', async ({ page }) => {
  await page.setViewportSize({ width: 820, height: 900 })
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const tools = page.getByRole('button', { name: 'Workspace tools' })
  await tools.focus()
  await page.keyboard.press('Enter')
  const item = page.getByRole('menuitem', { name: 'Appearance' })
  await expect(item).toBeFocused()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Appearance' })
  await expect(dialog).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(tools).toBeFocused()
})
