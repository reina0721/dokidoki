<script setup lang="ts">
import { computed } from 'vue'
import { DkLocaleProvider as RekaConfigProvider, getDateFieldTranslations } from '../overlays-adapter/index.ts'
import { provideUiPreferences } from './preference-context.ts'
import DkTooltipProvider from './DkTooltipProvider.vue'

const props = withDefaults(
  defineProps<{
    locale: string
    dataSaver?: boolean
    reducedMotion?: boolean
  }>(),
  {
    dataSaver: false,
    reducedMotion: false,
  },
)

const translations = computed(() => getDateFieldTranslations(props.locale))

provideUiPreferences({
  locale: computed(() => props.locale),
  dataSaver: computed(() => props.dataSaver),
  reducedMotion: computed(() => props.reducedMotion),
})
</script>

<template>
  <RekaConfigProvider :locale="locale" :translations="translations">
    <DkTooltipProvider><slot /></DkTooltipProvider>
  </RekaConfigProvider>
</template>
