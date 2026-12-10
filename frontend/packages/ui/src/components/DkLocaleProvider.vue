<script setup lang="ts">
import { computed } from 'vue'
import { DkLocaleProvider as RekaConfigProvider, getDateFieldTranslations } from '../overlays-adapter/index.ts'

const props = defineProps<{ locale: string }>()
const translations = computed(() => getDateFieldTranslations(props.locale))
</script>

<template>
  <RekaConfigProvider :locale="locale" :translations="translations">
    <slot />
  </RekaConfigProvider>
</template>
