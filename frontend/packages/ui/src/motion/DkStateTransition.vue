<script setup lang="ts">
import { isReducedMotionActive } from '../motion-ripple/directive.ts'

withDefaults(
  defineProps<{
    appear?: boolean
  }>(),
  {
    appear: false,
  },
)
</script>

<template>
  <Transition
    :name="isReducedMotionActive() ? '' : 'dk-state-fade'"
    :appear="appear && !isReducedMotionActive()"
    type="transition"
    mode="out-in"
  >
    <slot />
  </Transition>
</template>
