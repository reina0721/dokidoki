import { DEFAULT_VISUAL_SETTINGS } from '@dokidoki/config'
import type { UserVisualSettings } from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { setConsoleRegionalPrefs } from '@dokidoki/platform-i18n'
import { applyVisualSettingsToDocument, readVisualSettingsMirror, resolveEffectiveDarkMode } from '@dokidoki/ui'
import { computed, shallowRef } from 'vue'

type Preferences = Partial<UserVisualSettings>

function accountSettings(data: Preferences): UserVisualSettings {
  const fields = Object.keys(DEFAULT_VISUAL_SETTINGS) as (keyof UserVisualSettings)[]
  return {
    ...DEFAULT_VISUAL_SETTINGS,
    ...Object.fromEntries(fields.filter(key => data[key] != null).map(key => [key, data[key]])),
  }
}

export function createVisualPreferences() {
  let owner: string | null | undefined
  let confirmed = { ...DEFAULT_VISUAL_SETTINGS, ...readVisualSettingsMirror() }
  const settings = shallowRef(confirmed)
  const systemDark = shallowRef(resolveEffectiveDarkMode('system'))
  const isDark = computed(() => settings.value.themeType === 'system' ? systemDark.value : settings.value.themeType === 'dark')

  let revision = 0
  let pending: Preferences[] = []
  let writes = Promise.resolve()
  let session = new AbortController()

  function render(syncRegion = false) {
    const previous = settings.value
    settings.value = Object.assign({}, confirmed, ...pending) as UserVisualSettings
    const current = settings.value
    applyVisualSettingsToDocument(current, { accountId: owner, persist: owner !== undefined && !pending.length })
    if (syncRegion || current.locale !== previous.locale || current.timezone !== previous.timezone || current.unitSystem !== previous.unitSystem) {
      setConsoleRegionalPrefs({ locale: current.locale, timezone: current.timezone, unitSystem: current.unitSystem })
    }
  }

  function bind(accountId: string | null): number {
    if (owner !== accountId) {
      session.abort()
      session = new AbortController()
      pending = []
      writes = Promise.resolve()
      owner = accountId
      confirmed = { ...DEFAULT_VISUAL_SETTINGS, ...readVisualSettingsMirror(accountId) }
      revision++
      render()
    }
    return revision
  }

  function acceptRead(version: number, data: Preferences) {
    if (version !== revision || pending.length) return
    confirmed = accountSettings(data)
    render(true)
  }

  function update(partial: Preferences): Promise<void> {
    const patch = Object.fromEntries(Object.entries(partial).filter(([key, value]) =>
      value !== undefined && settings.value[key as keyof UserVisualSettings] !== value)) as Preferences
    if (!Object.keys(patch).length) return Promise.resolve()
    if (!owner) {
      if (owner === undefined) bind(null)
      confirmed = { ...confirmed, ...patch }
      render()
      return Promise.resolve()
    }

    const { signal } = session
    pending.push(patch)
    revision++
    render()
    const write = writes.then(async () => {
      if (signal.aborted) return
      try {
        const canonical = await useApiClient().requestData<Preferences>('/api/v1/me/settings', {
          method: 'PATCH', body: patch, signal,
        })
        if (!signal.aborted) confirmed = accountSettings(canonical)
      } catch (error) {
        if (!signal.aborted) throw error
      } finally {
        if (!signal.aborted) {
          pending = pending.filter(entry => entry !== patch)
          revision++
          render()
        }
      }
    })
    writes = write.catch(() => {})
    return write
  }

  function monitorSystem(): () => void {
    if (typeof window === 'undefined' || !window.matchMedia) return () => {}
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    function applySystemMode() {
      systemDark.value = media.matches
      if (settings.value.themeType === 'system') applyVisualSettingsToDocument(settings.value, { persist: false })
    }
    systemDark.value = media.matches
    applyVisualSettingsToDocument(settings.value, { persist: false })
    media.addEventListener('change', applySystemMode)
    return () => media.removeEventListener('change', applySystemMode)
  }

  return { settings, isDark, bind, acceptRead, update, monitorSystem }
}
