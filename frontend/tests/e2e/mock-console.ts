import type { Page } from '@playwright/test'

export async function mockConsole(
  page: Page,
  state: 'setup' | 'login' | 'authenticated',
  overrides: Record<string, unknown> = {},
) {
  const user = { accountId: 'test-account', uid: 42, username: 'fixture', roles: ['admin'] }
  const responses: Record<string, unknown> = {
    '/api/v1/auth/session': { authenticated: state === 'authenticated', ...user },
    '/api/v1/auth/setup/status': { initialized: state !== 'setup' },
    '/api/v1/setup/topology': { topology: { stores: [], bindings: {} } },
    '/api/v1/me': user,
    '/api/v1/me/permissions': { ...user, permissions: ['*'] },
    '/api/v1/me/settings': { locale: 'en', themeType: 'light' },
    '/api/v1/admin/users': [user],
    ...overrides,
  }
  await page.context().route('**/api/v1/**', route => {
    const path = new URL(route.request().url()).pathname
    const method = route.request().method()
    if (method === 'PATCH' && path === '/api/v1/me/settings') {
      const current = (responses['/api/v1/me/settings'] as Record<string, unknown>) ?? {}
      const patch = (route.request().postDataJSON() ?? {}) as Record<string, unknown>
      const merged = { ...current, ...patch }
      responses['/api/v1/me/settings'] = merged
      return route.fulfill({ json: { data: merged } })
    }
    if (method !== 'GET') {
      return route.fulfill({ status: 405, json: { error: { code: 'unexpected_write' } } })
    }
    return route.fulfill({ json: { data: responses[path] ?? [] } })
  })
}

export async function selectConsoleLocale(page: Page, locale: 'en' | 'zh-Hans' | 'zh-Hant' | 'ja' | 'ko') {
  const names = { en: 'English', 'zh-Hans': '简体中文', 'zh-Hant': '繁體中文', ja: '日本語', ko: '한국어' }
  await page.locator('.dk-select-tool').first().click()
  await page.getByRole('menuitemradio', { name: names[locale], exact: true }).click()
}
