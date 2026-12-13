<script setup lang="ts">
import type {
  InterfaceDensity,
  LoadingFeedbackStyle,
  SkeletonAnimationStyle,
} from '@dokidoki/contracts'
import { computed } from 'vue'
import { DkLocaleProvider as RekaConfigProvider, getDateFieldTranslations } from '../overlays-adapter/index.ts'
import { provideUiPreferences } from './preference-context.ts'
import DkTooltipProvider from './DkTooltipProvider.vue'

const props = withDefaults(
  defineProps<{
    locale: string
    dataSaver?: boolean
    reducedMotion?: boolean
    loadingStyle?: LoadingFeedbackStyle
    skeletonAnimation?: SkeletonAnimationStyle
    density?: InterfaceDensity
  }>(),
  {
    dataSaver: false,
    reducedMotion: false,
    loadingStyle: 'veil',
    skeletonAnimation: 'shimmer',
    density: 'compact',
  },
)

const translations = computed(() => getDateFieldTranslations(props.locale))

provideUiPreferences({
  locale: computed(() => props.locale),
  dataSaver: computed(() => props.dataSaver),
  reducedMotion: computed(() => props.reducedMotion),
  loadingStyle: computed(() => props.loadingStyle),
  skeletonAnimation: computed(() => props.skeletonAnimation),
  density: computed(() => props.density),
})
</script>

<template>
  <RekaConfigProvider :locale="locale" :translations="translations">
    <DkTooltipProvider><slot /></DkTooltipProvider>
  </RekaConfigProvider>
</template>
