<script setup lang="ts">
import { computed, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdButton } from '../material-adapter/registry.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    variant?: 'filled' | 'tonal' | 'elevated' | 'outlined' | 'text' | 'danger' | 'success' | 'security' | 'maintenance' | 'warning'
    type?: 'button' | 'submit' | 'reset'
    disabled?: boolean
    loading?: boolean
    icon?: string
    size?: 'sm' | 'md'
  }>(),
  {
    variant: 'tonal',
    type: 'button',
    disabled: false,
    loading: false,
    size: 'md',
  },
)

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()

const mdVariant = computed<'filled' | 'tonal' | 'elevated' | 'outlined' | 'text'>(() =>
  props.variant === 'danger' || props.variant === 'success' ? 'filled' :
  props.variant === 'security' || props.variant === 'maintenance' || props.variant === 'warning' ? 'tonal' : props.variant,
)

const mdTag = computed(() => {
  switch (mdVariant.value) {
    case 'filled':
      return 'md-filled-button'
    case 'elevated':
      return 'md-elevated-button'
    case 'outlined':
      return 'md-outlined-button'
    case 'text':
      return 'md-text-button'
    default:
      return 'md-filled-tonal-button'
  }
})

watch(mdVariant, variant => { void ensureMdButton(variant) }, { immediate: true })

function onClick(ev: MouseEvent) {
  if (props.disabled || props.loading) {
    ev.preventDefault()
    ev.stopPropagation()
    return
  }
  emit('click', ev)
}
</script>

<template>
  <component
    v-material-motion:button
    :is="mdTag"
    :type="type"
    :aria-busy="loading || undefined"
    :disabled.attr="disabled || loading ? '' : undefined"
    class="dk-btn"
    :class="[`dk-btn--${variant}`, `dk-btn--${size}`]"
    @click="onClick"
  >
    <DkIcon v-if="loading" name="refresh" :size="14" class="dk-btn__spin" slot="icon" />
    <DkIcon v-else-if="icon" :name="icon" :size="15" slot="icon" />
    <slot />
  </component>
</template>

<style scoped>
.dk-btn {
  --md-filled-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-filled-tonal-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-elevated-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-outlined-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-text-button-pressed-state-layer-opacity: var(--dk-ripple-opacity);
  --md-filled-tonal-button-container-color: var(--md-sys-color-secondary-container);
  --md-filled-tonal-button-label-text-color: var(--md-sys-color-on-secondary-container);
  --md-filled-tonal-button-hover-label-text-color: var(--md-sys-color-on-secondary-container);
  --md-filled-tonal-button-focus-label-text-color: var(--md-sys-color-on-secondary-container);
  --md-filled-tonal-button-pressed-label-text-color: var(--md-sys-color-on-secondary-container);
  --md-filled-tonal-button-icon-color: var(--md-sys-color-on-secondary-container);
  --md-filled-button-disabled-container-color: var(--md-sys-color-secondary-container);
  --md-filled-button-disabled-container-opacity: .65;
  --md-filled-tonal-button-disabled-container-color: var(--md-sys-color-secondary-container);
  --md-filled-tonal-button-disabled-container-opacity: .65;
  --md-filled-button-disabled-label-text-opacity: .62;
  --md-filled-tonal-button-disabled-label-text-opacity: .62;
  --md-filled-button-label-text-weight: 620;
  --md-filled-tonal-button-label-text-weight: 600;
  font-size: 13px;
  font-weight: 500;
}

.dk-btn--sm {
  --md-filled-button-container-height: var(--dk-button-height, 30px);
  --md-filled-tonal-button-container-height: var(--dk-button-height, 30px);
  --md-elevated-button-container-height: var(--dk-button-height, 30px);
  --md-outlined-button-container-height: var(--dk-button-height, 30px);
  --md-text-button-container-height: var(--dk-button-height, 30px);
  font-size: 12.5px;
}

.dk-btn--security { --dk-role-bg: var(--dk-security-container); --dk-role-fg: var(--dk-on-security-container); }
.dk-btn--maintenance { --dk-role-bg: var(--dk-maintenance-container); --dk-role-fg: var(--dk-on-maintenance-container); }
.dk-btn--warning { --dk-role-bg: var(--dk-color-warning-container); --dk-role-fg: var(--dk-color-warning); }
.dk-btn:is(.dk-btn--security,.dk-btn--maintenance,.dk-btn--warning) {
  --md-filled-tonal-button-container-color: var(--dk-role-bg);
  --md-filled-tonal-button-label-text-color: var(--dk-role-fg);
  --md-filled-tonal-button-hover-label-text-color: var(--dk-role-fg);
  --md-filled-tonal-button-focus-label-text-color: var(--dk-role-fg);
  --md-filled-tonal-button-pressed-label-text-color: var(--dk-role-fg);
  --md-filled-tonal-button-icon-color: var(--dk-role-fg);
  --md-filled-tonal-button-hover-icon-color: var(--dk-role-fg);
  --md-filled-tonal-button-focus-icon-color: var(--dk-role-fg);
  --md-filled-tonal-button-pressed-icon-color: var(--dk-role-fg);
  --md-filled-tonal-button-hover-state-layer-color: var(--dk-role-fg);
  --md-filled-tonal-button-pressed-state-layer-color: var(--dk-role-fg);
}
.dk-btn--danger {
  --md-filled-button-container-color: var(--md-sys-color-error);
  --dk-btn-on-container: var(--md-sys-color-on-error);
}

.dk-btn--success {
  --md-filled-button-container-color: var(--dk-color-success);
  --dk-btn-on-container: var(--dk-color-on-success);
}

.dk-btn--danger, .dk-btn--success {
  --md-filled-button-label-text-color: var(--dk-btn-on-container);
  --md-filled-button-focus-label-text-color: var(--dk-btn-on-container);
  --md-filled-button-hover-label-text-color: var(--dk-btn-on-container);
  --md-filled-button-pressed-label-text-color: var(--dk-btn-on-container);
  --md-filled-button-icon-color: var(--dk-btn-on-container);
  --md-filled-button-focus-icon-color: var(--dk-btn-on-container);
  --md-filled-button-hover-icon-color: var(--dk-btn-on-container);
  --md-filled-button-pressed-icon-color: var(--dk-btn-on-container);
  --md-filled-button-hover-state-layer-color: var(--dk-btn-on-container);
  --md-filled-button-pressed-state-layer-color: var(--dk-btn-on-container);
}

.dk-btn__spin {
  animation: dk-spin 0.9s linear infinite;
}

@keyframes dk-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
