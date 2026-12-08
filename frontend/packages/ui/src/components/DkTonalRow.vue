<script setup lang="ts">
import { vRipple } from '../motion-ripple/directive.ts'

withDefaults(
  defineProps<{
    interactive?: boolean
  }>(),
  {
    interactive: false,
  },
)
</script>

<template>
  <div
    v-ripple="interactive"
    class="dk-tonal-row"
    :class="{ 'dk-tonal-row--interactive': interactive }"
  >
    <slot />
  </div>
</template>

<style scoped>
.dk-tonal-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  border: none;
  transition: background-color 180ms var(--dk-ease-out-smooth);
}

.dk-tonal-row--interactive {
  cursor: pointer;
}

.dk-tonal-row--interactive:hover {
  background: var(--md-sys-color-surface-container);
}
</style>
