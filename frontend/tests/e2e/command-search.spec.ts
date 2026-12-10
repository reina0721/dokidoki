import { expect, test } from '@playwright/test'
import { mockConsole, selectConsoleLocale } from './mock-console.ts'

test('command search keeps syntax optional and the magnifier executes the keyboard selection', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const trigger = page.locator('.dk-search-trigger')
  await expect(trigger.locator('.dk-search-trigger__placeholder')).toHaveText('Search')
  await trigger.click()
  const palette = page.getByRole('dialog', { name: 'Search commands', exact: true })
  const input = palette.getByRole('searchbox', { name: 'Search commands', exact: true })
  await expect(input).toBeFocused()
  const syntax = palette.locator('details')
  await expect(syntax).not.toHaveAttribute('open', '')
  await syntax.locator('summary').click()
  for (const example of ['retention', 'uid:1001', 'DK12345', 'case:case-17']) {
    await expect(syntax.getByText(example, { exact: true })).toBeVisible()
  }
  await syntax.locator('summary').click()
  await input.fill('unlikely_unknown_query')
  await expect(palette.getByRole('status')).toContainText('No matching')
  await expect(palette.getByRole('button', { name: 'Run selected result' })).toBeDisabled()
  await input.fill('retention')
  await palette.getByRole('button', { name: 'Run selected result' }).click()
  await expect(page).toHaveURL(/\/overview\/analytics$/)
  await trigger.click()
  await expect(input).toBeFocused()
  await expect(syntax).not.toHaveAttribute('open', '')
  await input.fill('dk12345')
  await input.press('Enter')
  await expect(page).toHaveURL(/\/video\/pending\?q=DK12345/)
})

test('IME selection does not run a command or dismiss the palette', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const trigger = page.locator('.dk-search-trigger')
  await trigger.click()
  const palette = page.getByRole('dialog', { name: 'Search commands', exact: true })
  const input = palette.getByRole('searchbox')
  await input.fill('case:case-17')
  await input.dispatchEvent('compositionstart', { bubbles: true, composed: true })
  await input.dispatchEvent('keydown', { key: 'Enter', isComposing: true, composed: true })
  await input.dispatchEvent('keydown', { key: 'Escape', keyCode: 229, composed: true })
  await input.dispatchEvent('keydown', { key: 'Enter', composed: true })
  await expect(palette).toBeVisible()
  await input.dispatchEvent('compositionend', { bubbles: true, composed: true })
  await expect(palette).toBeVisible()
  await palette.getByRole('button', { name: 'Run selected result' }).click()
  await expect(page).toHaveURL(/\/moderation\/workbench\?caseId=case-17/)
  await trigger.click()
  await input.press('Escape')
  await expect(palette).toBeHidden()
  await expect(trigger.getByRole('button')).toBeFocused()
})

test('keyboard and pointer highlights choose the same command with Enter or the search button', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const palette = page.getByRole('dialog', { name: 'Search commands' })
  const input = palette.getByRole('searchbox')
  for (const method of ['keyboard', 'button', 'pointer']) {
    await page.goto('/')
    await page.locator('.dk-search-trigger').waitFor()
    await page.keyboard.press('Control+k')
    await expect(input).toBeFocused()
    await input.fill('commerce')
    if (method === 'pointer') await palette.getByRole('listitem').getByRole('button', { name: /Promotions/ }).hover()
    else await input.press('ArrowDown')
    await expect(palette.locator('.dk-palette__item--active')).toContainText('Promotions')
    if (method === 'keyboard') await input.press('Enter')
    else await palette.getByRole('button', { name: 'Run selected result' }).click()
    await expect(page).toHaveURL(/\/commerce\/promotions$/)
  }
})

