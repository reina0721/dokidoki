import { enabledExtensions } from '#dokidoki/extensions'
import {
  getActiveHighSecNonce,
  initAuthBroadcastListener,
  promptHighSecElevation,
  triggerInPlaceReauth,
} from '@dokidoki/platform-auth'
import { bindApiClientHooks } from '@dokidoki/platform-data'
import { initConsoleI18n, useConsoleI18n } from '@dokidoki/platform-i18n'
import { bootConsoleKernel } from '@dokidoki/platform-shell'
import { vRipple } from '@dokidoki/ui'

export default defineNuxtPlugin(async (nuxtApp) => {
  nuxtApp.vueApp.directive('ripple', vRipple)

  const runtimeConfig = useRuntimeConfig()
  await initConsoleI18n(String(runtimeConfig.public?.defaultLocale || 'zh-Hans'))

  const { locale } = useConsoleI18n()

  bindApiClientHooks({
    getLocale: () => locale.value,
    getHighSecNonce: () => getActiveHighSecNonce(),
    onUnauthorized: () => {
      triggerInPlaceReauth()
    },
    onHighSecRequired: () => {
      void promptHighSecElevation()
    },
  })

  initAuthBroadcastListener(() => {
    void navigateTo('/login')
  })

  await bootConsoleKernel(enabledExtensions)
})
