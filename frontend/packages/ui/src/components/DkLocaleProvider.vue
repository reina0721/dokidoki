<script setup lang="ts">
import { computed } from 'vue'
import { DkLocaleProvider as RekaConfigProvider, getDateFieldTranslations } from '../overlays-adapter/index.ts'
import DkTooltipProvider from './DkTooltipProvider.vue'

const props = defineProps<{ locale: string }>()
const translations = computed(() => getDateFieldTranslations(props.locale))
</script>

<template>
  <RekaConfigProvider :locale="locale" :translations="translations">
    <DkTooltipProvider><slot /></DkTooltipProvider>
  </RekaConfigProvider>
</template>