test('the search label, action and optional syntax follow the current language', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const trigger = page.locator('.dk-search-trigger')
  for (const [locale, shortLabel, label, action, syntax] of [
    ['zh-Hans', '搜索', '搜索命令', '执行选中结果', '搜索语法'],
    ['zh-Hant', '搜尋', '搜尋指令', '執行選取結果', '搜尋語法'],
    ['ja', '検索', 'コマンド検索', '選択した結果を実行', '検索構文'],
    ['ko', '검색', '명령 검색', '선택한 결과 실행', '검색 구문'],
    ['en', 'Search', 'Search commands', 'Run selected result', 'Search syntax'],
  ] as const) {
    await selectConsoleLocale(page, locale)
    await expect(trigger.locator('.dk-search-trigger__placeholder')).toHaveText(shortLabel)
    await trigger.click()
    const palette = page.getByRole('dialog', { name: label, exact: true })
    await expect(palette.getByRole('searchbox', { name: label, exact: true })).toBeFocused()
    await expect(palette.getByRole('button', { name: action, exact: true })).toBeVisible()
    await expect(palette.locator('summary')).toHaveText(syntax)
    await page.keyboard.press('Escape')
    await expect(palette).toBeHidden()
    await expect(trigger.getByRole('button')).toBeFocused()
  }
})

test('the search field fits the viewport and preserves the topbar actions when closed', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  for (const viewportWidth of [1440, 390, 320]) {
    await page.setViewportSize({ width: viewportWidth, height: 844 })
    await page.goto('/')
    const right = page.locator('.dk-topbar__right')
    await right.locator('.dk-select-tool').waitFor()
    await right.evaluate(async bar => {
      const controls = [...bar.children] as (HTMLElement & { updateComplete?: Promise<boolean> })[]
      await Promise.all(controls.filter(el => el.localName.startsWith('md-')).map(async el => {
        await customElements.whenDefined(el.localName)
        await el.updateComplete
      }))
    })
    const positions = () => right.locator(':scope > *').evaluateAll(controls =>
      controls.map(control => {
        const { x, y, width, height } = control.getBoundingClientRect()
        return { x, y, width, height }
      }),
    )
    const original = await positions()
    for (const control of original) {
      expect(control.x).toBeGreaterThanOrEqual(0)
      expect(control.x + control.width).toBeLessThanOrEqual(viewportWidth)
    }
    await page.locator('.dk-search-trigger').click()
    const input = page.getByRole('searchbox')
    await expect(input).toBeFocused()
    const palette = page.getByRole('dialog', { name: 'Search commands', exact: true })
    const field = palette.locator('md-filled-text-field:defined')
    const size = await field.boundingBox()
    const panel = (await palette.boundingBox())!
    expect(size!.x).toBeGreaterThan(0)
    expect(size!.x + size!.width).toBeLessThan(viewportWidth)
    expect(Math.abs(size!.x - panel.x)).toBeLessThanOrEqual(1)
    expect(Math.abs(size!.y - panel.y)).toBeLessThanOrEqual(1)
    expect(Math.abs(size!.x + size!.width - panel.x - panel.width)).toBeLessThanOrEqual(1)
    expect(size?.height).toBe(44)
    const action = palette.getByRole('button', { name: 'Run selected result', exact: true })
    const box = await action.boundingBox()
    expect(box?.width).toBe(44)
    expect(box?.height).toBe(44)
    expect(Math.abs(box!.x + box!.width - panel.x - panel.width)).toBeLessThanOrEqual(1)
    expect(Math.abs(box!.y - size!.y)).toBeLessThanOrEqual(1)
    const clear = page.getByRole('button', { name: 'Clear search', exact: true })
    await expect(clear).toHaveCount(0)
    await input.fill('uid:1001')
    await action.focus()
    await expect(clear).toBeVisible()
    const clearBox = await clear.boundingBox()
    expect(clearBox!.x + clearBox!.width).toBeLessThanOrEqual(box!.x + 1)
    await expect.poll(() => action.boundingBox()).toEqual(box)
    await clear.click()
    await expect(input).toHaveValue('')
    await expect(input).toBeFocused()
    await expect(clear).toHaveCount(0)
    await expect.poll(() => action.boundingBox()).toEqual(box)
    await input.press('Escape')
    await expect(input).toBeHidden()
    expect(await positions()).toEqual(original)
  }
})

