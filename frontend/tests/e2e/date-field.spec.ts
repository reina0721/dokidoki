import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test.use({ timezoneId: 'America/Los_Angeles' })

test('analytics dates support calendar paging, selection, today and clearing', async ({ page }) => {
  await page.clock.setFixedTime(new Date('2026-01-12T03:15:00Z'))
  await mockConsole(page, 'authenticated')
  await page.goto('/overview/analytics')
  const field = page.locator('.dk-date-field').first()
  const trigger = field.getByRole('button')
  await expect(trigger).toBeVisible()
  const input = field.locator('input[type=date]')
  const original = await input.inputValue()
  await trigger.click()
  const calendar = page.locator('.dk-date-calendar')
  const heading = calendar.locator('[aria-live]').last()
  const month = await heading.textContent()
  await calendar.getByRole('button', { name: 'Next month' }).click()
  await expect(heading).not.toHaveText(month!)
  await calendar.getByRole('button', { name: 'Previous month' }).click()
  await expect(heading).toHaveText(month!)
  const day = calendar.locator('[data-reka-calendar-cell-trigger]:not([data-outside-view], [data-selected])').first()
  await day.focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  await expect(calendar).toBeHidden()
  await expect(input).not.toHaveValue(original)
  await trigger.click()
  await calendar.getByRole('button', { name: 'Clear', exact: true }).click()
  await expect(input).toHaveValue('')
  await trigger.click()
  await calendar.getByRole('button', { name: 'Today', exact: true }).click()
  await expect(input).toHaveValue('2026-01-11')
})

test('a datetime calendar inside a dialog preserves typed minutes and Escape returns focus', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/badges')
  await page.locator('.dk-badges-page header md-filled-button').first().click()
  const dialog = page.locator('md-dialog[open]')
  const field = dialog.locator('.dk-date-field')
  const trigger = field.getByRole('button')
  await expect(trigger).toBeVisible()
  await trigger.click()
  const calendar = dialog.locator('.dk-date-calendar')
  await expect(calendar).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(calendar).toBeHidden()
  await expect(dialog).toBeVisible()
  await expect(trigger).toBeFocused()
  await trigger.click()
  await calendar.getByRole('button', { name: 'Today', exact: true }).click()
  for (const [part, digits] of [['hour', '09'], ['minute', '37']] as const) {
    const segment = field.locator('[data-reka-date-field-segment="' + part + '"]')
    await segment.focus()
    await page.keyboard.type(digits)
  }
  const input = field.locator('input[type=datetime-local]')
  await expect(input).toHaveValue(/T09:37$/)
  const time = (await input.inputValue()).split('T')[1]!
  await trigger.click()
  await calendar.getByRole('button', { name: 'Next month' }).click()
  await calendar.locator('[data-reka-calendar-cell-trigger]:not([data-outside-view])').first().click()
  await expect(input).toHaveValue(new RegExp('T' + time + '$'))
})

test('the calendar and keyboard segments follow all five console languages', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/overview/analytics')
  const language = page.locator('.dk-topbar md-filled-select').first()
  const field = page.locator('.dk-date-field').first()
  for (const [locale, action] of [
    ['zh-Hans', '今天'], ['zh-Hant', '今天'], ['ja', '今日'], ['ko', '오늘'], ['en', 'Today'],
  ] as const) {
    await language.click()
    await language.locator('md-select-option[value="' + locale + '"]').click()
    await expect(page.locator('html')).toHaveAttribute('lang', locale)
    const year = await page.evaluate(lang => new Intl.DisplayNames(lang, { type: 'dateTimeField' }).of('year'), locale)
    await expect(field.getByRole('spinbutton', { name: year, exact: true })).toBeVisible()
    const separators = await page.evaluate(lang => new Intl.DateTimeFormat(lang, {
      year: 'numeric', month: '2-digit', day: '2-digit',
    }).formatToParts(new Date()).filter(part => part.type === 'literal').map(part => part.value), locale)
    await expect(field.locator('[data-reka-date-field-segment="literal"]')).toHaveText(separators)
    await field.getByRole('button').click()
    await expect(page.locator('.dk-date-calendar').getByRole('button', { name: action, exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
  }
})

test('calendar actions retain typed time from an incomplete date and clear every draft segment', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/identity/badges')
  await page.locator('.dk-badges-page header md-filled-button').first().click()
  const field = page.locator('md-dialog[open] .dk-date-field')
  const input = field.locator('input[type=datetime-local]')
  const trigger = field.getByRole('button')
  const calendar = page.locator('.dk-date-calendar')
  const segment = (part: string) => field.locator('[data-reka-date-field-segment="' + part + '"]')
  for (const [part, digits] of [['hour', '09'], ['minute', '37']] as const) {
    await segment(part).focus()
    await page.keyboard.type(digits)
  }
  await expect(input).toHaveValue('')
  await trigger.click()
  await calendar.getByRole('button', { name: 'Today', exact: true }).click()
  await expect(input).toHaveValue(/T09:37$/)
  await segment('day').press('Backspace')
  await segment('day').press('Backspace')
  await expect(input).toHaveValue('')
  await trigger.click()
  await calendar.locator('[data-reka-calendar-cell-trigger]:not([data-outside-view])').first().click()
  await expect(input).toHaveValue(/T09:37$/)
  await segment('day').press('Backspace')
  await segment('day').press('Backspace')
  await trigger.click()
  await calendar.getByRole('button', { name: 'Clear', exact: true }).click()
  for (const part of ['year', 'month', 'day', 'hour', 'minute']) {
    await expect(segment(part)).toHaveAttribute('data-placeholder', '')
  }
})
