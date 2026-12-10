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

test('Enter and the search button both run the result highlighted with the arrow keys', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  const palette = page.getByRole('dialog', { name: 'Search commands' })
  const input = palette.getByRole('searchbox')
  for (const method of ['keyboard', 'button']) {
    await page.goto('/')
    await page.locator('.dk-search-trigger').waitFor()
    await page.keyboard.press('Control+k')
    await expect(input).toBeFocused()
    await input.fill('commerce')
    await input.press('ArrowDown')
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
    const field = page.locator('.dk-palette__input md-filled-text-field')
    const size = await field.boundingBox()
    if (viewportWidth === 1440) expect(size?.width).toBe(560)
    else {
      expect(size!.x).toBeGreaterThan(0)
      expect(size!.x + size!.width).toBeLessThan(viewportWidth)
      expect(size!.width).toBeGreaterThan(viewportWidth * 0.8)
    }
    expect(size?.height).toBe(44)
    const action = page.locator('.dk-palette__execute')
    const box = await action.boundingBox()
    expect(box?.width).toBe(44)
    expect(box?.height).toBe(44)
    const clear = page.getByRole('button', { name: 'Clear search', exact: true })
    await expect(clear).toHaveCount(0)
    await input.fill('uid:1001')
    await action.getByRole('button').focus()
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
