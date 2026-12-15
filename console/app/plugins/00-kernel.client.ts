import commerceManifest from '~/domains/commerce/extension.manifest.ts'
import communityManifest from '~/domains/community/extension.manifest.ts'
import identityManifest from '~/domains/identity/extension.manifest.ts'
import moderationManifest from '~/domains/moderation/extension.manifest.ts'
import overviewManifest from '~/domains/overview/extension.manifest.ts'
import siteManifest from '~/domains/site/extension.manifest.ts'
import videoManifest from '~/domains/video/extension.manifest.ts'
import {
  getActiveHighSecNonce,
  handleAccountFrozenLogout,
  initAuthBroadcastListener,
  initConsolePreferences,
  initPreferenceSyncListener,
  initSystemAppearance,
  promptHighSecElevation,
  triggerInPlaceReauth,
} from '~/platform/auth'
import { bindApiClientHooks } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { bootDomainRegistry, useShellUiStore } from '~/platform/shell'
import { installThemeTransitionOriginTracker } from '~/ui'

const CONSOLE_DOMAIN_MANIFESTS = [
  overviewManifest,
  identityManifest,
  siteManifest,
  moderationManifest,
  videoManifest,
  communityManifest,
  commerceManifest,
] as const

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

  await bootDomainRegistry(CONSOLE_DOMAIN_MANIFESTS)

  if (typeof window !== 'undefined') {
    requestAnimationFrame(() => {
      delete document.documentElement.dataset.booting
    })
  }
})
