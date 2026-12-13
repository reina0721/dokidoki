<script setup lang="ts">
import { useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkLocaleProvider, DkRouteProgress } from '@dokidoki/ui'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'

const auth = useAuth()
const { locale } = useConsoleI18n()
const router = useRouter()

const routeNavigating = ref(false)
const pageTransition = computed(() => ({
  name: 'dk-page-transition',
  mode: 'out-in' as const,
  type: 'transition' as const,
  css: !auth.effectiveReducedMotion.value,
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

onBeforeUnmount(() => {
  removeBefore()
  removeAfter()
  removeError()
})
</script>

<template>
  <DkLocaleProvider
    :locale="locale"
    :data-saver="auth.visualSettings.value.dataSaverMode"
    :reduced-motion="auth.effectiveReducedMotion.value"
  >
    <DkRouteProgress :active="routeNavigating" />
    <NuxtLayout>
      <NuxtPage :page-key="route => route.path" :transition="pageTransition" />
    </NuxtLayout>
  </DkLocaleProvider>
</template>
