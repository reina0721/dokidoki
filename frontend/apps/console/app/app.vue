<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkLocaleProvider } from '@dokidoki/ui'

const { locale } = useConsoleI18n()
</script>

<template>
  <DkLocaleProvider :locale="locale">
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </DkLocaleProvider>
</template>
