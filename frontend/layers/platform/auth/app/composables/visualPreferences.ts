import {
  DEFAULT_VISUAL_SETTINGS,
  VISUAL_SETTING_KEYS,
  detectDevicePreferences,
  getUnconfiguredAccountFields,
  normalizeSupportedLocale,
  normalizeSupportedTimezone,
  resolveGuestPreferences,
} from '@dokidoki/config'
import type {
  AccountSettingsPayload,
  SupportedLocale,
  UserVisualSettings,
  VisualSettingKey,
} from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { initConsoleI18n, setConsoleRegionalPrefs } from '@dokidoki/platform-i18n'
import {
  PREFERENCE_STORAGE_KEY,
  applyVisualSettingsToDocument,
  readPendingPreferenceSync,
  readPreferenceStorage,
  readVisualSettingsMirror,
  resolveEffectiveDarkMode,
  resolveSystemReducedMotion,
  writePendingPreferenceSync,
} from '@dokidoki/ui'
import { computed, shallowRef } from 'vue'

type Preferences = Partial<UserVisualSettings>

const WARM_HANDOFF_KEYS: readonly VisualSettingKey[] = [
  'locale',
  'themeType',
  'themeColor',
  'themeColorCustom',
  'reducedMotion',
]

const SEED_ADOPTION_KEYS: readonly VisualSettingKey[] = [
  'locale',
  'timezone',
  'unitSystem',
  'themeType',
  'themeColor',
  'themeColorCustom',
  'reducedMotion',
  'coloredSidebar',
  'dataSaverMode',
  'sharpAppearanceMode',
  'flatAppearanceMode',
]

const PREFS_CHANNEL_NAME = 'dokidoki:prefs'

function hasRegionalKey(patch: Preferences): boolean {
  return patch.locale !== undefined || patch.timezone !== undefined || patch.unitSystem !== undefined
}

function normalizePatch(partial: Preferences, fallbackTimezone: string): Preferences {
  const out: Record<string, unknown> = {}
  for (const key of VISUAL_SETTING_KEYS) {
    const value = partial[key]
    if (value === undefined || value === null) continue
    if (key === 'locale') {
      out.locale = normalizeSupportedLocale(String(value))
    } else if (key === 'timezone') {
      out.timezone = normalizeSupportedTimezone(String(value), fallbackTimezone)
    } else {
      out[key] = value
    }
  }
  return out as Preferences
}

function resolveAccountSettings(data: Preferences, deviceTimezone: string): UserVisualSettings {
  const normalized = normalizePatch(data, deviceTimezone)
  return {
    ...DEFAULT_VISUAL_SETTINGS,
    ...normalized,
  }
}

function pickKeys(source: UserVisualSettings, keys: readonly VisualSettingKey[]): Preferences {
  const out: Record<string, unknown> = {}
  for (const key of keys) {
    out[key] = source[key]
  }
  return out as Preferences
}

export interface AcceptReadMeta {
  interactiveLogin?: boolean
  profileCreatedAt?: string
  preLoginSnapshot?: UserVisualSettings
}

function hasStoredAuthenticatedOwner(): boolean {
  return Boolean(readPreferenceStorage().active.ownerAccountId)
}

