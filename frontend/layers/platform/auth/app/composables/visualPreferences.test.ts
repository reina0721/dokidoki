import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

const { requestData, request, requestRaw, initConsoleI18n, setConsoleRegionalPrefs } = vi.hoisted(() => ({
  requestData: vi.fn(),
  request: vi.fn(),
  requestRaw: vi.fn(),
  initConsoleI18n: vi.fn(() => Promise.resolve()),
  setConsoleRegionalPrefs: vi.fn(() => Promise.resolve()),
}))
vi.mock('@dokidoki/platform-data', () => ({
  useApiClient: () => ({ requestData, request, requestRaw }),
}))
vi.mock('@dokidoki/platform-i18n', () => ({
  initConsoleI18n,
  setConsoleRegionalPrefs,
}))

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

describe('console preference lifecycle and synchronization', () => {
  let account: string
  let settings: Record<string, unknown>
  let meResponse: Record<string, unknown>
  let patch: (body: Record<string, unknown>) => Promise<Record<string, unknown>>
  let storageMap: Map<string, string>

  beforeAll(async () => {
    // Transform the shared UI graph before each case creates its own auth state and browser mocks.
    await import('./visualPreferences.ts')
  }, 60_000)

  beforeEach(() => {
    vi.resetModules()
    storageMap = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => storageMap.get(key) ?? null,
      setItem: (key: string, value: string) => storageMap.set(key, value),
      removeItem: (key: string) => storageMap.delete(key),
    })
    account = 'A'
    settings = { themeType: 'light', locale: 'en', timezone: 'UTC' }
    meResponse = { accountId: 'A', uid: 1, username: 'alice' }
    patch = async body => {
      settings = { ...settings, ...body }
      return { ...settings }
    }
    initConsoleI18n.mockClear()
    setConsoleRegionalPrefs.mockClear()
    request.mockReset().mockResolvedValue({})
    requestRaw.mockReset().mockResolvedValue({})
    requestData.mockReset().mockImplementation(async (path, opts = {}) => {
      if (path === '/api/v1/auth/session') return { authenticated: Boolean(account), accountId: account, uid: 1 }
      if (path === '/api/v1/me') return { ...meResponse }
      if (path === '/api/v1/me/settings') return opts.method === 'PATCH' ? patch(opts.body) : { ...settings }
      return {}
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('restores the legacy anonymous mirror and returns to it on passive auth clear', async () => {
    localStorage.setItem('dokidoki:console:theme', JSON.stringify({ themeType: 'dark', seed: '#168885' }))
    const { useAuth, clearAuthState } = await import('./useAuth.ts')
    const auth = useAuth()
    expect(auth.visualSettings.value.themeType).toBe('dark')
    expect(auth.visualSettings.value.themeColor).toBe('#168885')
    await auth.bootstrap(true)
    expect(auth.visualSettings.value.themeType).toBe('light')
    clearAuthState()
    expect(auth.visualSettings.value.themeType).toBe('dark')
    await auth.updateVisualSettings({ sharpAppearanceMode: true })
    expect(requestData.mock.calls.filter(([, o]) => o?.method === 'PATCH')).toHaveLength(0)
  })

  it('sends deltas in order and a failed earlier save preserves the next preview', async () => {
    const auth = (await import('./useAuth.ts')).useAuth()
    await auth.bootstrap(true)
    const delayed = deferred<Record<string, unknown>>()
    const started = deferred<void>()
    const writes: unknown[] = []
    patch = async body => {
      writes.push(body)
      started.resolve()
      return writes.length === 1 ? delayed.promise : { ...settings, ...body }
    }
    const first = Promise.resolve(auth.updateVisualSettings({ themeType: 'dark' }))
    const second = Promise.resolve(auth.updateVisualSettings({ coloredSidebar: true }))
    await started.promise
    expect(writes).toEqual([{ themeType: 'dark' }])
    expect(auth.visualSettings.value.themeType).toBe('dark')
    expect(auth.visualSettings.value.coloredSidebar).toBe(true)
    const failure = expect(first).rejects.toThrow('save failed')
    delayed.reject(new Error('save failed'))
    await failure
    await second
    expect(writes).toEqual([{ themeType: 'dark' }, { coloredSidebar: true }])
    expect(auth.visualSettings.value).toMatchObject({ themeType: 'light', coloredSidebar: true })
  })

  it('rolls back locale and regional prefs when a locale PATCH is rejected', async () => {
    const auth = (await import('./useAuth.ts')).useAuth()
    await auth.bootstrap(true)
    patch = async () => { throw new Error('rejected') }
    await expect(auth.updateVisualSettings({ locale: 'ja' })).rejects.toThrow('rejected')
    expect(auth.visualSettings.value.locale).toBe('en')
    expect(setConsoleRegionalPrefs).toHaveBeenLastCalledWith(expect.objectContaining({ locale: 'en' }))
  })

  it('cancels queued writes and discards a late reply from the previous account', async () => {
    const auth = (await import('./useAuth.ts')).useAuth()
    await auth.bootstrap(true)
    const delayed = deferred<Record<string, unknown>>()
    const started = deferred<void>()
    const writes: unknown[] = []
    patch = async body => { writes.push(body); started.resolve(); return delayed.promise }
    const active = auth.updateVisualSettings({ themeType: 'dark' })
    const queued = auth.updateVisualSettings({ sharpAppearanceMode: true })
    await started.promise
    expect(writes).toHaveLength(1)
    account = 'B'
    settings = { themeType: 'system', themeColor: '#123456' }
    await auth.bootstrap(true)
    delayed.resolve({ themeType: 'dark', sharpAppearanceMode: true })
    await Promise.all([active, queued])
    expect(writes).toHaveLength(1)
    expect(auth.visualSettings.value).toMatchObject({ themeType: 'system', themeColor: '#123456', sharpAppearanceMode: false })
  })

  it('keeps a newer saved preference when a background GET returns an earlier snapshot', async () => {
    const auth = (await import('./useAuth.ts')).useAuth()
    await auth.bootstrap(true)
    const started = deferred<void>()
    const stale = deferred<Record<string, unknown>>()
    const original = requestData.getMockImplementation()!
    requestData.mockImplementation((path, options) => {
      if (path === '/api/v1/me/settings' && options?.method !== 'PATCH') {
        started.resolve()
        return stale.promise
      }
      return original(path, options)
    })
    const refresh = auth.bootstrap(true)
    await started.promise
    await auth.updateVisualSettings({ themeType: 'dark' })
    stale.resolve({ themeType: 'light' })
    await refresh
    expect(auth.visualSettings.value.themeType).toBe('dark')
  })

  it('stops writes for the previous session as soon as another tab logs in', async () => {
    const channel = new EventTarget()
    vi.stubGlobal('BroadcastChannel', vi.fn(function () { return channel }))
    const { initAuthBroadcastListener, useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.bootstrap(true)
    const write = deferred<Record<string, unknown>>()
    const started = deferred<void>()
    const sessionRead = deferred<Record<string, unknown>>()
    const writes: unknown[] = []
    patch = async body => { writes.push(body); started.resolve(); return write.promise }
    const active = auth.updateVisualSettings({ themeType: 'dark' })
    const queued = auth.updateVisualSettings({ coloredSidebar: true })
    await started.promise
    expect(writes).toHaveLength(1)
    requestData.mockImplementationOnce(() => sessionRead.promise)
    const stop = initAuthBroadcastListener(() => {})
    try {
      channel.dispatchEvent(new MessageEvent('message', { data: { type: 'login' } }))
      write.resolve({ themeType: 'dark' })
      await Promise.all([active, queued])
      expect(writes).toHaveLength(1)
    } finally {
      stop()
      sessionRead.resolve({ authenticated: true, accountId: 'B' })
      await auth.bootstrap()
    }
  })

  it('seeds first-admin preferences chosen during /setup via PATCH /api/v1/me/settings', async () => {
    const { initializeFirstAdmin, useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body }
      return { ...settings }
    }
    await auth.updateVisualSettings({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
    await initializeFirstAdmin({
      email: 'admin@example.test',
      username: 'admin',
      password: 'password123',
    })
    expect(writes[0]).toMatchObject({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
    expect(auth.visualSettings.value).toMatchObject({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
  })

  it('adopts guest preferences for an untouched factory-seeded account and unwraps /api/v1/me profile envelope', async () => {
    const createdAt = '2026-12-13T00:00:00.000Z'
    meResponse = {
      profile: { accountId: 'new-admin', uid: 9, username: 'fresh', nickname: 'Fresh Admin', createdAt },
      settings: { locale: 'en', timezone: 'UTC', themeType: 'system', updatedAt: createdAt },
    }
    account = 'new-admin'
    settings = { locale: 'en', timezone: 'UTC', themeType: 'system', updatedAt: createdAt }
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body, updatedAt: '2026-12-13T00:00:05.000Z' }
      return { ...settings }
    }

    const { useAuth, loginWithPassword } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.updateVisualSettings({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
    await loginWithPassword({ identifier: 'fresh', password: 'secret' })

    expect(auth.profile.value?.nickname).toBe('Fresh Admin')
    expect(writes).toHaveLength(1)
    expect(writes[0]).toMatchObject({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
    expect(auth.visualSettings.value).toMatchObject({ locale: 'zh-Hans', themeType: 'dark', timezone: 'Asia/Shanghai' })
  })

  it('carries explicit login-page touches into a returning account while keeping untouched logins authoritative', async () => {
    meResponse = {
      profile: { accountId: 'A', uid: 1, username: 'alice', createdAt: '2026-01-01T00:00:00.000Z' },
    }
    settings = { locale: 'ja', themeType: 'dark', timezone: 'Asia/Tokyo', updatedAt: '2026-06-01T00:00:00.000Z' }
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body }
      return { ...settings }
    }

    const { useAuth, loginWithPassword } = await import('./useAuth.ts')
    const auth = useAuth()
    // Untouched login -> returning account's cloud preferences take precedence without PATCH.
    await loginWithPassword({ identifier: 'alice', password: 'secret' })
    expect(writes).toHaveLength(0)
    expect(auth.visualSettings.value).toMatchObject({ locale: 'ja', themeType: 'dark', timezone: 'Asia/Tokyo' })

    // Explicit logout hands off warm comfort to guest & fires session cleanup listeners.
    const cleared = vi.fn()
    const { onAuthSessionCleared, logoutSession } = await import('./useAuth.ts')
    const stopClear = onAuthSessionCleared(cleared)
    try {
      await logoutSession()
      expect(cleared).toHaveBeenCalledTimes(1)
      expect(auth.visualSettings.value).toMatchObject({ locale: 'ja', themeType: 'dark' })
    } finally {
      stopClear()
    }

    // Touching language explicitly on /login before signing in persists that intent to the account.
    await auth.updateVisualSettings({ locale: 'ko' })
    await loginWithPassword({ identifier: 'alice', password: 'secret' })
    expect(writes).toEqual([{ locale: 'ko' }])
    expect(auth.visualSettings.value.locale).toBe('ko')
  })

  it('syncs preferences from another tab without issuing duplicate PATCH requests', async () => {
    const channel = new EventTarget()
    vi.stubGlobal('BroadcastChannel', vi.fn(function () { return channel }))
    const { initPreferenceSyncListener, useAuth } = await import('./useAuth.ts')
    const { applyVisualSettingsToDocument } = await import('@dokidoki/ui')
    const auth = useAuth()
    await auth.bootstrap(true)
    const writesBefore = requestData.mock.calls.filter(([, o]) => o?.method === 'PATCH').length

    const workbenchSync = vi.fn()
    const stop = initPreferenceSyncListener(workbenchSync)
    try {
      // Simulate another tab updating Account A's preferences in shared storage and broadcasting.
      applyVisualSettingsToDocument({ locale: 'ja', themeType: 'dark', timezone: 'Asia/Tokyo' }, { accountId: 'A' })
      channel.dispatchEvent(new MessageEvent('message', {
        data: { scope: 'account', owner: 'A', sourceTabId: 'other-tab' },
      }))
      expect(auth.visualSettings.value).toMatchObject({ locale: 'ja', themeType: 'dark', timezone: 'Asia/Tokyo' })
      expect(workbenchSync).toHaveBeenCalled()
      expect(requestData.mock.calls.filter(([, o]) => o?.method === 'PATCH')).toHaveLength(writesBefore)
    } finally {
      stop()
    }
  })

  it('repaints on system color-scheme and reduced-motion changes and cleans up listeners', async () => {
    const colorMedia = Object.assign(new EventTarget(), { matches: false })
    const motionMedia = Object.assign(new EventTarget(), { matches: false })
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) =>
      (query.includes('reduced-motion') ? motionMedia : colorMedia) as MediaQueryList,
    )
    const { initSystemAppearance, useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    const dispose = initSystemAppearance()
    try {
      colorMedia.matches = true
      colorMedia.dispatchEvent(new Event('change'))
      expect(auth.isDark.value).toBe(true)
      expect(document.documentElement.dataset.theme).toBe('dark')

      motionMedia.matches = true
      motionMedia.dispatchEvent(new Event('change'))
      expect(auth.effectiveReducedMotion.value).toBe(true)
      expect(document.documentElement.dataset.reducedMotion).toBe('true')

      await auth.updateVisualSettings({ themeType: 'light' })
      colorMedia.dispatchEvent(new Event('change'))
      expect(document.documentElement.dataset.theme).toBe('light')
      await auth.updateVisualSettings({ themeType: 'system' })
    } finally {
      dispose()
    }
    colorMedia.matches = false
    colorMedia.dispatchEvent(new Event('change'))
    expect(auth.isDark.value).toBe(true)
  })

  it('adopts unconfigured fields via explicitFields even after onboarding mutated updatedAt', async () => {
    meResponse = {
      profile: { accountId: 'onboarded', uid: 12, username: 'bob', createdAt: '2026-12-01T00:00:00Z' },
    }
    account = 'onboarded'
    settings = {
      locale: 'en',
      timezone: 'UTC',
      themeType: 'system',
      explicitFields: [],
      updatedAt: '2026-12-02T00:00:00Z',
    }
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body, explicitFields: Object.keys(body) }
      return { ...settings }
    }

    const { useAuth, loginWithPassword } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.updateVisualSettings({ locale: 'zh-Hans', timezone: 'Asia/Shanghai' })
    await loginWithPassword({ identifier: 'bob', password: 'secret' })

    expect(writes).toHaveLength(1)
    expect(writes[0]).toMatchObject({ locale: 'zh-Hans', timezone: 'Asia/Shanghai' })
    expect(auth.visualSettings.value.locale).toBe('zh-Hans')
  })

  it('resumes interrupted pendingSync edits after a fast reload', async () => {
    const { applyVisualSettingsToDocument, writePendingPreferenceSync } = await import('@dokidoki/ui')
    applyVisualSettingsToDocument({ locale: 'en', themeType: 'light' }, { accountId: 'A' })
    writePendingPreferenceSync('A', { locale: 'zh-Hans', themeType: 'dark' })
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body }
      return { ...settings }
    }

    const { useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.bootstrap(true)
    expect(writes).toEqual([{ locale: 'zh-Hans', themeType: 'dark' }])
    expect(auth.visualSettings.value).toMatchObject({ locale: 'zh-Hans', themeType: 'dark' })
  })

  it('preserves warm comfort when a previously authenticated session expires on boot', async () => {
    const { applyVisualSettingsToDocument } = await import('@dokidoki/ui')
    applyVisualSettingsToDocument({ locale: 'ja', themeType: 'dark', themeColor: '#14b8a6' }, { accountId: 'A' })
    account = ''

    const { useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    const ok = await auth.bootstrap(true)
    expect(ok).toBe(false)
    expect(auth.visualSettings.value).toMatchObject({ locale: 'ja', themeType: 'dark', themeColor: '#14b8a6' })
  })

  it('preserves state on same-account in-place reauth and clears cleanly when switching accounts', async () => {
    const { useAuth, onAuthReauthenticated, onAuthSessionCleared } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.bootstrap(true)

    const cleared = vi.fn()
    const reauthed = vi.fn()
    const stopClear = onAuthSessionCleared(cleared)
    const stopReauth = onAuthReauthenticated(reauthed)
    try {
      const same = await auth.reauthenticateInPlace({ identifier: 'alice', password: 'secret' })
      expect(same).toEqual({ accountChanged: false })
      expect(cleared).not.toHaveBeenCalled()
      expect(reauthed).toHaveBeenCalledTimes(1)

      account = 'B'
      settings = { locale: 'ko', themeType: 'dark' }
      const switched = await auth.reauthenticateInPlace({ identifier: 'bob', password: 'secret' })
      expect(switched).toEqual({ accountChanged: true })
      expect(cleared).toHaveBeenCalledTimes(1)
      expect(auth.visualSettings.value).toMatchObject({ locale: 'ko', themeType: 'dark' })
    } finally {
      stopClear()
      stopReauth()
    }
  })

  it('resets preferences back to defaults via a single delta PATCH', async () => {
    settings = {
      locale: 'ja',
      timezone: 'Asia/Tokyo',
      themeType: 'dark',
      coloredSidebar: true,
      sharpAppearanceMode: true,
      dataSaverMode: true,
    }
    const writes: Record<string, unknown>[] = []
    patch = async body => {
      writes.push(body)
      settings = { ...settings, ...body }
      return { ...settings }
    }
    const { useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    await auth.bootstrap(true)
    await auth.resetPreferences()
    expect(writes).toHaveLength(1)
    expect(auth.visualSettings.value).toMatchObject({
      themeType: 'system',
      coloredSidebar: false,
      sharpAppearanceMode: false,
      dataSaverMode: false,
    })
  })
})
