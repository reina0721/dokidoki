import { enabledExtensions } from '#dokidoki/extensions'
import {
  getActiveHighSecNonce,
  handleAccountFrozenLogout,
  initAuthBroadcastListener,
  initConsolePreferences,
  initPreferenceSyncListener,
  initSystemAppearance,
  promptHighSecElevation,
  triggerInPlaceReauth,
} from '@dokidoki/platform-auth'
import { bindApiClientHooks } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { bootConsoleKernel, useShellUiStore } from '@dokidoki/platform-shell'
import { installThemeTransitionOriginTracker } from '@dokidoki/ui'

export default defineNuxtPlugin(async (nuxtApp) => {
  const runtimeConfig = useRuntimeConfig()
  nuxtApp.vueApp.onUnmount(installThemeTransitionOriginTracker())
  await initConsolePreferences(String(runtimeConfig.public?.defaultLocale || 'zh-Hans'))
  nuxtApp.vueApp.onUnmount(initSystemAppearance())
  nuxtApp.vueApp.onUnmount(initPreferenceSyncListener(() => {
    useShellUiStore().syncFromStorage()
  }))

  const { locale } = useConsoleI18n()

  bindApiClientHooks({
    getLocale: () => locale.value,
    getHighSecNonce: () => getActiveHighSecNonce(),
    onUnauthorized: () => {
      triggerInPlaceReauth()
    },
    onAccountFrozen: (err) => {
      handleAccountFrozenLogout(err)
      void navigateTo('/login')
    },
    onHighSecRequired: () => {
      void promptHighSecElevation()
    },
  })

  nuxtApp.vueApp.onUnmount(initAuthBroadcastListener(() => {
    void navigateTo('/login')
  }))

  await bootConsoleKernel(enabledExtensions)

  if (typeof window !== 'undefined') {
    requestAnimationFrame(() => {
      delete document.documentElement.dataset.booting
    })
  }
})
