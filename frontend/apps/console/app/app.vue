<script setup lang="ts">
import type { WorkbenchDevicePreferences } from '@dokidoki/contracts'
import { initPreferenceSyncListener, useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkLocaleProvider,
  DkRouteProgress,
  DkToastHost,
  applyWorkbenchPreferencesToDocument,
  readWorkbenchPreferences,
  subscribeWorkbenchPreferences,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'

const auth = useAuth()
const { locale } = useConsoleI18n()
const router = useRouter()

const workbenchPrefs = ref<WorkbenchDevicePreferences>(readWorkbenchPreferences())

const routeNavigating = ref(false)
const pageTransition = computed(() => ({
  name: 'dk-page-transition',
  mode: 'out-in' as const,
  type: 'transition' as const,
  css: !auth.effectiveReducedMotion.value && workbenchPrefs.value.pageTransitionStyle !== 'none',
}))

const removeBefore = router.beforeEach((to, from) => {
  if (to.path !== from.path) {
    routeNavigating.value = true
    if (from.matched.length > 0 && typeof document !== 'undefined') {
      document.documentElement.dataset.dkNavigated = 'true'
    }
  }
})
const removeAfter = router.afterEach(() => {
  routeNavigating.value = false
})
const removeError = router.onError(() => {
  routeNavigating.value = false
})

let stopWorkbenchSub: (() => void) | undefined
let stopCrossTabSub: (() => void) | undefined

onMounted(() => {
  const initial = readWorkbenchPreferences()
  workbenchPrefs.value = initial
  applyWorkbenchPreferencesToDocument(initial)
  stopWorkbenchSub = subscribeWorkbenchPreferences((next) => {
    workbenchPrefs.value = next
  })
  stopCrossTabSub = initPreferenceSyncListener(() => {
    const synced = readWorkbenchPreferences()
    workbenchPrefs.value = synced
    applyWorkbenchPreferencesToDocument(synced)
  })
})

onBeforeUnmount(() => {
  removeBefore()
  removeAfter()
  removeError()
  stopWorkbenchSub?.()
  stopCrossTabSub?.()
})
</script>

<template>
  <DkLocaleProvider
    :locale="locale"
    :data-saver="auth.visualSettings.value.dataSaverMode"
    :reduced-motion="auth.effectiveReducedMotion.value"
    :loading-style="workbenchPrefs.loadingStyle"
    :skeleton-animation="workbenchPrefs.skeletonAnimation"
    :density="workbenchPrefs.density"
    :page-transition-style="workbenchPrefs.pageTransitionStyle"
    :ripple-enabled="workbenchPrefs.rippleEnabled"
    :default-page-size="workbenchPrefs.defaultPageSize"
  >
    <DkRouteProgress :active="routeNavigating" />
    <NuxtLayout>
      <NuxtPage
        :page-key="route => route.path.startsWith('/settings') ? '/settings' : route.path"
        :transition="pageTransition"
      />
    </NuxtLayout>
    <DkToastHost />
  </DkLocaleProvider>
</template>
