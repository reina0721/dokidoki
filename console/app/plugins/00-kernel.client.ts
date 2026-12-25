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
  initHighSecSyncListener,
  initPreferenceSyncListener,
  initSystemAppearance,
  reconcileOrPromptHighSecElevation,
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
      void reconcileOrPromptHighSecElevation({ force: true })
    },
    elevateHighSec: (ctx) =>
      reconcileOrPromptHighSecElevation({
        force: ctx.force,
        failedNonce: ctx.failedNonce,
      }),
  })

  nuxtApp.vueApp.onUnmount(initHighSecSyncListener())
  nuxtApp.vueApp.onUnmount(initAuthBroadcastListener(() => {
    void navigateTo('/login')
  }))

  const rawExcluded = Array.isArray(runtimeConfig.public?.excludedDomains)
    ? runtimeConfig.public.excludedDomains
    : String(runtimeConfig.public?.excludedDomains ?? '')
        .split(',')
        .map(s => s.trim())
        .filter(Boolean)
  const excludedIds = new Set(
    rawExcluded.flatMap((entry) => {
      const name = String(entry ?? '').trim()
      if (!name) return []
      return name.startsWith('domain.')
        ? [name, name.slice('domain.'.length)]
        : [name, `domain.${name}`]
    }),
  )
  const enabledManifests = CONSOLE_DOMAIN_MANIFESTS.filter(
    manifest => !excludedIds.has(manifest.id),
  )

  await bootDomainRegistry(enabledManifests)

  if (typeof window !== 'undefined') {
    requestAnimationFrame(() => {
      delete document.documentElement.dataset.booting
    })
  }
})
