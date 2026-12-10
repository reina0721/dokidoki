<script setup lang="ts">
import { injectTooltipProviderContext, TooltipProvider } from '../overlays-adapter/index.ts'

const inherited = injectTooltipProviderContext(null)
</script>

<template>
  <slot v-if="inherited" />
  <TooltipProvider v-else :delay-duration="450" :skip-delay-duration="150"><slot /></TooltipProvider>
</template>