export function createVisualPreferences() {
  let owner: string | null | undefined
  let fallbackLocale: SupportedLocale = 'zh-Hans'
  let deviceEnv = detectDevicePreferences(fallbackLocale)
  const initialStorage = readPreferenceStorage()

  function resolveInitialSettings(): UserVisualSettings {
    const activeMirror = readVisualSettingsMirror()
    const storedOwner = initialStorage.active.ownerAccountId
    if (storedOwner) {
      const leftover = readPendingPreferenceSync(storedOwner)
      return {
        ...DEFAULT_VISUAL_SETTINGS,
        locale: deviceEnv.locale,
        timezone: deviceEnv.timezone,
        ...activeMirror,
        ...leftover,
      }
    }
    return resolveGuestPreferences({
      guestValues: initialStorage.guest.values,
      explicitFields: initialStorage.guest.explicitFields,
      device: deviceEnv,
      defaults: DEFAULT_VISUAL_SETTINGS,
    })
  }

  let confirmed: UserVisualSettings = resolveInitialSettings()
  let preAuthSessionPatch: Preferences = {}

  const settings = shallowRef<UserVisualSettings>(confirmed)
  const systemDark = shallowRef(resolveEffectiveDarkMode('system'))
  const systemReducedMotion = shallowRef(resolveSystemReducedMotion())
  const isDark = computed(() =>
    settings.value.themeType === 'system' ? systemDark.value : settings.value.themeType === 'dark',
  )
  const effectiveReducedMotion = computed(() =>
    Boolean(settings.value.reducedMotion) || systemReducedMotion.value,
  )

  let revision = 0
  let pending: Preferences[] = []
  let writes = Promise.resolve()
  let session = new AbortController()
  const tabId = `${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`
  let prefsChannel: BroadcastChannel | null = null

  function broadcastPreferences(scope: 'guest' | 'account' | 'workbench') {
    if (typeof BroadcastChannel === 'undefined') return
    try {
      prefsChannel ??= new BroadcastChannel(PREFS_CHANNEL_NAME)
      prefsChannel.postMessage({
        scope,
        owner: owner ?? null,
        sourceTabId: tabId,
        at: Date.now(),
      })
    } catch {
      // Ignore restricted broadcast contexts
    }
  }

  function flushPendingSyncMarker() {
    if (!owner) return
    if (!pending.length) {
      writePendingPreferenceSync(owner, null)
      return
    }
    const merged = Object.assign({}, ...pending) as Preferences
    writePendingPreferenceSync(owner, merged)
  }

  async function render(options: {
    syncRegion?: boolean
    persist?: boolean
    explicitGuestFields?: readonly VisualSettingKey[]
    updateGuest?: boolean
    guestValues?: Preferences
    animateTheme?: boolean
  } = {}): Promise<void> {
    const previous = settings.value
    const next = Object.assign({}, confirmed, ...pending) as UserVisualSettings
    settings.value = next
    const shouldPersist = options.persist ?? (owner !== undefined && !pending.length)
    applyVisualSettingsToDocument(next, {
      accountId: owner ?? null,
      persist: shouldPersist,
      systemReducedMotion: systemReducedMotion.value,
      explicitGuestFields: options.explicitGuestFields,
      updateGuest: options.updateGuest,
      guestValues: options.guestValues,
      animateTheme: options.animateTheme,
    })
    const regionChanged =
      next.locale !== previous.locale
      || next.timezone !== previous.timezone
      || next.unitSystem !== previous.unitSystem
    if (options.syncRegion || regionChanged) {
      await Promise.resolve(
        setConsoleRegionalPrefs({
          locale: next.locale,
          timezone: next.timezone,
          unitSystem: next.unitSystem,
        }),
      )
    }
  }

  async function initialize(defaultLocale?: string): Promise<void> {
    fallbackLocale = normalizeSupportedLocale(defaultLocale || 'zh-Hans')
    deviceEnv = detectDevicePreferences(fallbackLocale)
    const storage = readPreferenceStorage()
    const storedOwner = storage.active.ownerAccountId
    if (storedOwner) {
      const leftover = readPendingPreferenceSync(storedOwner)
      confirmed = {
        ...DEFAULT_VISUAL_SETTINGS,
        locale: deviceEnv.locale,
        timezone: deviceEnv.timezone,
        ...readVisualSettingsMirror(storedOwner),
        ...leftover,
      }
    } else {
      confirmed = resolveGuestPreferences({
        guestValues: storage.guest.values,
        explicitFields: storage.guest.explicitFields,
        device: deviceEnv,
        defaults: DEFAULT_VISUAL_SETTINGS,
      })
    }
    settings.value = confirmed
    applyVisualSettingsToDocument(confirmed, {
      accountId: storedOwner ?? null,
      persist: false,
      systemReducedMotion: systemReducedMotion.value,
      animateTheme: false,
    })
    await Promise.resolve(
      initConsoleI18n({
        locale: confirmed.locale,
        timezone: confirmed.timezone,
        unitSystem: confirmed.unitSystem,
      }),
    )
  }

  function getSnapshot(): UserVisualSettings {
    return { ...settings.value }
  }

  function getPreAuthAdoptionPayload(): Preferences {
    return pickKeys(settings.value, SEED_ADOPTION_KEYS)
  }

  function clearPreAuthSessionPatch(): void {
    preAuthSessionPatch = {}
  }

  function bind(accountId: string | null, options: { warmHandoff?: boolean } = {}): number {
    if (owner !== accountId) {
      const previousOwner = owner
      const outgoing = settings.value
      const storedOwner = readPreferenceStorage().active.ownerAccountId
      session.abort()
      session = new AbortController()
      pending = []
      writes = Promise.resolve()
      owner = accountId

      if (accountId === null) {
        if (options.warmHandoff && (previousOwner || storedOwner)) {
          preAuthSessionPatch = {}
          const warmGuest = pickKeys(outgoing, WARM_HANDOFF_KEYS)
          confirmed = resolveGuestPreferences({
            guestValues: warmGuest,
            explicitFields: WARM_HANDOFF_KEYS,
            device: deviceEnv,
            defaults: DEFAULT_VISUAL_SETTINGS,
          })
          revision++
          void render({
            syncRegion: true,
            persist: true,
            updateGuest: true,
            guestValues: warmGuest,
            explicitGuestFields: WARM_HANDOFF_KEYS,
            animateTheme: false,
          })
          broadcastPreferences('guest')
        } else {
          const storage = readPreferenceStorage()
          confirmed = resolveGuestPreferences({
            guestValues: storage.guest.values,
            explicitFields: storage.guest.explicitFields,
            device: deviceEnv,
            defaults: DEFAULT_VISUAL_SETTINGS,
          })
          revision++
          void render({ syncRegion: true, persist: false, animateTheme: false })
        }
      } else {
        const cached = readVisualSettingsMirror(accountId)
        const leftover = readPendingPreferenceSync(accountId)
        confirmed = {
          ...DEFAULT_VISUAL_SETTINGS,
          locale: deviceEnv.locale,
          timezone: deviceEnv.timezone,
          ...cached,
          ...leftover,
        }
        revision++
        void render({
          syncRegion: Object.keys(cached).length > 0 || Boolean(leftover),
          persist: false,
          animateTheme: false,
        })
      }
    }
    return revision
  }

  function acceptRead(version: number, data: AccountSettingsPayload, meta: AcceptReadMeta = {}): Promise<void> {
    if (version !== revision || pending.length) return Promise.resolve()
    const serverSettings = resolveAccountSettings(data, deviceEnv.timezone)
    const adoptionPatch: Record<string, unknown> = {}

    if (meta.interactiveLogin) {
      const unconfigured = getUnconfiguredAccountFields(data, SEED_ADOPTION_KEYS, {
        profileCreatedAt: meta.profileCreatedAt,
      })
      if (meta.preLoginSnapshot && unconfigured.length > 0) {
        for (const key of unconfigured) {
          const candidate = meta.preLoginSnapshot[key]
          if (candidate !== undefined && candidate !== serverSettings[key]) {
            adoptionPatch[key] = candidate
          }
        }
      }
      for (const [key, value] of Object.entries(preAuthSessionPatch)) {
        if (value !== undefined && serverSettings[key as VisualSettingKey] !== value) {
          adoptionPatch[key] = value
        }
      }
      preAuthSessionPatch = {}
    }

    // Resume any interrupted in-flight PATCH persisted locally before a fast reload.
    if (owner) {
      const leftover = readPendingPreferenceSync(owner)
      if (leftover) {
        for (const [key, value] of Object.entries(leftover)) {
          if (value !== undefined && serverSettings[key as VisualSettingKey] !== value) {
            adoptionPatch[key] = value
          }
        }
        if (Object.keys(adoptionPatch).length === 0) {
          writePendingPreferenceSync(owner, null)
        }
      }
    }

    confirmed = serverSettings
    if (Object.keys(adoptionPatch).length > 0) {
      settings.value = serverSettings
      return update(adoptionPatch as Preferences)
    }

    const regionPromise = render({ syncRegion: true, persist: true, animateTheme: false })
    broadcastPreferences('account')
    return regionPromise
  }

  function update(partial: Preferences): Promise<void> {
    const normalized = normalizePatch(partial, deviceEnv.timezone)
    const patch = Object.fromEntries(
      Object.entries(normalized).filter(
        ([key, value]) => value !== undefined && settings.value[key as VisualSettingKey] !== value,
      ),
    ) as Preferences

    if (!Object.keys(patch).length) return Promise.resolve()

    if (!owner) {
      if (owner === undefined) {
        owner = null
      }
      preAuthSessionPatch = { ...preAuthSessionPatch, ...patch }
      confirmed = { ...confirmed, ...patch }
      const explicitKeys = Object.keys(patch) as VisualSettingKey[]
      const regionPromise = render({
        syncRegion: hasRegionalKey(patch),
        persist: true,
        updateGuest: true,
        explicitGuestFields: explicitKeys,
      })
      broadcastPreferences('guest')
      return regionPromise
    }

    const { signal } = session
    pending.push(patch)
    revision++
    flushPendingSyncMarker()
    const optimisticRegion = render({ syncRegion: hasRegionalKey(patch), persist: false })

    const write = writes.then(async () => {
      if (signal.aborted) return
      try {
        const canonical = await useApiClient().requestData<AccountSettingsPayload>('/api/v1/me/settings', {
          method: 'PATCH',
          body: patch,
          signal,
          keepalive: true,
        })
        if (!signal.aborted) {
          confirmed = resolveAccountSettings(canonical, deviceEnv.timezone)
        }
      } catch (error) {
        if (!signal.aborted) throw error
      } finally {
        if (!signal.aborted) {
          pending = pending.filter(entry => entry !== patch)
          revision++
          flushPendingSyncMarker()
          await render({ syncRegion: true, persist: !pending.length })
          if (!pending.length) {
            broadcastPreferences('account')
          }
        }
      }
    })
    writes = write.catch(() => {})
    return Promise.all([optimisticRegion, write]).then(() => undefined)
  }

  function resetToDefaults(): Promise<void> {
    deviceEnv = detectDevicePreferences(fallbackLocale)
    return update({
      ...DEFAULT_VISUAL_SETTINGS,
      locale: deviceEnv.locale,
      timezone: deviceEnv.timezone,
    })
  }

  function monitorSystem(): () => void {
    if (typeof window === 'undefined' || !window.matchMedia) return () => {}
    const colorMedia = window.matchMedia('(prefers-color-scheme: dark)')
    const motionMedia = window.matchMedia('(prefers-reduced-motion: reduce)')

    function applySystemMode() {
      systemDark.value = colorMedia.matches
      if (settings.value.themeType === 'system') {
        applyVisualSettingsToDocument(settings.value, {
          accountId: owner ?? null,
          persist: false,
          systemReducedMotion: systemReducedMotion.value,
        })
      }
    }

    function applySystemMotion() {
      systemReducedMotion.value = motionMedia.matches
      applyVisualSettingsToDocument(settings.value, {
        accountId: owner ?? null,
        persist: false,
        systemReducedMotion: systemReducedMotion.value,
        animateTheme: false,
      })
    }

    systemDark.value = colorMedia.matches
    systemReducedMotion.value = motionMedia.matches
    applyVisualSettingsToDocument(settings.value, {
      accountId: owner ?? null,
      persist: false,
      systemReducedMotion: systemReducedMotion.value,
      animateTheme: false,
    })

    colorMedia.addEventListener('change', applySystemMode)
    motionMedia.addEventListener('change', applySystemMotion)
    return () => {
      colorMedia.removeEventListener('change', applySystemMode)
      motionMedia.removeEventListener('change', applySystemMotion)
    }
  }

  function listenCrossTab(onWorkbenchSync?: () => void): () => void {
    const syncFromLocal = () => {
      onWorkbenchSync?.()
      if (pending.length) return
      const storage = readPreferenceStorage()
      if (owner) {
        const mirror = storage.accounts[owner]?.values
        if (!mirror || !Object.keys(mirror).length) return
        confirmed = resolveAccountSettings(mirror, deviceEnv.timezone)
        void render({ syncRegion: true, persist: false, animateTheme: false })
      } else {
        confirmed = resolveGuestPreferences({
          guestValues: storage.guest.values,
          explicitFields: storage.guest.explicitFields,
          device: deviceEnv,
          defaults: DEFAULT_VISUAL_SETTINGS,
        })
        void render({ syncRegion: true, persist: false, animateTheme: false })
      }
    }

    const onStorage = (ev: StorageEvent) => {
      if (ev.key !== PREFERENCE_STORAGE_KEY) return
      syncFromLocal()
    }

    if (typeof window !== 'undefined') {
      window.addEventListener('storage', onStorage)
    }

    let channelHandler: ((ev: MessageEvent<{ sourceTabId?: string; owner?: string | null; scope?: string }>) => void) | null = null
    if (typeof BroadcastChannel !== 'undefined') {
      try {
        prefsChannel ??= new BroadcastChannel(PREFS_CHANNEL_NAME)
        channelHandler = (ev) => {
          if (ev.data?.sourceTabId === tabId) return
          if (ev.data?.scope === 'workbench') {
            onWorkbenchSync?.()
            return
          }
          if ((ev.data?.owner ?? null) === (owner ?? null)) {
            syncFromLocal()
          }
        }
        prefsChannel.addEventListener('message', channelHandler)
      } catch {
        channelHandler = null
      }
    }

    return () => {
      if (typeof window !== 'undefined') {
        window.removeEventListener('storage', onStorage)
      }
      if (channelHandler) {
        prefsChannel?.removeEventListener('message', channelHandler)
      }
    }
  }

  return {
    settings,
    isDark,
    systemDark,
    effectiveReducedMotion,
    initialize,
    hasStoredAuthenticatedOwner,
    getSnapshot,
    getPreAuthAdoptionPayload,
    clearPreAuthSessionPatch,
    bind,
    acceptRead,
    update,
    resetToDefaults,
    monitorSystem,
    listenCrossTab,
    broadcastWorkbenchChange: () => broadcastPreferences('workbench'),
  }
}