test('pointer and keyboard can use the search suffix without a clipped tooltip', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  await page.locator('.dk-search-trigger').click()
  const palette = page.getByRole('dialog', { name: 'Search commands', exact: true })
  const input = palette.getByRole('searchbox')
  const run = palette.getByRole('button', { name: 'Run selected result', exact: true })
  const clear = palette.getByRole('button', { name: 'Clear search', exact: true })
  await expect(input).toBeFocused()
  await page.clock.install()
  await run.hover()
  await page.clock.runFor(750)
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  const leadingRadius = await run.evaluate(el => Number.parseFloat(getComputedStyle(el).borderStartStartRadius))
  expect(leadingRadius).toBe(0)
  await input.fill('commerce')
  await clear.hover()
  await page.clock.runFor(750)
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  await clear.focus()
  await clear.press('Enter')
  await expect(input).toHaveValue('')
  await expect(input).toBeFocused()
  await input.fill('commerce')
  const options = palette.getByRole('listitem').getByRole('button')
  await options.nth(0).focus()
  await page.keyboard.press('ArrowDown')
  await expect(options.nth(1)).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/commerce\/promotions$/)
})

test('command rows keep one icon and text column with separate group and security details', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  for (const width of [1440, 320]) {
    await page.setViewportSize({ width, height: 768 })
    await page.locator('.dk-search-trigger').click()
    const palette = page.getByRole('dialog', { name: 'Search commands', exact: true })
    const input = palette.getByRole('searchbox')
    await input.fill('commerce')
    const rows = palette.getByRole('listitem')
    await expect(rows).toHaveCount(3)
    const layout = await rows.evaluateAll(items => items.map(item => {
      const button = item.querySelector('.dk-palette__item')!
      const text = document.createTreeWalker(button, NodeFilter.SHOW_TEXT)
      const parts = []
      for (let node = text.nextNode(); node; node = text.nextNode()) {
        if (!node.textContent?.trim() || node.parentElement?.closest('svg')) continue
        const range = document.createRange()
        range.selectNodeContents(node)
        const { left, right, top, bottom } = range.getBoundingClientRect()
        const style = getComputedStyle(node.parentElement!)
        parts.push({ left, right, top, bottom, size: Number.parseFloat(style.fontSize), color: style.color })
      }
      const row = item.getBoundingClientRect()
      return { icon: button.querySelector('svg')!.getBoundingClientRect().left, left: row.left, right: row.right, parts }
    }))
    for (const row of layout) {
      const [title, group] = row.parts
      expect(row.icon - row.left).toBeLessThanOrEqual(24)
      expect(Math.abs(row.icon - layout[0]!.icon)).toBeLessThanOrEqual(1)
      expect(Math.abs(title!.left - layout[0]!.parts[0]!.left)).toBeLessThanOrEqual(1)
      expect(title!.left).toBeGreaterThan(row.icon)
      expect(Math.abs(title!.left - group!.left)).toBeLessThanOrEqual(1)
      expect(group!.top).toBeGreaterThanOrEqual(title!.bottom - 1)
      expect(group!.size).toBeLessThan(title!.size)
      expect(group!.color).not.toBe(title!.color)
    }
    const secured = layout[2]!
    const [title, group] = secured.parts
    const badge = rows.nth(2).getByText('High security', { exact: true })
    await expect(badge).toBeVisible()
    const chip = (await badge.boundingBox())!
    if (width === 320) {
      expect(chip.y).toBeGreaterThanOrEqual(group!.bottom - 1)
      expect(Math.abs(chip.x - title!.left)).toBeLessThanOrEqual(1)
    } else {
      expect(chip.x).toBeGreaterThanOrEqual(Math.max(title!.right, group!.right) - 1)
    }
    expect(chip.x + chip.width).toBeLessThanOrEqual(secured.right)
    await input.press('Escape')
    await expect(palette).toBeHidden()
  }
})
