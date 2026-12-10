<script setup lang="ts">
import { watchEffect } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdIconButton } from '../material-adapter/registry.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    icon: string
    label: string
    variant?: 'standard' | 'tonal'
    loading?: boolean
    disabled?: boolean
    size?: number
  }>(),
  {
    disabled: false,
    variant: 'standard',
    size: 18,
  },
)

defineEmits<{
  click: [event: MouseEvent]
}>()

watchEffect(() => { void ensureMdIconButton(props.variant) })
</script>

<template>
  <component
    :is="variant === 'tonal' ? 'md-filled-tonal-icon-button' : 'md-icon-button'"
    v-material-motion:button
    type="button"
    :aria-label="props.label"
    :title="props.label"
    :disabled.attr="props.disabled || loading ? '' : undefined"
    :aria-busy="loading || undefined"
    class="dk-icon-btn"
    @click="$emit('click', $event)"
  >
    <DkIcon :name="loading ? 'refresh' : props.icon" :size="props.size" :class="{ 'dk-icon-btn__spin': loading }" />
  </component>
</template>

<style scoped>
.dk-icon-btn {
  --md-icon-button-state-layer-width: 34px;
  --md-icon-button-state-layer-height: 34px;
  --md-icon-button-icon-color: var(--md-sys-color-on-surface-variant);
  --md-icon-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-filled-tonal-icon-button-container-width: 34px;
  --md-filled-tonal-icon-button-container-height: 34px;
  --md-filled-tonal-icon-button-container-shape: var(--dk-radius-md);
  --md-filled-tonal-icon-button-container-color: var(--md-sys-color-surface-container);
  --md-filled-tonal-icon-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
}

.dk-icon-btn__spin {
  animation: dk-icon-spin 0.9s linear infinite;
}
@keyframes dk-icon-spin {
  to { transform: rotate(360deg); }
}
</style>
