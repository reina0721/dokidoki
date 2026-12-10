<script setup lang="ts">
import { ref, watchEffect } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdIconButton } from '../material-adapter/registry.ts'
import DkTooltip from './DkTooltip.vue'
import DkIcon from './DkIcon.vue'

defineOptions({ inheritAttrs: false })
const host = ref<HTMLElement>()
defineExpose({ focus: () => host.value?.focus() })
const props = withDefaults(
  defineProps<{
    icon: string
    label: string
    variant?: 'standard' | 'tonal'
    loading?: boolean
    disabled?: boolean
    targetSize?: string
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
  <DkTooltip :label="label">
    <component
      ref="host" v-bind="$attrs"
      :is="variant === 'tonal' ? 'md-filled-tonal-icon-button' : 'md-icon-button'"
      v-material-motion:button
      type="button"
      :aria-label="props.label"
      :disabled.attr="props.disabled || loading ? '' : undefined"
      :aria-busy="loading || undefined"
      :style="targetSize ? { '--dk-icon-target': targetSize } : undefined"
      class="dk-icon-btn"
      @click="!disabled && !loading && $emit('click', $event)"
    >
      <DkIcon :name="loading ? 'refresh' : props.icon" :size="props.size" :class="{ 'dk-icon-btn__spin': loading }" />
    </component>
  </DkTooltip>
</template>

<style scoped>
.dk-icon-btn {
  --md-icon-button-state-layer-width: var(--dk-icon-target, 34px);
  --md-icon-button-state-layer-height: var(--dk-icon-target, 34px);
  --md-icon-button-icon-color: var(--md-sys-color-on-surface-variant);
  --md-icon-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-filled-tonal-icon-button-container-width: var(--dk-icon-target, 34px);
  --md-filled-tonal-icon-button-container-height: var(--dk-icon-target, 34px);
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
