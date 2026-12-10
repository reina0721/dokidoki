import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

const { requestData } = vi.hoisted(() => ({ requestData: vi.fn() }))
vi.mock('@dokidoki/platform-data', () => ({ useApiClient: () => ({ requestData }) }))
vi.mock('@dokidoki/platform-i18n', () => ({ setConsoleRegionalPrefs: vi.fn() }))

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

describe('console appearance preferences', () => {
  let account: string
  let settings: Record<string, unknown>
  let patch: (body: Record<string, unknown>) => Promise<Record<string, unknown>>
  beforeAll(async () => {
    // Transform the shared UI graph before each case creates its own auth state and browser mocks.
    await import('./visualPreferences.ts')
  }, 60_000)
  beforeEach(() => {
    vi.resetModules()
    const values = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
    })
    account = 'A'
    settings = { themeType: 'light' }
    patch = async body => ({ ...settings, ...body })
    requestData.mockReset().mockImplementation(async (path, opts = {}) => {
      if (path === '/api/v1/auth/session') return { authenticated: Boolean(account), accountId: account }
      if (path === '/api/v1/me/settings') return opts.method === 'PATCH' ? patch(opts.body) : { ...settings }
      return {}
    })
  })
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('restores the legacy anonymous mirror and returns to it after signing out', async () => {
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

  it('repaints on system changes, respects an explicit mode and removes the listener', async () => {
    const media = Object.assign(new EventTarget(), { matches: false })
    vi.spyOn(window, 'matchMedia').mockReturnValue(media as MediaQueryList)
    const { initSystemAppearance, useAuth } = await import('./useAuth.ts')
    const auth = useAuth()
    const dispose = initSystemAppearance()
    try {
      media.matches = true
      media.dispatchEvent(new Event('change'))
      expect(auth.isDark.value).toBe(true)
      expect(document.documentElement.dataset.theme).toBe('dark')
      await auth.updateVisualSettings({ themeType: 'light' })
      media.dispatchEvent(new Event('change'))
      expect(document.documentElement.dataset.theme).toBe('light')
      await auth.updateVisualSettings({ themeType: 'system' })
    } finally {
      dispose()
    }
    media.matches = false
    media.dispatchEvent(new Event('change'))
    expect(auth.isDark.value).toBe(true)
  })
})
