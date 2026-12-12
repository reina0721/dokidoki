<script setup lang="ts">
import { useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkLocaleProvider } from '@dokidoki/ui'

const auth = useAuth()
const { locale } = useConsoleI18n()
</script>

<template>
  <DkLocaleProvider
    :locale="locale"
    :data-saver="auth.visualSettings.value.dataSaverMode"
    :reduced-motion="auth.effectiveReducedMotion.value"
  >
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </DkLocaleProvider>
</template>
