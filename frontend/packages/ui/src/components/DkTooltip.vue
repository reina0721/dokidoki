<script setup lang="ts">
import { overlayPortalTarget } from '../overlays-adapter/portal-target.ts'
import DkTooltipProvider from './DkTooltipProvider.vue'
import { ref } from 'vue'
import { TooltipContent, TooltipPortal, TooltipRoot, TooltipTrigger } from '../overlays-adapter/index.ts'

defineProps<{ label: string }>()
const trigger = ref<{ $el: HTMLElement }>()
const portal = ref<HTMLElement | string>('body')
function opening(open: boolean) {
  if (open) portal.value = overlayPortalTarget(trigger.value?.$el)
}
</script>

<template>
  <DkTooltipProvider>
    <TooltipRoot @update:open="opening">
      <TooltipTrigger ref="trigger" as-child><slot /></TooltipTrigger>
      <TooltipPortal :to="portal">
        <TooltipContent class="dk-tooltip" :side-offset="6" :collision-padding="8">{{ label }}</TooltipContent>
      </TooltipPortal>
    </TooltipRoot>
  </DkTooltipProvider>
</template>
